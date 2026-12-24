package controllers

import (
	"context"
	"net/http"

	"app/internal/config"
	"app/internal/database/models"
	"app/internal/dtos"
	"app/internal/services"
	"app/internal/storage"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
)

type SharesController struct {
	config  config.Config
	svc     *services.SharesService
	auth    *services.AuthService
	storage *storage.Storage
}

func NewSharesController(
	c config.Config,
	svc *services.SharesService,
	auth *services.AuthService,
	store *storage.Storage,
) *SharesController {
	return &SharesController{config: c, svc: svc, auth: auth, storage: store}
}

func sharePath(share *models.Share) string {
	return "/s/" + share.AccessToken
}

// publicURL is absolute only when PUBLIC_BASE_URL is configured. The private URL
// is deliberately not built here: the browser composes it from its own origin,
// which it knows more reliably than the server does behind a proxy.
func (c *SharesController) publicURL(path string) string {
	base := string(c.config.PublicBaseURL)
	if base == "" {
		return ""
	}
	return base + path
}

func (c *SharesController) shareDto(share *models.Share) dtos.ShareDto {
	files := make([]dtos.ShareFileDto, len(share.Files))
	var total int64

	for i, f := range share.Files {
		total += f.Size
		files[i] = dtos.ShareFileDto{
			ID:            f.ID,
			Name:          f.Name,
			Size:          f.Size,
			ContentType:   f.ContentType,
			ByOwner:       f.ByOwner,
			UploaderLabel: f.UploaderLabel,
			UploadedAt:    f.UploadedAt,
			DownloadPath:  "/api/shares/" + share.ID + "/f/" + f.ID,
		}
	}

	return dtos.ShareDto{
		ID:                share.ID,
		Title:             share.Title,
		Mode:              share.Mode,
		Path:              sharePath(share),
		PublicURL:         c.publicURL(sharePath(share)),
		HasPassword:       share.HasPassword(),
		Password:          share.Password,
		ExpiresAt:         share.ExpiresAt,
		Expired:           share.PublicAccessClosed(),
		MaxDownloads:      share.MaxDownloads,
		Downloads:         share.Downloads,
		MaxFiles:          share.MaxFiles,
		MaxBytes:          share.MaxBytes,
		NotifyURL:         share.NotifyURL,
		NotifyEnabled:     share.NotifyEnabled,
		NotifyLastError:   share.NotifyLastError,
		NotifyLastErrorAt: share.NotifyLastErrorAt,
		TotalBytes:        total,
		Files:             files,
		CreatedAt:         share.CreatedAt,
	}
}

func (c *SharesController) RegisterRoutes(r *web.Router) {
	user := web.SignedIn()
	r.Get("/shares/", c.list, web.Route{Access: user, ID: "getShares"})
	r.Post("/shares/", c.create, web.Route{Access: user, ID: "createShare"})
	r.Get("/shares/{id}", c.get, web.Route{Access: user, ID: "getShare"})
	r.Patch("/shares/{id}", c.update, web.Route{Access: user, ID: "updateShare"})
	r.Delete("/shares/{id}", c.delete, web.Route{Access: user, ID: "deleteShare"})
	r.Post("/shares/{id}/rotate-link", c.rotateLink, web.Route{Access: user, ID: "rotateShareLink", Status: http.StatusOK})
	r.Delete("/shares/{id}/files/{fileId}", c.deleteFile, web.Route{Access: user, ID: "deleteShareFile"})
	r.Get("/upload-sessions/{sessionId}/share", c.ofUploadSession, web.Route{Access: user, ID: "getUploadSessionShare"})
	r.Get("/usage/", c.usage, web.Route{Access: user, ID: "getUsage"})
	r.Get("/storage/", c.storageOverview, web.Route{Access: web.Needs(permissionAdmin), ID: "getStorageOverview"})
}

func (c *SharesController) respond(share *models.Share, err error) (dtos.ShareDto, error) {
	if err != nil {
		return dtos.ShareDto{}, err
	}
	return c.shareDto(share), nil
}

