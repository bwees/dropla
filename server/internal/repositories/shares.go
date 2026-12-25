package repositories

import (
	"database/sql"
	"errors"
	"time"

	"app/internal/database/models"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SharesRepository struct {
	db *gorm.DB
}

func NewSharesRepository(db *gorm.DB) *SharesRepository {
	return &SharesRepository{db: db}
}

func (r *SharesRepository) ListForOwner(ownerID string) ([]models.Share, error) {
	shares := []models.Share{}
	err := r.db.Preload("Files").Where("owner_id = ?", ownerID).
		Order("created_at desc").Find(&shares).Error
	return shares, err
}

// Get looks a Share up by identity. Callers acting for a user must still check
// ownership; there is no admin bypass anywhere in this layer.
func (r *SharesRepository) Get(id string) (*models.Share, error) {
	s := models.Share{}
	return notFoundAsNil(&s, r.db.Preload("Files").First(&s, "id = ?", id).Error)
}

// GetByAccessToken resolves the public capability that appears in /s/<token>.
func (r *SharesRepository) GetByAccessToken(token string) (*models.Share, error) {
	s := models.Share{}
	return notFoundAsNil(&s, r.db.Preload("Files").First(&s, "access_token = ?", token).Error)
}

func (r *SharesRepository) Create(s *models.Share) error {
	return r.db.Create(s).Error
}

// Update writes named columns so zero values — clearing an expiry, removing a
// password — persist where a struct update would skip them.
func (r *SharesRepository) Update(id string, fields map[string]any) error {
	return r.db.Model(&models.Share{}).Where("id = ?", id).Updates(fields).Error
}

func (r *SharesRepository) Delete(id string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&models.ShareFile{}, "share_id = ?", id).Error; err != nil {
			return err
		}
		if err := tx.Delete(&models.PendingUpload{}, "share_id = ?", id).Error; err != nil {
			return err
		}
		return tx.Delete(&models.Share{}, "id = ?", id).Error
	})
}

func (r *SharesRepository) IncrementDownloads(id string) error {
	return r.db.Model(&models.Share{}).Where("id = ?", id).
		UpdateColumn("downloads", gorm.Expr("downloads + 1")).Error
}

