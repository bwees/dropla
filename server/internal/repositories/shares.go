package repositories

import (
	"context"
	"errors"
	"time"

	"app/internal/database"
	"app/internal/database/models"

	"github.com/skudra-go/ant"
)

type SharesRepository struct {
	db *models.Tables
}

func NewSharesRepository(db *database.DB) *SharesRepository {
	return &SharesRepository{db: db.Tables}
}

func (r *SharesRepository) ListForOwner(ownerID string) ([]*models.Share, error) {
	return r.db.Shares.Include(&models.Shares.Files).Where(ant.Eq(&models.Shares.OwnerID, ownerID)).
		OrderByDesc(&models.Shares.CreatedAt).All(context.Background())
}

// Get looks a Share up by identity. Callers acting for a user must still check
// ownership; there is no admin bypass anywhere in this layer.
func (r *SharesRepository) Get(id string) (*models.Share, error) {
	return notFoundAsNil(r.db.Shares.Include(&models.Shares.Files).Find(context.Background(), id))
}

// GetByAccessToken resolves the public capability that appears in /s/<token>.
func (r *SharesRepository) GetByAccessToken(token string) (*models.Share, error) {
	return notFoundAsNil(r.db.Shares.Include(&models.Shares.Files).
		Where(ant.Eq(&models.Shares.AccessToken, token)).First(context.Background()))
}

func (r *SharesRepository) Create(s *models.Share) error {
	return r.db.Shares.Insert(context.Background(), s)
}

func (r *SharesRepository) Update(id string, fields ...ant.Assignment) error {
	_, err := r.db.Shares.Where(ant.Eq(&models.Shares.ID, id)).Update(context.Background(), fields...)
	return err
}

func (r *SharesRepository) Delete(id string) error {
	return r.deleteAll([]string{id})
}

func (r *SharesRepository) deleteAll(ids []string) error {
	ctx := context.Background()
	return r.db.Tx(ctx, func(tx *models.Tables) error {
		if _, err := tx.ShareFiles.Where(ant.In(&models.ShareFiles.ShareID, ids...)).Delete(ctx); err != nil {
			return err
		}
		if _, err := tx.PendingUploads.Where(ant.In(&models.PendingUploads.ShareID, ids...)).Delete(ctx); err != nil {
			return err
		}
		_, err := tx.Shares.Where(ant.In(&models.Shares.ID, ids...)).Delete(ctx)
		return err
	})
}

func (r *SharesRepository) IncrementDownloads(id string) error {
	return r.Update(id, ant.Inc(&models.Shares.Downloads, 1))
}

