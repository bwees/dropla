package services

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"app/internal/config"
	"app/internal/database/models"
	"app/internal/dtos"
	"app/internal/repositories"
	"app/internal/storage"
	"app/internal/tokens"

	"github.com/bwees/gusset"
	"github.com/skudra-go/ant"
)

type SharesService struct {
	config  config.Config
	shares  *repositories.SharesRepository
	users   *repositories.UsersRepository
	storage *storage.Storage
	jobs    *gusset.Jobs

	throttle *guessThrottle
}

func NewSharesService(
	c config.Config,
	shares *repositories.SharesRepository,
	users *repositories.UsersRepository,
	store *storage.Storage,
	jobs *gusset.Jobs,
) *SharesService {
	return &SharesService{
		config:   c,
		shares:   shares,
		users:    users,
		storage:  store,
		jobs:     jobs,
		throttle: newGuessThrottle(),
	}
}

// guessThrottle slows password guessing on a Share.
//
// It delays rather than locks out, because a lockout would let one attacker deny
// access to every legitimate recipient of that link. It is keyed per Share and
// not per IP: per-IP is trivially bypassed, and dropla deliberately stores no IP
// addresses. Counters live in memory, so a restart clears them — which costs an
// attacker a restart they cannot trigger and avoids a database write per guess.
type guessThrottle struct {
	mu       sync.Mutex
	failures map[string]int
}

func newGuessThrottle() *guessThrottle {
	return &guessThrottle{failures: map[string]int{}}
}

func (t *guessThrottle) delay(shareID string) time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()

	n := t.failures[shareID]
	if n < 3 {
		return 0
	}

	d := time.Duration(n-2) * 250 * time.Millisecond
	if d > 3*time.Second {
		d = 3 * time.Second
	}
	return d
}

func (t *guessThrottle) fail(shareID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.failures[shareID]++
}

func (t *guessThrottle) succeed(shareID string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.failures, shareID)
}

func (s *SharesService) List(ownerID string) ([]*models.Share, error) {
	return s.shares.ListForOwner(ownerID)
}

// Owned fetches a Share and enforces ownership. There is no admin bypass: the
// same rule applies to every account, which is what makes Upload Box privacy
// hold against admins too.
func (s *SharesService) Owned(ownerID, shareID string) (*models.Share, error) {
	share, err := s.shares.Get(shareID)
	if err != nil {
		return nil, err
	}
	if share == nil || share.OwnerID != ownerID {
		return nil, ErrShareNotFound
	}
	return share, nil
}

func (s *SharesService) Create(ownerID string, dto dtos.CreateShareDto) (*models.Share, error) {
	share := newShare(ownerID, dto)
	return share, s.shares.Create(share)
}

func newShare(ownerID string, dto dtos.CreateShareDto) *models.Share {
	title := strings.TrimSpace(dto.Title)
	if title == "" {
		title = "Untitled"
	}

	share := &models.Share{
		OwnerID:     ownerID,
		Title:       title,
		Mode:        dto.Mode,
		AccessToken: tokens.Share(),
	}

	if dto.ExpiresInDays != nil && *dto.ExpiresInDays > 0 {
		at := time.Now().Add(time.Duration(*dto.ExpiresInDays) * 24 * time.Hour)
		share.ExpiresAt = &at
	}
	share.MaxDownloads = positiveOrNil(dto.MaxDownloads)
	share.MaxFiles = positiveOrNil(dto.MaxFiles)
	share.MaxBytes = positiveOrNil64(dto.MaxBytes)

	if dto.NotifyURL != nil {
		if url := strings.TrimSpace(*dto.NotifyURL); url != "" {
			share.NotifyURL = url
			share.NotifyEnabled = true
		}
	}

	if dto.Password != nil && *dto.Password != "" {
		share.Password = *dto.Password
		share.UnlockToken = tokens.Unlock()
	}

	return share
}