func (c *SharesController) list(_ context.Context, in userInput) ([]dtos.ShareDto, error) {
	shares, err := c.svc.List(in.User.ID)
	if err != nil {
		return nil, err
	}

	out := make([]dtos.ShareDto, len(shares))
	for i := range shares {
		out[i] = c.shareDto(&shares[i])
	}
	return out, nil
}

type createShareInput struct {
	dtos.CreateShareDto
	User CurrentUser
}

func (c *SharesController) create(_ context.Context, in createShareInput) (dtos.ShareDto, error) {
	return c.respond(c.svc.Create(in.User.ID, in.CreateShareDto))
}

func (c *SharesController) get(_ context.Context, in byID) (dtos.ShareDto, error) {
	return c.respond(c.svc.Owned(in.User.ID, in.ID))
}

type updateShareInput struct {
	byID
	dtos.UpdateShareDto
}

func (c *SharesController) update(_ context.Context, in updateShareInput) (dtos.ShareDto, error) {
	return c.respond(c.svc.Update(in.User.ID, in.ID, in.UpdateShareDto))
}

func (c *SharesController) delete(_ context.Context, in byID) (gusset.None, error) {
	return gusset.None{}, c.svc.Delete(in.User.ID, in.ID)
}

func (c *SharesController) rotateLink(_ context.Context, in byID) (dtos.ShareDto, error) {
	return c.respond(c.svc.RotateLink(in.User.ID, in.ID))
}

type shareFileInput struct {
	byID
	FileID string `path:"fileId"`
}

func (c *SharesController) deleteFile(_ context.Context, in shareFileInput) (gusset.None, error) {
	return gusset.None{}, c.svc.DeleteFile(in.User.ID, in.ID, in.FileID)
}

type uploadSessionInput struct {
	SessionID string `path:"sessionId"`
	User      CurrentUser
}

// A drop that creates its own Share starts out knowing no Share id, so this is
// how the client finds what its upload session produced. 404 while nothing has
// landed is the honest answer: no Share exists yet.
func (c *SharesController) ofUploadSession(_ context.Context, in uploadSessionInput) (dtos.ShareDto, error) {
	return c.respond(c.svc.ShareForUploadSession(in.User.ID, in.SessionID))
}

func (c *SharesController) usage(_ context.Context, in userInput) (dtos.UsageDto, error) {
	return c.usageOf(in.User.User)
}

func (c *SharesController) usageOf(user *models.User) (dtos.UsageDto, error) {
	used, err := c.svc.Usage(user.ID)
	if err != nil {
		return dtos.UsageDto{}, err
	}
	shares, err := c.svc.List(user.ID)
	if err != nil {
		return dtos.UsageDto{}, err
	}
	return dtos.UsageDto{UsedBytes: used, QuotaBytes: c.auth.QuotaFor(user), ShareCount: len(shares)}, nil
}

// The admin storage view reports bytes and counts only — never titles or
// filenames — so Upload Box privacy holds against admins. Free disk is
// included because quotas have no global ceiling and can over-commit.
func (c *SharesController) storageOverview(context.Context, gusset.None) (dtos.StorageOverviewDto, error) {
	users, err := c.auth.ListUsers()
	if err != nil {
		return dtos.StorageOverviewDto{}, err
	}

	rows := make([]dtos.StorageRowDto, len(users))
	for i := range users {
		usage, err := c.usageOf(&users[i])
		if err != nil {
			return dtos.StorageOverviewDto{}, err
		}
		rows[i] = dtos.StorageRowDto{
			UserID:     users[i].ID,
			Username:   users[i].Username,
			UsedBytes:  usage.UsedBytes,
			QuotaBytes: usage.QuotaBytes,
			ShareCount: usage.ShareCount,
		}
	}

	free, _ := c.storage.FreeBytes()
	return dtos.StorageOverviewDto{Users: rows, FreeBytes: free}, nil
}
