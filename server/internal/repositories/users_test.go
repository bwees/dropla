package repositories_test

import (
	"testing"

	"app/internal/config"
	"app/internal/database"
	"app/internal/database/models"
	"app/internal/repositories"
)

// An administrator can reset a password while its owner signs in with the old one.
func TestAnUpgradeDoesNotReplaceANewPassword(t *testing.T) {
	pool, err := database.Open(config.Config{DatabaseDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.New(pool)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	users := repositories.NewUsersRepository(db)
	user := &models.User{Username: "ann", PasswordHash: "reset"}
	if err := users.Create(user); err != nil {
		t.Fatal(err)
	}

	for _, step := range []struct{ old, want string }{{"before the reset", "reset"}, {"reset", "upgraded"}} {
		if err := users.UpgradePassword(user.ID, step.old, "upgraded"); err != nil {
			t.Fatal(err)
		}
		if found, err := users.GetByID(user.ID); err != nil || found.PasswordHash != step.want {
			t.Errorf("the hash is %q, want %q (err %v)", found.PasswordHash, step.want, err)
		}
	}
}