func (s *SharesService) Update(ownerID, shareID string, dto dtos.UpdateShareDto) (*models.Share, error) {
	share, err := s.Owned(ownerID, shareID)
	if err != nil {
		return nil, err
	}

	var fields []ant.Assignment

	if dto.Title != nil {
		if title := strings.TrimSpace(*dto.Title); title != "" {
			fields = append(fields, ant.Set(&models.Shares.Title, title))
		}
	}

	if dto.ExpiresInDays != nil {
		if *dto.ExpiresInDays <= 0 {
			fields = append(fields, ant.Set(&models.Shares.ExpiresAt, nil))
		} else {
			at := time.Now().Add(time.Duration(*dto.ExpiresInDays) * 24 * time.Hour)
			fields = append(fields, ant.Set(&models.Shares.ExpiresAt, &at))
		}
	}

	if dto.MaxDownloads != nil {
		fields = append(fields, ant.Set(&models.Shares.MaxDownloads, positiveOrNil(dto.MaxDownloads)))
	}
	if dto.MaxFiles != nil {
		fields = append(fields, ant.Set(&models.Shares.MaxFiles, positiveOrNil(dto.MaxFiles)))
	}
	if dto.MaxBytes != nil {
		fields = append(fields, ant.Set(&models.Shares.MaxBytes, positiveOrNil64(dto.MaxBytes)))
	}
	if dto.NotifyURL != nil {
		fields = append(fields, ant.Set(&models.Shares.NotifyURL, strings.TrimSpace(*dto.NotifyURL)))
		fields = append(fields, ant.Set(&models.Shares.NotifyLastError, ""))
		fields = append(fields, ant.Set(&models.Shares.NotifyLastErrorAt, nil))
	}
	if dto.NotifyEnabled != nil {
		fields = append(fields, ant.Set(&models.Shares.NotifyEnabled, *dto.NotifyEnabled))
	}

	// Setting or clearing a password regenerates the unlock token, which is what
	// makes the change revoke every outstanding unlock cookie.
	if dto.Password != nil {
		if *dto.Password == "" {
			fields = append(fields, ant.Set(&models.Shares.Password, ""))
			fields = append(fields, ant.Set(&models.Shares.UnlockToken, ""))
		} else {
			fields = append(fields, ant.Set(&models.Shares.Password, *dto.Password))
			fields = append(fields, ant.Set(&models.Shares.UnlockToken, tokens.Unlock()))
		}
	}

	if len(fields) > 0 {
		if err := s.shares.Update(share.ID, fields...); err != nil {
			return nil, err
		}
	}
	return s.shares.Get(share.ID)
}

// RotateLink revokes every distributed copy of the URL while the Share, its
// files and its download history survive.
func (s *SharesService) RotateLink(ownerID, shareID string) (*models.Share, error) {
	share, err := s.Owned(ownerID, shareID)
	if err != nil {
		return nil, err
	}
	if err := s.shares.Update(share.ID, ant.Set(&models.Shares.AccessToken, tokens.Share())); err != nil {
		return nil, err
	}
	return s.shares.Get(share.ID)
}

func (s *SharesService) Delete(ownerID, shareID string) error {
	share, err := s.Owned(ownerID, shareID)
	if err != nil {
		return err
	}
	if err := s.shares.Delete(share.ID); err != nil {
		return err
	}
	// An explicit deletion is immediate and gets no grace period: the Owner asked.
	return s.storage.RemoveShare(share.ID)
}

func (s *SharesService) DeleteFile(ownerID, shareID, fileID string) error {
	share, err := s.Owned(ownerID, shareID)
	if err != nil {
		return err
	}

	deleted, err := s.shares.DeleteFile(share.ID, fileID)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrNotFound
	}
	return s.storage.Remove(share.ID, fileID)
}

// ResolvePublic looks a Share up by the capability in its URL.
func (s *SharesService) ResolvePublic(token string) (*models.Share, error) {
	share, err := s.shares.GetByAccessToken(token)
	if err != nil {
		return nil, err
	}
	if share == nil {
		return nil, ErrShareNotFound
	}
	return share, nil
}

// Unlocked reports whether a visitor's cookie matches the Share's current unlock
// token. A Share with no password is always unlocked.
func (s *SharesService) Unlocked(share *models.Share, cookieValue string) bool {
	if !share.HasPassword() {
		return true
	}
	return share.UnlockToken != "" && cookieValue == share.UnlockToken
}

