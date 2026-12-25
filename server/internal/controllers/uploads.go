package controllers

import (
	"cmp"
	"context"
	"math"
	"strings"

	"app/internal/config"
	"app/internal/database/models"
	"app/internal/services"

	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
	"github.com/google/uuid"
)

const (
	maxUploaderLabel = 120
	maxShareTitle    = 200
)

type UploadsController struct {
	config config.Config
	svc    *services.SharesService
}

func NewUploadsController(c config.Config, svc *services.SharesService) *UploadsController {
	return &UploadsController{config: c, svc: svc}
}

// RegisterRoutes is public, because a visitor can upload into an Upload Box whose
// link they hold.
func (c *UploadsController) RegisterRoutes(r *web.Router) {
	r.Uploads("/uploads", c.start, c.svc.SaveUpload, c.svc.CancelUpload, web.Route{
		Access:  web.Public(),
		MaxBody: cmp.Or(c.config.MaxUploadBytes, math.MaxInt64),
	})
}

type startUploadInput struct {
	Name       string `query:"name"`
	Type       string `query:"type"`
	SessionID  string `query:"session" required:"true" minLength:"1"`
	ShareToken string `query:"share"`
	Title      string `query:"title"`
	Uploader   string `query:"uploader"`
	Size       int64  `header:"Upload-Length"`
	User       *CurrentUser
	Cookies    Cookies
}

// start decides whether an upload may start, and reserves its quota.
//
// It handles three callers: an authenticated Owner adding to their own Share, an
// anonymous visitor uploading to an Upload Box whose link they hold, and an Owner
// sending files that have no Share yet.
func (c *UploadsController) start(_ context.Context, in startUploadInput) (models.PendingUpload, error) {
	upload := models.PendingUpload{
		ID:              uuid.NewString(),
		DeclaredSize:    in.Size,
		UploadSessionID: in.SessionID,
		UploaderLabel:   truncate(in.Uploader, maxUploaderLabel),
		Name:            sanitiseFilename(in.Name),
		ContentType:     in.Type,
		Resumable:       true,
	}

	authorise := c.intoNewShare
	if in.ShareToken != "" {
		authorise = c.intoShare
	}
	if err := authorise(in, &upload); err != nil {
		return models.PendingUpload{}, err
	}
	err := c.svc.Reserve(&upload)
	return upload, err
}

func (c *UploadsController) intoShare(in startUploadInput, upload *models.PendingUpload) error {
	share, err := c.svc.ResolvePublic(in.ShareToken)
	if err != nil {
		return err
	}

	upload.OwnerID = share.OwnerID
	upload.ShareID = share.ID
	upload.ByOwner = in.User != nil && in.User.ID == share.OwnerID
	if !upload.ByOwner {
		// A visitor may only ever add to an Upload Box, never to a Send Share.
		if share.Mode != models.ShareModeUploadBox {
			return services.ErrShareClosed
		}
		if share.PublicAccessClosed() {
			return services.ErrShareExpired
		}
		if !c.svc.Unlocked(share, in.Cookies.unlockToken(share.ID)) {
			return services.ErrShareLocked
		}
	}
	return c.svc.CheckUploadAllowed(share, upload.DeclaredSize)
}

// intoNewShare admits an upload that has no Share to go into. The Share is
// created when the first file lands, so a drop where everything fails leaves no
// empty Share behind — and a Share is never made on the strength of an upload
// that might never arrive.
func (c *UploadsController) intoNewShare(in startUploadInput, upload *models.PendingUpload) error {
	if in.User == nil {
		return apperr.Unauthorized("sign in to send files")
	}
	upload.OwnerID = in.User.ID
	upload.ByOwner = true
	upload.NewShare = true
	upload.NewShareTitle = truncate(in.Title, maxShareTitle)
	return c.svc.CheckOwnerUploadAllowed(in.User.ID, upload.DeclaredSize)
}

func truncate(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max]
}
