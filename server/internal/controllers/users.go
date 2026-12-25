package controllers

import (
	"context"

	"app/internal/dtos"
	"app/internal/services"
	"app/internal/storage"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

type UsersController struct {
	svc     *services.AuthService
	storage *storage.Storage
}

func NewUsersController(svc *services.AuthService, store *storage.Storage) *UsersController {
	return &UsersController{svc: svc, storage: store}
}

func (c *UsersController) RegisterRoutes(r *web.Router) {
	admin := web.Needs(permissionAdmin)
	r.Get("/users/", c.list, web.Route{Access: admin, ID: "getUsers"})
	r.Post("/users/", c.create, web.Route{Access: admin, ID: "createUser"})
	r.Delete("/users/{id}", c.delete, web.Route{Access: admin, ID: "deleteUser"})
	r.Post("/users/{id}/password", c.resetPassword, web.Route{Access: admin, ID: "resetUserPassword"})
	r.Patch("/users/{id}/quota", c.setQuota, web.Route{Access: admin, ID: "setUserQuota"})
}

func (c *UsersController) list(context.Context, gusset.None) ([]dtos.UserDto, error) {
	users, err := c.svc.ListUsers()
	if err != nil {
		return nil, err
	}

	out := make([]dtos.UserDto, len(users))
	for i, user := range users {
		out[i] = userDto(user)
	}
	return out, nil
}

func (c *UsersController) create(_ context.Context, in dtos.CreateUserDto) (dtos.UserDto, error) {
	created, err := c.svc.CreateUser(in)
	if err != nil {
		return dtos.UserDto{}, err
	}
	return userDto(created), nil
}

type byID struct {
	ID   string `path:"id"`
	User CurrentUser
}

// Deleting an account cascades to its Shares, files and blobs. Links that
// account handed out stop working, and none of it is recoverable.
func (c *UsersController) delete(_ context.Context, in byID) (gusset.None, error) {
	if in.ID == in.User.ID {
		return gusset.None{}, apperr.Conflict("cannot delete your own account")
	}

	shareIDs, err := c.svc.DeleteUser(in.ID)
	if err != nil {
		return gusset.None{}, err
	}
	for _, shareID := range shareIDs {
		_ = c.storage.RemoveShare(shareID)
	}
	return gusset.None{}, nil
}

type resetUserPasswordInput struct {
	ID string `path:"id"`
	dtos.SetPasswordDto
}

// Admins may reset anyone's password, including another admin's: they can
// already delete any account, so withholding this would guard a lesser power.
func (c *UsersController) resetPassword(_ context.Context, in resetUserPasswordInput) (gusset.None, error) {
	return gusset.None{}, c.svc.ResetPassword(in.ID, in.NewPassword)
}

type setQuotaInput struct {
	ID string `path:"id"`
	dtos.SetQuotaDto
}

func (c *UsersController) setQuota(_ context.Context, in setQuotaInput) (gusset.None, error) {
	return gusset.None{}, c.svc.SetQuota(in.ID, in.QuotaBytes)
}

type TokensController struct {
	svc *services.AuthService
}

func NewTokensController(svc *services.AuthService) *TokensController {
	return &TokensController{svc: svc}
}

func (c *TokensController) RegisterRoutes(r *web.Router) {
	r.Get("/tokens/", c.list, web.Route{Access: web.SignedIn(), ID: "getAccessTokens"})
	r.Post("/tokens/", c.create, web.Route{Access: web.SignedIn(), ID: "createAccessToken"})
	r.Delete("/tokens/{id}", c.delete, web.Route{Access: web.SignedIn(), ID: "deleteAccessToken"})
}

func (c *TokensController) list(_ context.Context, in userInput) ([]dtos.AccessTokenDto, error) {
	list, err := c.svc.ListAccessTokens(in.User.ID)
	if err != nil {
		return nil, err
	}

	out := make([]dtos.AccessTokenDto, len(list))
	for i, t := range list {
		out[i] = dtos.AccessTokenDto{ID: t.ID, Name: t.Name, CreatedAt: t.CreatedAt, LastUsedAt: t.LastUsedAt}
	}
	return out, nil
}

type createTokenInput struct {
	dtos.CreateAccessTokenDto
	User   CurrentUser
	Origin Origin
}

// The response carries the only readable copy of the secret, inlined into a
// runnable command. Nothing re-displays it afterwards.
func (c *TokensController) create(_ context.Context, in createTokenInput) (*dtos.AccessTokenCreatedDto, error) {
	return c.svc.CreateAccessToken(in.User.ID, in.Name, in.Origin.String())
}

func (c *TokensController) delete(_ context.Context, in byID) (gusset.None, error) {
	return gusset.None{}, c.svc.DeleteAccessToken(in.User.ID, in.ID)
}