// Unlock verifies a password and returns the value to store in the cookie.
func (s *SharesService) Unlock(share *models.Share, password string) (string, error) {
	if !share.HasPassword() {
		return "", ErrNotFound
	}

	if d := s.throttle.delay(share.ID); d > 0 {
		time.Sleep(d)
	}

	// Constant-time so a wrong guess cannot be narrowed down by response timing.
	// bcrypt's cost previously provided a brute-force floor; with the password
	// stored in the clear, the per-share throttle above is what remains.
	if subtle.ConstantTimeCompare([]byte(share.Password), []byte(password)) != 1 {
		s.throttle.fail(share.ID)
		return "", ErrWrongPassword
	}

	s.throttle.succeed(share.ID)
	return share.UnlockToken, nil
}

// PublicState is the single word a stranger is told about a Share. "full" and
// "the Owner is out of quota" deliberately collapse into the same value: the
// second is not the visitor's business.
func (s *SharesService) PublicState(share *models.Share, unlocked bool) (string, error) {
	if share.PublicAccessClosed() {
		return "expired", nil
	}
	if share.HasPassword() && !unlocked {
		return "locked", nil
	}
	if share.Mode == models.ShareModeUploadBox {
		accepting, err := s.uploadBoxAccepting(share)
		if err != nil {
			return "", err
		}
		if !accepting {
			return "full", nil
		}
	}
	return "open", nil
}

func (s *SharesService) uploadBoxAccepting(share *models.Share) (bool, error) {
	bytes, files, err := s.shares.ShareUsage(share.ID)
	if err != nil {
		return false, err
	}
	if share.MaxFiles != nil && files >= *share.MaxFiles {
		return false, nil
	}
	if share.MaxBytes != nil && bytes >= *share.MaxBytes {
		return false, nil
	}

	owner, err := s.users.GetByID(share.OwnerID)
	if err != nil || owner == nil {
		return false, err
	}
	quota := s.quotaFor(owner)
	if quota <= 0 {
		return true, nil
	}

	used, err := s.shares.OwnerUsage(share.OwnerID)
	if err != nil {
		return false, err
	}
	return used < quota, nil
}

func (s *SharesService) quotaFor(user *models.User) int64 {
	if user.QuotaBytes != nil {
		return *user.QuotaBytes
	}
	return s.config.DefaultUserQuotaBytes
}

// CheckUploadAllowed enforces every numeric limit before a byte is transferred.
// declaredSize may be zero when the client cannot say (a piped stdin upload), in
// which case only the caps that do not depend on size are checked here and the
// running total is enforced while streaming.
func (s *SharesService) CheckUploadAllowed(share *models.Share, declaredSize int64) error {
	bytes, files, err := s.shares.ShareUsage(share.ID)
	if err != nil {
		return err
	}
	if share.MaxFiles != nil && files >= *share.MaxFiles {
		return ErrUploadBoxFull
	}
	if share.MaxBytes != nil && bytes+declaredSize > *share.MaxBytes {
		return ErrUploadBoxFull
	}
	return s.CheckOwnerUploadAllowed(share.OwnerID, declaredSize)
}

// CheckOwnerUploadAllowed enforces the limits that belong to the account rather
// than to one Share, which is all there is to check for an upload whose Share
// does not exist yet.
func (s *SharesService) CheckOwnerUploadAllowed(ownerID string, declaredSize int64) error {
	if max := s.config.MaxUploadBytes; max > 0 && declaredSize > max {
		return ErrFileTooLarge
	}

	owner, err := s.users.GetByID(ownerID)
	if err != nil {
		return err
	}
	if owner == nil {
		return ErrShareNotFound
	}

	quota := s.quotaFor(owner)
	if quota <= 0 {
		return nil
	}

	// Usage already includes in-flight reservations, so two concurrent uploads
	// cannot both pass a check they would jointly breach.
	used, err := s.shares.OwnerUsage(ownerID)
	if err != nil {
		return err
	}
	if used+declaredSize > quota {
		return ErrQuotaExceeded
	}
	return nil
}

// RemainingQuota reports how many bytes the Owner may still store, or -1 when
// unlimited. Used to enforce a running total for uploads of unknown length.
func (s *SharesService) RemainingQuota(share *models.Share) (int64, error) {
	owner, err := s.users.GetByID(share.OwnerID)
	if err != nil || owner == nil {
		return 0, err
	}

	quota := s.quotaFor(owner)
	if quota <= 0 {
		return -1, nil
	}

	used, err := s.shares.OwnerUsage(share.OwnerID)
	if err != nil {
		return 0, err
	}
	if remaining := quota - used; remaining > 0 {
		return remaining, nil
	}
	return 0, nil
}