// SaveFile adds the file of an upload and ends its reservation. It answers false if
// the upload is cancelled or its Share is deleted. A second call changes nothing.
// newShare is nil for an upload into a Share that exists.
func (r *SharesRepository) SaveFile(upload models.PendingUpload, newShare *models.Share, f *models.ShareFile) (bool, error) {
	err := r.db.Transaction(func(tx *gorm.DB) error {
		err := tx.Take(&models.ShareFile{}, "id = ?", f.ID).Error
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		reservation := tx.Delete(&models.PendingUpload{}, "id = ?", upload.ID)
		if reservation.Error != nil {
			return reservation.Error
		}
		// The start of a second server deletes the reservation of a single request.
		if reservation.RowsAffected == 0 && upload.Resumable {
			return gorm.ErrRecordNotFound
		}

		if newShare != nil {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(newShare).Error; err != nil {
				return err
			}
		}
		if err := tx.Take(&models.Share{}, "id = ?", f.ShareID).Error; err != nil {
			return err
		}
		return tx.Create(f).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return err == nil, err
}

func (r *SharesRepository) GetFile(shareID, fileID string) (*models.ShareFile, error) {
	f := models.ShareFile{}
	return notFoundAsNil(&f, r.db.First(&f, "id = ? AND share_id = ?", fileID, shareID).Error)
}

func (r *SharesRepository) DeleteFile(shareID, fileID string) (bool, error) {
	res := r.db.Delete(&models.ShareFile{}, "id = ? AND share_id = ?", fileID, shareID)
	return res.RowsAffected > 0, res.Error
}

func (r *SharesRepository) FilesForSession(sessionID string) ([]models.ShareFile, error) {
	out := []models.ShareFile{}
	err := r.db.Where("upload_session_id = ?", sessionID).Order("uploaded_at").Find(&out).Error
	return out, err
}

// ShareForUploadSession resolves the Share one drop's files landed in, which for
// a drop that created its own Share is the only way back to it: the client knew
// no Share when it started. Nil when nothing landed. A client can use the session
// also for a different Share, so the one of the drop comes first.
func (r *SharesRepository) ShareForUploadSession(ownerID, sessionID string) (*models.Share, error) {
	s := models.Share{}
	return notFoundAsNil(&s, r.db.Preload("Files").
		Joins("JOIN share_file ON share_file.share_id = share.id AND share_file.upload_session_id = ?", sessionID).
		Where("share.owner_id = ?", ownerID).
		Order(clause.OrderBy{Expression: gorm.Expr("share.drop_session_id IS ? DESC, share_file.uploaded_at", sessionID)}).
		Take(&s).Error)
}

// ShareUsage reports the committed bytes and file count of one Share, used for
// the per-Upload-Box caps.
func (r *SharesRepository) ShareUsage(shareID string) (bytes int64, files int, err error) {
	var row struct {
		Bytes int64
		Files int
	}
	err = r.db.Model(&models.ShareFile{}).
		Select("COALESCE(SUM(size),0) AS bytes, COUNT(*) AS files").
		Where("share_id = ?", shareID).Scan(&row).Error
	return row.Bytes, row.Files, err
}

// OwnerCommittedBytes is what the account actually has stored. This is the figure
// to show a user: it excludes uploads still in flight, so an upload that fails
// does not leave the reported usage inflated.
//
// Bytes still on disk during a Share's post-expiry grace period are included,
// which is why expiring a Share does not immediately reclaim budget.
func (r *SharesRepository) OwnerCommittedBytes(ownerID string) (int64, error) {
	var committed int64
	err := r.db.Model(&models.ShareFile{}).
		Joins("JOIN share ON share.id = share_file.share_id").
		Where("share.owner_id = ?", ownerID).
		Select("COALESCE(SUM(share_file.size),0)").Scan(&committed).Error
	return committed, err
}

// OwnerUsage adds the declared size of uploads in flight, so two concurrent
// uploads cannot both pass a check they would jointly breach. Used for
// enforcement only, never for display.
func (r *SharesRepository) OwnerUsage(ownerID string) (int64, error) {
	var committed int64
	err := r.db.Model(&models.ShareFile{}).
		Joins("JOIN share ON share.id = share_file.share_id").
		Where("share.owner_id = ?", ownerID).
		Select("COALESCE(SUM(share_file.size),0)").Scan(&committed).Error
	if err != nil {
		return 0, err
	}

	var reserved int64
	err = r.db.Model(&models.PendingUpload{}).
		Where("owner_id = ?", ownerID).
		Select("COALESCE(SUM(declared_size),0)").Scan(&reserved).Error
	if err != nil {
		return 0, err
	}

	return committed + reserved, nil
}

// UsageByOwner powers the admin storage view. It returns bytes and counts only —
// never titles or filenames — so Upload Box privacy holds against admins.
type OwnerUsageRow struct {
	OwnerID string `json:"ownerId"`
	Bytes   int64  `json:"bytes"`
	Shares  int    `json:"shares"`
}

func (r *SharesRepository) UsageByOwner() ([]OwnerUsageRow, error) {
	out := []OwnerUsageRow{}
	err := r.db.Model(&models.Share{}).
		Select("share.owner_id AS owner_id, COUNT(DISTINCT share.id) AS shares, COALESCE(SUM(share_file.size),0) AS bytes").
		Joins("LEFT JOIN share_file ON share_file.share_id = share.id").
		Group("share.owner_id").Scan(&out).Error
	return out, err
}

func (r *SharesRepository) CreatePendingUpload(p *models.PendingUpload) error {
	return r.db.Create(p).Error
}

// CreatePendingUploadOfDrop replaces the ShareID with the one that the other files of
// the drop have, so that the primary key permits only one Share. After the deletion of
// that Share, the drop gets a new ID, because the old folder can still be in deletion.
func (r *SharesRepository) CreatePendingUploadOfDrop(p *models.PendingUpload) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var used []string
		err := tx.Raw(`SELECT share_id FROM pending_upload WHERE new_share AND owner_id = @owner AND upload_session_id = @session
			UNION SELECT id FROM share WHERE owner_id = @owner AND drop_session_id = @session`,
			sql.Named("owner", p.OwnerID), sql.Named("session", p.UploadSessionID)).Scan(&used).Error
		if err != nil {
			return err
		}
		if len(used) > 0 {
			p.ShareID = used[0]
		}
		return tx.Create(p).Error
	})
}

func (r *SharesRepository) DeletePendingUpload(id string) error {
	return r.db.Delete(&models.PendingUpload{}, "id = ?", id).Error
}

// DeleteInterruptedUploads ends the reservations that no upload can use after a
// restart: a single request, or an upload in parts from before dropla used gusset.
func (r *SharesRepository) DeleteInterruptedUploads() error {
	return r.db.Delete(&models.PendingUpload{}, "resumable = ?", false).Error
}

func (r *SharesRepository) CountPendingForShare(shareID string) (int64, error) {
	var n int64
	err := r.db.Model(&models.PendingUpload{}).Where("share_id = ?", shareID).Count(&n).Error
	return n, err
}

// SweepableShares are those whose expiry plus the grace period has passed.
func (r *SharesRepository) SweepableShares(grace time.Duration) ([]models.Share, error) {
	out := []models.Share{}
	cutoff := time.Now().Add(-grace)
	err := r.db.Where("expires_at IS NOT NULL AND expires_at < ?", cutoff).Find(&out).Error
	return out, err
}

func (r *SharesRepository) DeleteForOwner(ownerID string) ([]string, error) {
	shares := []models.Share{}
	if err := r.db.Where("owner_id = ?", ownerID).Find(&shares).Error; err != nil {
		return nil, err
	}

	ids := make([]string, 0, len(shares))
	for _, s := range shares {
		ids = append(ids, s.ID)
	}
	if len(ids) == 0 {
		return ids, nil
	}

	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&models.ShareFile{}, "share_id IN ?", ids).Error; err != nil {
			return err
		}
		if err := tx.Delete(&models.PendingUpload{}, "share_id IN ?", ids).Error; err != nil {
			return err
		}
		return tx.Delete(&models.Share{}, "owner_id = ?", ownerID).Error
	})
	return ids, err
}

func (r *SharesRepository) SetNotifyError(id, msg string) error {
	now := time.Now()
	fields := map[string]any{"notify_last_error": msg, "notify_last_error_at": &now}
	if msg == "" {
		fields["notify_last_error_at"] = nil
	}
	return r.db.Model(&models.Share{}).Where("id = ?", id).Updates(fields).Error
}
