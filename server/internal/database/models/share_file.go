package models

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type ShareFile struct {
	ID          string `gorm:"primaryKey" json:"id"`
	ShareID     string `gorm:"index;not null" json:"shareId"`
	Name        string `gorm:"not null" json:"name"`
	Size        int64  `gorm:"not null" json:"size"`
	ContentType string `json:"contentType"`

	ByOwner bool `gorm:"not null;default:false" json:"byOwner"`

	// UploaderLabel is optional, self-declared and unverified. It is displayed
	// only to the Owner and must never be rendered as markup.
	UploaderLabel string `json:"uploaderLabel"`

	// UploadSessionID groups a visitor's single drop, so per-file outcomes can be
	// reported together and exactly one notification is sent per batch.
	UploadSessionID string `gorm:"index" json:"-"`

	UploadedAt time.Time `json:"uploadedAt"`
}

func (f *ShareFile) BeforeCreate(*gorm.DB) error {
	if f.ID == "" {
		f.ID = uuid.NewString()
	}
	if f.UploadedAt.IsZero() {
		f.UploadedAt = time.Now()
	}
	return nil
}

func (ShareFile) TableName() string { return "share_file" }

// PendingUpload is an upload in flight. Its row reserves quota for bytes not yet
// on disk. It is also the trusted server-side binding from an upload to its target
// Share. Its ID becomes the ID of the file.
//
// NewShare is for an Owner dropping files to send: the first file that lands creates
// the Share, so a drop where every file fails leaves nothing behind. ShareID is set
// before that, so that the deletion of the Share also ends its other uploads.
type PendingUpload struct {
	ID              string `gorm:"primaryKey" json:"id"`
	OwnerID         string `gorm:"index;not null" json:"ownerId"`
	ShareID         string `gorm:"index;not null" json:"shareId"`
	NewShare        bool   `gorm:"not null;default:false" json:"newShare"`
	NewShareTitle   string `json:"newShareTitle"`
	DeclaredSize    int64  `gorm:"not null" json:"declaredSize"`
	UploadSessionID string `gorm:"index" json:"uploadSessionId"`
	ByOwner         bool   `gorm:"not null;default:false" json:"byOwner"`
	UploaderLabel   string `json:"uploaderLabel"`
	Name            string `json:"name"`
	ContentType     string `json:"contentType"`
	// Resumable is false for an upload that cannot continue after a restart.
	Resumable bool      `gorm:"not null;default:false" json:"resumable"`
	CreatedAt time.Time `json:"createdAt"`
}

func (PendingUpload) TableName() string { return "pending_upload" }
