package main

import (
	"path/filepath"
	"testing"
	"time"

	"app/internal/config"
	"app/internal/database/models"
	"app/internal/dtos"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
	"github.com/bwees/gusset/secret"
	"github.com/glebarez/sqlite"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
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

// These are the tables of the last version without gusset.
const oldTables = `
CREATE TABLE user (id text, username text NOT NULL, password_hash text NOT NULL, is_admin numeric NOT NULL DEFAULT false, quota_bytes integer, created_at datetime, PRIMARY KEY (id));
CREATE TABLE session (token_hash text, user_id text NOT NULL, expires_at datetime NOT NULL, PRIMARY KEY (token_hash));
CREATE INDEX idx_session_user_id ON session(user_id);`

func TestASessionAndAPasswordOfAnOlderVersion(t *testing.T) {
	dir := t.TempDir()
	old, err := gorm.Open(sqlite.Open(filepath.Join(dir, "dropla.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	// The clock of a test begins in 2035.
	expires := time.Date(2035, time.January, 2, 0, 0, 0, 0, time.UTC)
	for _, query := range []*gorm.DB{
		old.Exec(oldTables),
		old.Exec("INSERT INTO user (id, username, password_hash) VALUES ('1', 'ann', ?)", string(hash)),
		old.Exec("INSERT INTO session VALUES (?, '1', ?)", secret.HashToken("old-token"), expires),
	} {
		if query.Error != nil {
			t.Fatal(query.Error)
		}
	}

	a := instance{t: t, App: gussettest.New(t, New, gussettest.Options[config.Config]{Config: func(c *config.Config) {
		c.DatabaseDir, c.UploadDir = dir, t.TempDir()
	}})}
	browser := a.Visitor().With("Cookie", "session=old-token")
	browser.Get[dtos.UserDto]("/auth/me", nil)

	a.signIn("ann", password)
	var stored string
	if err := old.Raw("SELECT password_hash FROM user").Scan(&stored).Error; err != nil || secret.IsOldPassword(stored) {
		t.Errorf("after a sign-in, the hash is %q, %v", stored, err)
	}
	a.signIn("ann", password)

	a.Advance(24 * time.Hour)
	browser.Fails("unauthorized", "GET", "/auth/me", nil)
}
