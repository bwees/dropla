package controllers

import (
	"context"
	"errors"
	"net/http"

	"app/internal/database/models"
	"app/internal/services"

	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/web"
)

type permission string

const permissionAdmin permission = "admin"

func (permission) Values() []permission { return []permission{permissionAdmin} }

// CurrentUser is the signed-in user, with the token of the session.
type CurrentUser struct {
	*models.User
	session string
}

func (u CurrentUser) Can(p string) bool { return p == string(permissionAdmin) && u.IsAdmin }

type SignIn struct{ auth *services.AuthService }

func NewSignIn(auth *services.AuthService) *SignIn { return &SignIn{auth: auth} }

func (s *SignIn) RegisterInputs(in *web.Inputs) {
	in.SignIn(s.currentUser, web.Cookie(sessionCookieName))
	in.Resolve(func(_ context.Context, r *http.Request) (Origin, error) { return originOf(r), nil })
	in.Resolve(func(_ context.Context, r *http.Request) (Cookies, error) { return r.Cookies(), nil })
}

func (s *SignIn) currentUser(_ context.Context, r *http.Request) (CurrentUser, error) {
	token := Cookies(r.Cookies()).Value(sessionCookieName)
	user, err := s.auth.Authenticate(token)
	if errors.Is(err, services.ErrInvalidCredentials) {
		err = apperr.Unauthorized("sign in first")
	}
	return CurrentUser{User: user, session: token}, err
}
