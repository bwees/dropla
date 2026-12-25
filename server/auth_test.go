package main

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"app/internal/config"
	"app/internal/database/models"
	"app/internal/dtos"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/secret"
	"golang.org/x/crypto/bcrypt"
)

const newPassword = "batterystaple"

func TestSetupOnlyRunsOnce(t *testing.T) {
	a := start(t)
	a.Visitor().Fails("setup_complete", "POST", "/auth/setup", dtos.CreateUserDto{Username: "eve", Password: password})
	if !a.owner.Get[dtos.UserDto]("/auth/me", nil).IsAdmin {
		t.Error("the first account must be an admin")
	}
}

func TestAWrongSignInHasOneAnswer(t *testing.T) {
	a := start(t)
	a.Visitor().Fails("invalid_credentials", "POST", "/auth/login", dtos.LoginDto{Username: "ann", Password: "wrong"})
	a.Visitor().Fails("invalid_credentials", "POST", "/auth/login", dtos.LoginDto{Username: "ghost", Password: password})
}

// People change passwords because they suspect compromise, so a change must
// invalidate every session. A CLI token is revocable on its own.
func TestANewPasswordEndsAllSessionsButNoToken(t *testing.T) {
	a := start(t)
	token, phone := a.token(), a.signIn("ann", password)

	a.owner.Fails("invalid_credentials", "POST", "/auth/password", dtos.SetPasswordDto{CurrentPassword: "guess", NewPassword: newPassword})
	a.owner.Post[gusset.None]("/auth/password", dtos.SetPasswordDto{CurrentPassword: password, NewPassword: newPassword})

	a.owner.Fails("unauthorized", "GET", "/auth/me", nil)
	phone.Fails("unauthorized", "GET", "/auth/me", nil)
	a.owner = a.signIn("ann", newPassword)
	if w := a.send(a.Visitor(), "PUT", "/api/cli/upload?name=a", content, "Authorization", "Bearer "+token.Token); w.Code != 201 {
		t.Errorf("the token answers %d", w.Code)
	}
	a.owner.Delete[gusset.None]("/tokens/"+token.ID, nil)
	if w := a.send(a.Visitor(), "PUT", "/api/cli/upload?name=a", content, "Authorization", "Bearer "+token.Token); w.Code != 401 {
		t.Errorf("a revoked token answers %d", w.Code)
	}
}

func TestAnAdministratorResetsAndDeletesAUser(t *testing.T) {
	a := start(t)
	create := dtos.CreateUserDto{Username: "bob", Password: password}
	bob := a.owner.Post[dtos.UserDto]("/users/", create)
	a.owner.Fails("username_taken", "POST", "/users/", create)

	browser := a.signIn("bob", password)
	a.owner.Post[gusset.None]("/users/"+bob.ID+"/password", dtos.SetPasswordDto{NewPassword: newPassword})
	browser.Fails("unauthorized", "GET", "/auth/me", nil)

	browser = a.signIn("bob", newPassword)
	a.owner.Delete[gusset.None]("/users/"+bob.ID, nil)
	browser.Fails("unauthorized", "GET", "/auth/me", nil)
}

func TestASessionEndsAfterItsLifetime(t *testing.T) {
	a := start(t)
	a.Advance(models.SessionLifetime - time.Minute)
	a.owner.Get[dtos.UserDto]("/auth/me", nil)
	a.Advance(time.Minute)
	a.owner.Fails("unauthorized", "GET", "/auth/me", nil)
}

func TestAPasswordOfAVersionWithoutGusset(t *testing.T) {
	var dir string
	a := start(t, func(c *config.Config) { dir = c.DatabaseDir })
	db, err := sql.Open("sqlite", filepath.Join(dir, "dropla.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE user SET password_hash = ?", string(hash)); err != nil {
		t.Fatal(err)
	}

	a.signIn("ann", password)
	var stored string
	if err := db.QueryRow("SELECT password_hash FROM user").Scan(&stored); err != nil || secret.IsOldPassword(stored) {
		t.Errorf("after a sign-in, the hash is %q, %v", stored, err)
	}
	a.signIn("ann", password)
}
