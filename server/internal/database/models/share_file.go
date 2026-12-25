package models

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"
)

type ShareFile struct {
	ID          string `json:"id"`
	ShareID     string `json:"shareId"`
	Name        string `json:"name"`
	Size        int64  `json:"size"`
	ContentType string `json:"contentType"`

	ByOwner bool `json:"byOwner"`

	// UploaderLabel is optional, self-declared and unverified. It is displayed
	// only to the Owner and must never be rendered as markup.
	UploaderLabel string `json:"uploaderLabel"`

	// UploadSessionID groups a visitor's single drop, so per-file outcomes can be
	// reported together and exactly one notification is sent per batch.
	UploadSessionID string `json:"-"`

	UploadedAt time.Time `json:"uploadedAt"`
}

func (f *ShareFile) BeforeInsert(context.Context) error {
	if f.UploadedAt.IsZero() {
		f.UploadedAt = time.Now()
	}
	return nil
}

func (ShareFile) Configure(b *ant.ModelBuilder[ShareFile]) {
	b.Table("share_file")
	ant.GenerateKey(b, &ShareFiles.ID, uuid.NewString)
	b.Index(&ShareFiles.UploadSessionID)
}

// PendingUpload is an upload in flight. Its row reserves quota for bytes not yet
// on disk. It is also the trusted server-side binding from an upload to its target
// Share. Its ID becomes the ID of the file.
//
// NewShare is for an Owner dropping files to send: the first file that lands creates
// the Share, so a drop where every file fails leaves nothing behind. ShareID is set
// before that, so that the deletion of the Share also ends its other uploads.
type PendingUpload struct {
	ID              string `json:"id"`
	OwnerID         string `json:"ownerId"`
	ShareID         string `json:"shareId"`
	NewShare        bool   `json:"newShare"`
	NewShareTitle   string `json:"newShareTitle"`
	DeclaredSize    int64  `json:"declaredSize"`
	UploadSessionID string `json:"uploadSessionId"`
	ByOwner         bool   `json:"byOwner"`
	UploaderLabel   string `json:"uploaderLabel"`
	Name            string `json:"name"`
	ContentType     string `json:"contentType"`
	// Resumable is false for an upload that cannot continue after a restart.
	Resumable bool      `json:"resumable"`
	CreatedAt time.Time `json:"createdAt"`
}

func (PendingUpload) Configure(b *ant.ModelBuilder[PendingUpload]) {
	b.Table("pending_upload")
	b.Index(&PendingUploads.OwnerID)
	b.Index(&PendingUploads.ShareID)
	b.Index(&PendingUploads.UploadSessionID)
}