// SaveFile adds the file of an upload and ends its reservation. It answers false if
// the upload is cancelled or its Share is deleted. A second call changes nothing.
// newShare is nil for an upload into a Share that exists.
func (r *SharesRepository) SaveFile(upload models.PendingUpload, newShare *models.Share, f *models.ShareFile) (bool, error) {
	ctx := context.Background()
	err := r.db.Tx(ctx, func(tx *models.Tables) error {
		_, err := tx.ShareFiles.Find(ctx, f.ID)
		if !errors.Is(err, ant.ErrNotFound) {
			return err
		}

		reservations, err := tx.PendingUploads.Where(ant.Eq(&models.PendingUploads.ID, upload.ID)).Delete(ctx)
		if err != nil {
			return err
		}
		// The start of a second server deletes the reservation of a single request.
		if reservations == 0 && upload.Resumable {
			return ant.ErrNotFound
		}

		if newShare != nil {
			if _, err := tx.Shares.Upsert(ctx, newShare, ant.OnConflict(&models.Shares.ID).DoNothing()); err != nil {
				return err
			}
		}
		if _, err := tx.Shares.Find(ctx, f.ShareID); err != nil {
			return err
		}
		return tx.ShareFiles.Insert(ctx, f)
	})
	if errors.Is(err, ant.ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (r *SharesRepository) GetFile(shareID, fileID string) (*models.ShareFile, error) {
	return notFoundAsNil(r.db.ShareFiles.
		Where(ant.Eq(&models.ShareFiles.ID, fileID), ant.Eq(&models.ShareFiles.ShareID, shareID)).
		First(context.Background()))
}

func (r *SharesRepository) DeleteFile(shareID, fileID string) (bool, error) {
	n, err := r.db.ShareFiles.
		Where(ant.Eq(&models.ShareFiles.ID, fileID), ant.Eq(&models.ShareFiles.ShareID, shareID)).
		Delete(context.Background())
	return n > 0, err
}

func (r *SharesRepository) FilesForSession(sessionID string) ([]*models.ShareFile, error) {
	return r.db.ShareFiles.Where(ant.Eq(&models.ShareFiles.UploadSessionID, sessionID)).
		OrderBy(&models.ShareFiles.UploadedAt).All(context.Background())
}

// ShareForUploadSession resolves the Share one drop's files landed in, which for
// a drop that created its own Share is the only way back to it: the client knew
// no Share when it started. Nil when nothing landed. A client can use the session
// also for a different Share, so the one of the drop comes first.
func (r *SharesRepository) ShareForUploadSession(ownerID, sessionID string) (*models.Share, error) {
	inSession := ant.Eq(&models.ShareFiles.UploadSessionID, sessionID)
	return notFoundAsNil(r.db.Shares.Include(&models.Shares.Files).
		Where(ant.Eq(&models.Shares.OwnerID, ownerID), ant.Has(&models.Shares.Files, inSession)).
		Order(
			ant.Case[int]().When(ant.Eq(&models.Shares.DropSessionID, sessionID), 0).Else(1).Asc(),
			ant.MinRelated(&models.Shares.Files, &models.ShareFiles.UploadedAt, inSession).Asc(),
		).
		First(context.Background()))
}

// ShareUsage reports the committed bytes and file count of one Share, used for
// the per-Upload-Box caps.
func (r *SharesRepository) ShareUsage(shareID string) (bytes int64, files int, err error) {
	ctx := context.Background()
	inShare := r.db.ShareFiles.Where(ant.Eq(&models.ShareFiles.ShareID, shareID))

	bytes, err = ant.SumOf(ctx, inShare, &models.ShareFiles.Size)
	if err != nil {
		return 0, 0, err
	}
	count, err := inShare.Count(ctx)
	return bytes, int(count), err
}

// OwnerCommittedBytes is what the account actually has stored. This is the figure
// to show a user: it excludes uploads still in flight, so an upload that fails
// does not leave the reported usage inflated.
//
// Bytes still on disk during a Share's post-expiry grace period are included,
// which is why expiring a Share does not immediately reclaim budget.
func (r *SharesRepository) OwnerCommittedBytes(ownerID string) (int64, error) {
	owned := r.db.Shares.Where(ant.Eq(&models.Shares.OwnerID, ownerID))
	return ant.SumOf(context.Background(),
		r.db.ShareFiles.Where(ant.InSub(&models.ShareFiles.ShareID, ant.SubOf(owned, &models.Shares.ID))),
		&models.ShareFiles.Size)
}

// OwnerUsage adds the declared size of uploads in flight, so two concurrent
// uploads cannot both pass a check they would jointly breach. Used for
// enforcement only, never for display.
func (r *SharesRepository) OwnerUsage(ownerID string) (int64, error) {
	committed, err := r.OwnerCommittedBytes(ownerID)
	if err != nil {
		return 0, err
	}
	reserved, err := ant.SumOf(context.Background(),
		r.db.PendingUploads.Where(ant.Eq(&models.PendingUploads.OwnerID, ownerID)),
		&models.PendingUploads.DeclaredSize)
	return committed + reserved, err
}

func (r *SharesRepository) CreatePendingUpload(p *models.PendingUpload) error {
	return r.db.PendingUploads.Insert(context.Background(), p)
}

// CreatePendingUploadOfDrop replaces the ShareID with the one that the other files of
// the drop have, so that the primary key permits only one Share. After the deletion of
// that Share, the drop gets a new ID, because the old folder can still be in deletion.
func (r *SharesRepository) CreatePendingUploadOfDrop(p *models.PendingUpload) error {
	ctx := context.Background()
	return r.db.Tx(ctx, func(tx *models.Tables) error {
		pending, err := ant.Pluck(ctx, tx.PendingUploads.Where(
			ant.Eq(&models.PendingUploads.NewShare, true),
			ant.Eq(&models.PendingUploads.OwnerID, p.OwnerID),
			ant.Eq(&models.PendingUploads.UploadSessionID, p.UploadSessionID),
		), &models.PendingUploads.ShareID)
		if err != nil {
			return err
		}
		created, err := ant.Pluck(ctx, tx.Shares.Where(
			ant.Eq(&models.Shares.OwnerID, p.OwnerID),
			ant.Eq(&models.Shares.DropSessionID, p.UploadSessionID),
		), &models.Shares.ID)
		if err != nil {
			return err
		}
		if used := append(pending, created...); len(used) > 0 {
			p.ShareID = used[0]
		}
		return tx.PendingUploads.Insert(ctx, p)
	})
}

func (r *SharesRepository) DeletePendingUpload(id string) error {
	_, err := r.db.PendingUploads.Where(ant.Eq(&models.PendingUploads.ID, id)).Delete(context.Background())
	return err
}

// DeleteInterruptedUploads ends the reservations that no upload can use after a
// restart: a single request, or an upload in parts from before dropla used gusset.
func (r *SharesRepository) DeleteInterruptedUploads() error {
	_, err := r.db.PendingUploads.Where(ant.Eq(&models.PendingUploads.Resumable, false)).Delete(context.Background())
	return err
}

// SweepableShares are those whose expiry plus the grace period has passed.
func (r *SharesRepository) SweepableShares(grace time.Duration) ([]*models.Share, error) {
	cutoff := time.Now().Add(-grace)
	return r.db.Shares.Where(ant.Lt(&models.Shares.ExpiresAt, &cutoff)).All(context.Background())
}

func (r *SharesRepository) DeleteForOwner(ownerID string) ([]string, error) {
	ids, err := ant.Pluck(context.Background(),
		r.db.Shares.Where(ant.Eq(&models.Shares.OwnerID, ownerID)), &models.Shares.ID)
	if err != nil {
		return nil, err
	}
	return ids, r.deleteAll(ids)
}

func (r *SharesRepository) SetNotifyError(id, msg string) error {
	var at *time.Time
	if msg != "" {
		now := time.Now()
		at = &now
	}
	return r.Update(id,
		ant.Set(&models.Shares.NotifyLastError, msg),
		ant.Set(&models.Shares.NotifyLastErrorAt, at))
}
