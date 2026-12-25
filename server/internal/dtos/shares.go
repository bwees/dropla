package dtos

import (
	"time"

	"app/internal/database/models"
)

// CreateShareDto creates a Share. Mode is fixed here and can never change: files
// are contributed under a promise about who may read them.
//
// Throughout these DTOs, a nil pointer means "leave unchanged" and zero means
// "no limit" — matching the convention the env vars already use.
type CreateShareDto struct {
	Title         string           `json:"title,omitzero"`
	Mode          models.ShareMode `json:"mode"`
	ExpiresInDays *int             `json:"expiresInDays,omitzero"`
	MaxDownloads  *int             `json:"maxDownloads,omitzero"`
	MaxFiles      *int             `json:"maxFiles,omitzero"`
	MaxBytes      *int64           `json:"maxBytes,omitzero"`
	Password      *string          `json:"password,omitzero"`
	NotifyURL     *string          `json:"notifyUrl,omitzero"`
}

type UpdateShareDto struct {
	Title         *string `json:"title,omitzero"`
	ExpiresInDays *int    `json:"expiresInDays,omitzero"`
	MaxDownloads  *int    `json:"maxDownloads,omitzero"`
	MaxFiles      *int    `json:"maxFiles,omitzero"`
	MaxBytes      *int64  `json:"maxBytes,omitzero"`
	Password      *string `json:"password,omitzero"`
	NotifyURL     *string `json:"notifyUrl,omitzero"`
	NotifyEnabled *bool   `json:"notifyEnabled,omitzero"`
}

type ShareFileDto struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	Size          int64     `json:"size"`
	ContentType   string    `json:"contentType"`
	ByOwner       bool      `json:"byOwner"`
	UploaderLabel string    `json:"uploaderLabel"`
	UploadedAt    time.Time `json:"uploadedAt"`
	DownloadPath  string    `json:"downloadPath"`
}

// ShareDto is the Owner's view. It carries the public path plus an absolute
// publicUrl when PUBLIC_BASE_URL is configured; the browser composes the
// private URL from its own origin, which it knows more reliably than the server
// does behind a proxy.
type ShareDto struct {
	ID    string           `json:"id"`
	Title string           `json:"title"`
	Mode  models.ShareMode `json:"mode"`

	Path      string `json:"path"`
	PublicURL string `json:"publicUrl"`

	HasPassword bool `json:"hasPassword"`
	// Password is returned in the clear so an owner can look up what they set.
	// ShareDto is only ever served to the share's owner; PublicShareDto, which
	// strangers receive, deliberately has no password field at all.
	Password  string     `json:"password"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	Expired   bool       `json:"expired"`

	MaxDownloads *int `json:"maxDownloads,omitempty"`
	Downloads    int  `json:"downloads"`

	MaxFiles *int   `json:"maxFiles,omitempty"`
	MaxBytes *int64 `json:"maxBytes,omitempty"`

	NotifyURL         string     `json:"notifyUrl"`
	NotifyEnabled     bool       `json:"notifyEnabled"`
	NotifyLastError   string     `json:"notifyLastError"`
	NotifyLastErrorAt *time.Time `json:"notifyLastErrorAt,omitempty"`

	TotalBytes int64          `json:"totalBytes"`
	Files      []ShareFileDto `json:"files"`

	CreatedAt time.Time `json:"createdAt"`
}

// PublicShareDto is what a stranger sees. For an Upload Box it deliberately
// carries no counts at all: "17 of 20 remaining" would reveal that three other
// people have already uploaded, which for sealed submissions is real signal.
type PublicShareDto struct {
	Title string           `json:"title"`
	Mode  models.ShareMode `json:"mode"`

	// State is one of: open, locked, expired, full.
	State string `json:"state"`

	RequiresPassword bool `json:"requiresPassword"`
	Unlocked         bool `json:"unlocked"`

	// Files and TotalBytes are populated only for an unlocked Send Share.
	Files      []PublicFileDto `json:"files"`
	TotalBytes int64           `json:"totalBytes"`
	ZipPath    string          `json:"zipPath"`
}

type PublicFileDto struct {
	Name         string `json:"name"`
	Size         int64  `json:"size"`
	DownloadPath string `json:"downloadPath"`
}

type UnlockDto struct {
	Password string `json:"password" minLength:"1"`
}

// UploadOutcomeDto reports one file's fate so partial acceptance is legible to
// the uploader rather than mysterious.
type UploadOutcomeDto struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Accepted bool   `json:"accepted"`
	Reason   string `json:"reason"`
}

type FinalizeUploadDto struct {
	UploadSessionID string `json:"uploadSessionId" minLength:"1"`
}

type FinalizeResultDto struct {
	Outcomes []UploadOutcomeDto `json:"outcomes"`
}

type UsageDto struct {
	UsedBytes  int64 `json:"usedBytes"`
	QuotaBytes int64 `json:"quotaBytes"`
	ShareCount int   `json:"shareCount"`
}

// StorageRowDto is the admin view: bytes and counts only. Never titles,
// filenames or uploader labels, so Upload Box privacy holds against admins.
type StorageRowDto struct {
	UserID     string `json:"userId"`
	Username   string `json:"username"`
	UsedBytes  int64  `json:"usedBytes"`
	QuotaBytes int64  `json:"quotaBytes"`
	ShareCount int    `json:"shareCount"`
}

type StorageOverviewDto struct {
	Users     []StorageRowDto `json:"users"`
	FreeBytes int64           `json:"freeBytes"`
}

// CliUploadResultDto is what the curl path prints. It carries the recipient link
// and the Owner's management link; both prefer PUBLIC_BASE_URL, since a shell has
// no window.location for the server to defer to.
type CliUploadResultDto struct {
	ShareID   string     `json:"shareId"`
	FileID    string     `json:"fileId"`
	URL       string     `json:"url"`
	ManageURL string     `json:"manageUrl"`
	Size      int64      `json:"size"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}
