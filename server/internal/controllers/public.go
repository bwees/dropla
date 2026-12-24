package controllers

import (
	"context"
	"net/http"

	"app/internal/database/models"
	"app/internal/dtos"
	"app/internal/services"

	"github.com/bwees/gusset/web"
)

const unlockCookieMaxAge = 24 * 60 * 60

type PublicController struct {
	svc *services.SharesService
}

func NewPublicController(svc *services.SharesService) *PublicController {
	return &PublicController{svc: svc}
}

func (c *PublicController) RegisterRoutes(r *web.Router) {
	r.Get("/s/{token}", c.get, web.Route{Access: web.Public(), ID: "getPublicShare"})
	r.Post("/s/{token}/unlock", c.unlock, web.Route{Access: web.Public(), ID: "unlockShare", Status: http.StatusOK})
	r.Post("/s/{token}/uploads/finalise", c.finalise, web.Route{Access: web.Public(), ID: "finaliseUpload", Status: http.StatusOK})
}

type publicShareInput struct {
	Token   string `path:"token"`
	Cookies Cookies
}

func (c *PublicController) get(_ context.Context, in publicShareInput) (dtos.PublicShareDto, error) {
	share, err := c.svc.ResolvePublic(in.Token)
	if err != nil {
		return dtos.PublicShareDto{}, err
	}
	return c.publicDto(share, c.svc.Unlocked(share, in.Cookies.unlockToken(share.ID)))
}

type unlockInput struct {
	Token string `path:"token"`
	dtos.UnlockDto
	Origin Origin
}

func (c *PublicController) unlock(_ context.Context, in unlockInput) (web.Response[dtos.PublicShareDto], error) {
	var out web.Response[dtos.PublicShareDto]
	share, err := c.svc.ResolvePublic(in.Token)
	if err != nil {
		return out, err
	}

	// The expiry check runs first: making someone produce a password only to
	// then be told the Share lapsed is gratuitous.
	if share.PublicAccessClosed() {
		return out, services.ErrShareExpired
	}

	unlockToken, err := c.svc.Unlock(share, in.Password)
	if err != nil {
		return out, err
	}

	out.Cookies = []*http.Cookie{in.Origin.shareUnlockCookie(share.ID, unlockToken, unlockCookieMaxAge)}
	out.Body, err = c.publicDto(share, true)
	return out, err
}

type finaliseInput struct {
	Token string `path:"token"`
	dtos.FinalizeUploadDto
}

// Reports each file's fate for one upload session, so partial acceptance is
// legible to the uploader. It also fires exactly one notification per batch.
func (c *PublicController) finalise(ctx context.Context, in finaliseInput) (dtos.FinalizeResultDto, error) {
	share, err := c.svc.ResolvePublic(in.Token)
	if err != nil {
		return dtos.FinalizeResultDto{}, err
	}

	files, err := c.svc.FilesForSession(in.UploadSessionID)
	if err != nil {
		return dtos.FinalizeResultDto{}, err
	}

	outcomes := make([]dtos.UploadOutcomeDto, 0, len(files))
	label := ""
	for _, f := range files {
		if f.ShareID != share.ID {
			continue
		}
		if f.UploaderLabel != "" {
			label = f.UploaderLabel
		}
		outcomes = append(outcomes, dtos.UploadOutcomeDto{
			Name: f.Name, Size: f.Size, Accepted: true,
		})
	}

	if len(outcomes) > 0 && share.Mode == models.ShareModeUploadBox {
		c.svc.NotifyArrival(ctx, share, len(outcomes), label)
	}

	return dtos.FinalizeResultDto{Outcomes: outcomes}, nil
}

// publicDto is the only place a stranger's view is assembled. For an Upload Box
// it never carries files, counts or remaining capacity: "17 of 20 remaining"
// would reveal that three other people have already uploaded, which for sealed
// submissions is real signal leaking without anyone intending it.
func (c *PublicController) publicDto(share *models.Share, unlocked bool) (dtos.PublicShareDto, error) {
	state, err := c.svc.PublicState(share, unlocked)
	if err != nil {
		return dtos.PublicShareDto{}, err
	}

	out := dtos.PublicShareDto{
		Title:            share.Title,
		Mode:             share.Mode,
		State:            state,
		RequiresPassword: share.HasPassword(),
		Unlocked:         unlocked,
		Files:            []dtos.PublicFileDto{},
	}

	if share.Mode == models.ShareModeSend && state == "open" {
		for _, f := range share.Files {
			out.TotalBytes += f.Size
			out.Files = append(out.Files, dtos.PublicFileDto{
				Name:         f.Name,
				Size:         f.Size,
				DownloadPath: "/s/" + share.AccessToken + "/f/" + f.ID,
			})
		}
		out.ZipPath = "/s/" + share.AccessToken + "/all.zip"
	}

	return out, nil
}
