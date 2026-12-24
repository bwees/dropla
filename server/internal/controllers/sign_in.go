package controllers

import (
	"context"
	"net/http"

	"app/internal/database/models"

	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/session"
	"github.com/bwees/gusset/web"
)

type permission string

const permissionAdmin permission = "admin"

func (permission) Values() []permission { return []permission{permissionAdmin} }

// CurrentUser is the signed-in user, with the session of the browser.
type CurrentUser struct {
	*models.User
	session *models.Session
}

func (u CurrentUser) Can(p string) bool { return p == string(permissionAdmin) && u.IsAdmin }

type SignIn struct {
	sessions *session.Sessions[models.Session]
}

func NewSignIn(sessions *session.Sessions[models.Session]) *SignIn {
	return &SignIn{sessions: sessions}
}

func (s *SignIn) RegisterInputs(in *web.Inputs) {
	in.SignIn(s.currentUser, web.Cookie(sessionCookieName))
	in.Resolve(func(_ context.Context, r *http.Request) (Origin, error) { return originOf(r), nil })
	in.Resolve(func(_ context.Context, r *http.Request) (Cookies, error) { return r.Cookies(), nil })
}

// currentUser reads only the cookie. A proxy with its own sign-in can add a header
// Authorization, which has no session of dropla.
func (s *SignIn) currentUser(ctx context.Context, r *http.Request) (CurrentUser, error) {
	found, err := s.sessions.Find(ctx, Cookies(r.Cookies()).Value(sessionCookieName))
	if err != nil {
		return CurrentUser{}, err
	}
	if found.User == nil {
		return CurrentUser{}, apperr.Unauthorized("sign in first")
	}
	return CurrentUser{User: found.User, session: found}, nil
}
