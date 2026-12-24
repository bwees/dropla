package controllers

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"app/internal/database/models"
	"app/internal/dtos"
	"app/internal/services"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/web"
	"golang.org/x/term"
)

const (
	expireCookie      = -1
	minPasswordLength = 8
)

type AuthController struct {
	svc *services.AuthService
}

func NewAuthController(svc *services.AuthService) *AuthController {
	return &AuthController{svc: svc}
}

func userDto(u *models.User) dtos.UserDto {
	return dtos.UserDto{ID: u.ID, Username: u.Username, IsAdmin: u.IsAdmin, QuotaBytes: u.QuotaBytes}
}

func (c *AuthController) RegisterRoutes(r *web.Router) {
	r.Get("/auth/setup", c.setupStatus, web.Route{Access: web.Public(), ID: "getSetupStatus"})
	r.Post("/auth/setup", c.setup, web.Route{Access: web.Public(), ID: "setup", Status: http.StatusOK})
	r.Post("/auth/login", c.login, web.Route{Access: web.Public(), ID: "login", Status: http.StatusOK})
	r.Post("/auth/logout", c.logout, web.Route{Access: web.Public(), ID: "logout"})
	r.Get("/auth/me", c.me, web.Route{Access: web.SignedIn(), ID: "getCurrentUser"})
	r.Post("/auth/password", c.changePassword, web.Route{Access: web.SignedIn(), ID: "changePassword"})
}

func (c *AuthController) setupStatus(context.Context, gusset.None) (dtos.SetupStatusDto, error) {
	required, err := c.svc.SetupRequired()
	return dtos.SetupStatusDto{SetupRequired: required}, err
}

type setupInput struct {
	dtos.CreateUserDto
	Origin Origin
}

func (c *AuthController) setup(ctx context.Context, in setupInput) (web.Response[dtos.UserDto], error) {
	if _, err := c.svc.Setup(in.CreateUserDto); err != nil {
		return web.Response[dtos.UserDto]{}, err
	}
	return c.login(ctx, loginInput{dtos.LoginDto{Username: in.Username, Password: in.Password}, in.Origin})
}

type loginInput struct {
	dtos.LoginDto
	Origin Origin
}

func (c *AuthController) login(_ context.Context, in loginInput) (web.Response[dtos.UserDto], error) {
	user, token, err := c.svc.Login(in.LoginDto)
	if err != nil {
		return web.Response[dtos.UserDto]{}, err
	}
	cookie := in.Origin.sessionCookie(token, int(services.SessionDuration.Seconds()))
	return web.Response[dtos.UserDto]{Body: userDto(user), Cookies: []*http.Cookie{cookie}}, nil
}

func signedOut(origin Origin) web.Response[gusset.None] {
	return web.Response[gusset.None]{Cookies: []*http.Cookie{origin.sessionCookie("", expireCookie)}}
}

type logoutInput struct {
	User   *CurrentUser
	Origin Origin
}

func (c *AuthController) logout(_ context.Context, in logoutInput) (web.Response[gusset.None], error) {
	if in.User == nil {
		return signedOut(in.Origin), nil
	}
	return signedOut(in.Origin), c.svc.Logout(in.User.session)
}

type userInput struct{ User CurrentUser }

func (c *AuthController) me(_ context.Context, in userInput) (dtos.UserDto, error) {
	return userDto(in.User.User), nil
}

type changePasswordInput struct {
	dtos.SetPasswordDto
	User   CurrentUser
	Origin Origin
}

// Changing your own password drops every session you have, including this
// one, so the client must expect to log in again.
func (c *AuthController) changePassword(_ context.Context, in changePasswordInput) (web.Response[gusset.None], error) {
	return signedOut(in.Origin), c.svc.ChangeOwnPassword(in.User.ID, in.SetPasswordDto)
}

func (c *AuthController) RegisterCommands(cmd *gusset.Commands) {
	cmd.Add("reset-password", "Set a new password for a user, read from stdin", c.resetPassword)
}

type resetPasswordInput struct {
	Username string `arg:"username"`
}

// resetPassword exists for the locked-out sole admin, who has no other route
// back in: there is no email recovery anywhere in dropla.
func (c *AuthController) resetPassword(_ context.Context, in resetPasswordInput) (string, error) {
	password, err := readPassword(os.Stdin)
	if err != nil {
		return "", err
	}
	if len(password) < minPasswordLength {
		return "", fmt.Errorf("password must be at least %d characters", minPasswordLength)
	}
	if err := c.svc.ResetPasswordOf(in.Username, password); err != nil {
		return "", err
	}
	return fmt.Sprintf("password reset for %s; all sessions signed out", in.Username), nil
}

// readPassword prompts on a terminal and reads a piped value otherwise, so
// `echo 'secret' | docker exec -i dropla dropla reset-password alice` works.
// A password in argv would land in shell history and in ps output.
func readPassword(in *os.File) (string, error) {
	if term.IsTerminal(int(in.Fd())) {
		fmt.Fprint(os.Stderr, "New password: ")
		password, err := term.ReadPassword(int(in.Fd()))
		fmt.Fprintln(os.Stderr)
		return string(password), err
	}

	line, err := bufio.NewReader(in).ReadString('\n')
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return strings.TrimRight(line, "\r\n"), err
}