func (s *SharesService) Reserve(upload *models.PendingUpload) error {
	if upload.NewShare {
		upload.ShareID = uuidString()
		return s.shares.CreatePendingUploadOfDrop(upload)
	}
	return s.shares.CreatePendingUpload(upload)
}

// CancelUpload also runs for an upload that is saved, if the process stopped
// immediately after that. The file then stays.
func (s *SharesService) CancelUpload(_ context.Context, upload models.PendingUpload) error {
	saved, err := s.shares.GetFile(upload.ShareID, upload.ID)
	if err != nil || saved != nil {
		return err
	}
	if err := s.storage.Remove(upload.ShareID, upload.ID); err != nil {
		return err
	}
	return s.shares.DeletePendingUpload(upload.ID)
}

// SaveUpload puts a complete upload into its Share. It can run again for the same
// upload, and at the same time for two files of one drop.
func (s *SharesService) SaveUpload(ctx context.Context, upload models.PendingUpload, path string) error {
	if err := s.storage.Commit(path, upload.ShareID, upload.ID); err != nil {
		return err
	}
	return s.SaveStored(ctx, upload)
}

// SaveStored records a file whose blob is already in its Share.
func (s *SharesService) SaveStored(ctx context.Context, upload models.PendingUpload) error {
	var created *models.Share
	if upload.NewShare {
		created = newShare(upload.OwnerID, dtos.CreateShareDto{Title: upload.NewShareTitle, Mode: models.ShareModeSend})
		created.ID, created.DropSessionID = upload.ShareID, upload.UploadSessionID
	}
	saved, err := s.shares.SaveFile(upload, created, fileOf(upload))
	if err != nil || saved {
		return err
	}
	return errors.Join(ErrShareNotFound, s.CancelUpload(ctx, upload))
}

func fileOf(upload models.PendingUpload) *models.ShareFile {
	return &models.ShareFile{
		ID:              upload.ID,
		ShareID:         upload.ShareID,
		Name:            upload.Name,
		Size:            upload.DeclaredSize,
		ContentType:     upload.ContentType,
		ByOwner:         upload.ByOwner,
		UploaderLabel:   upload.UploaderLabel,
		UploadSessionID: upload.UploadSessionID,
	}
}

// ShareForUploadSession is how a client learns which Share its drop created.
func (s *SharesService) ShareForUploadSession(ownerID, sessionID string) (*models.Share, error) {
	share, err := s.shares.ShareForUploadSession(ownerID, sessionID)
	if err != nil {
		return nil, err
	}
	if share == nil {
		return nil, ErrShareNotFound
	}
	return share, nil
}

func (s *SharesService) File(shareID, fileID string) (*models.ShareFile, error) {
	file, err := s.shares.GetFile(shareID, fileID)
	if err != nil {
		return nil, err
	}
	if file == nil {
		return nil, ErrNotFound
	}
	return file, nil
}

func (s *SharesService) CountDownload(shareID string) error {
	return s.shares.IncrementDownloads(shareID)
}

// Usage is for display: bytes actually stored, excluding uploads in flight.
func (s *SharesService) Usage(ownerID string) (int64, error) {
	return s.shares.OwnerCommittedBytes(ownerID)
}

func (s *SharesService) ShareUsage(shareID string) (int64, int, error) {
	return s.shares.ShareUsage(shareID)
}

func (s *SharesService) FilesForSession(sessionID string) ([]*models.ShareFile, error) {
	return s.shares.FilesForSession(sessionID)
}

// NotifyArrival sends exactly one notification per upload session.
func (s *SharesService) NotifyArrival(ctx context.Context, share *models.Share, fileCount int, label string) {
	arrival := UploadBoxArrival{ShareID: share.ID, Files: fileCount, UploaderLabel: label}
	if err := s.jobs.Enqueue(ctx, arrival); err != nil {
		slog.ErrorContext(ctx, "could not queue the notification", "share", share.ID, "error", err)
	}
}

func positiveOrNil(v *int) *int {
	if v == nil || *v <= 0 {
		return nil
	}
	return v
}

func positiveOrNil64(v *int64) *int64 {
	if v == nil || *v <= 0 {
		return nil
	}
	return v
}
