package services

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"app/internal/config"
	"app/internal/database"
	"app/internal/database/models"
	"app/internal/repositories"
	"app/internal/storage"

	"github.com/google/uuid"
)

func newSharesService(t *testing.T) (*SharesService, *models.User) {
	t.Helper()

	c := config.Config{DatabaseDir: t.TempDir(), UploadDir: t.TempDir()}
	pool, err := database.Open(c)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	db, err := database.New(pool)
	if err != nil {
		t.Fatalf("read the models: %v", err)
	}
	if err := db.Migrate(t.Context()); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	users := repositories.NewUsersRepository(db)
	svc := NewSharesService(c, repositories.NewSharesRepository(db), users, storage.New(c), nil)

	user := &models.User{Username: "bwees", PasswordHash: "x"}
	if err := users.Create(user); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return svc, user
}

// upload reserves an upload whose bytes are complete, and returns their path.
func upload(t *testing.T, svc *SharesService, u models.PendingUpload) (models.PendingUpload, string) {
	t.Helper()
	u.ID, u.Name, u.DeclaredSize, u.Resumable = uuid.NewString(), "report.pdf", 5, true
	if err := svc.Reserve(&u); err != nil {
		t.Fatalf("reserve: %v", err)
	}
	path := filepath.Join(t.TempDir(), u.ID)
	if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	return u, path
}

// The point of deferring: a drop whose files never arrive must leave no Share.
func TestNoShareExistsUntilAFileLands(t *testing.T) {
	svc, user := newSharesService(t)
	u, _ := upload(t, svc, models.PendingUpload{OwnerID: user.ID, UploadSessionID: "drop", NewShare: true})

	if shares, err := svc.List(user.ID); err != nil || len(shares) != 0 {
		t.Fatalf("expected no share while the upload is in flight, got %d (err %v)", len(shares), err)
	}
	if err := svc.CancelUpload(t.Context(), u); err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if _, err := svc.ShareForUploadSession(user.ID, "drop"); !errors.Is(err, ErrShareNotFound) {
		t.Fatalf("expected ErrShareNotFound for a drop that never landed, got %v", err)
	}
}

// Every file of one drop belongs in the same Share, also when all of them land at
// the same moment, and also when gusset calls the method again after a crash.
func TestFilesOfOneDropMakeOneShare(t *testing.T) {
	const files = 8
	svc, user := newSharesService(t)

	var running sync.WaitGroup
	for range files {
		u, path := upload(t, svc, models.PendingUpload{OwnerID: user.ID, UploadSessionID: "drop", NewShare: true, NewShareTitle: "8 files"})
		running.Go(func() {
			if err := svc.SaveUpload(t.Context(), u, path); err != nil {
				t.Errorf("save: %v", err)
			}
			if err := os.WriteFile(path, []byte("hello"), 0o600); err != nil {
				t.Error(err)
			}
			if err := svc.SaveUpload(t.Context(), u, path); err != nil {
				t.Errorf("save again: %v", err)
			}
		})
	}
	running.Wait()

	shares, err := svc.List(user.ID)
	if err != nil || len(shares) != 1 || len(shares[0].Files) != files || shares[0].Title != "8 files" {
		t.Fatalf("one drop made these shares: %+v (err %v)", shares, err)
	}
	if used, err := svc.shares.OwnerUsage(user.ID); err != nil || used != files*5 {
		t.Fatalf("the reservations are still there: %d bytes (err %v)", used, err)
	}
	if _, err := svc.ShareForUploadSession("someone-else", "drop"); !errors.Is(err, ErrShareNotFound) {
		t.Fatalf("another account gets the share of the drop: %v", err)
	}
}

// The process can stop after the file is in its Share and before the database knows
// it. The browser then continues, so gusset must still find the bytes.
func TestAnUploadContinuesAfterACrashInSave(t *testing.T) {
	svc, user := newSharesService(t)
	u, path := upload(t, svc, models.PendingUpload{OwnerID: user.ID, UploadSessionID: "drop", NewShare: true})
	if err := svc.storage.Commit(path, u.ShareID, u.ID); err != nil {
		t.Fatalf("commit: %v", err)
	}

	if err := svc.SaveUpload(t.Context(), u, path); err != nil {
		t.Fatalf("save after the crash: %v", err)
	}
	share, err := svc.ShareForUploadSession(user.ID, "drop")
	if err != nil {
		t.Fatalf("share: %v", err)
	}
	if content, err := os.ReadFile(svc.storage.Path(share.ID, u.ID)); err != nil || string(content) != "hello" {
		t.Fatalf("the file has %q (err %v)", content, err)
	}
}

// A file that cannot move must leave nothing, so that the next attempt starts clean.
func TestAFailedMoveLeavesNoShare(t *testing.T) {
	svc, user := newSharesService(t)
	u, path := upload(t, svc, models.PendingUpload{OwnerID: user.ID, UploadSessionID: "drop", NewShare: true})
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	if err := svc.SaveUpload(t.Context(), u, path); err == nil {
		t.Fatal("the file does not exist, and the upload is saved")
	}
	if shares, err := svc.List(user.ID); err != nil || len(shares) != 0 {
		t.Fatalf("expected no share, got %+v (err %v)", shares, err)
	}
}

// The Owner can delete the Share at each moment of the last upload into it.
func TestADeletedShareStaysDeleted(t *testing.T) {
	inStorage := func(t *testing.T, svc *SharesService, u models.PendingUpload, path string) {
		if err := svc.storage.Commit(path, u.ShareID, u.ID); err != nil {
			t.Fatalf("commit: %v", err)
		}
	}
	for name, before := range map[string]func(*testing.T, *SharesService, models.PendingUpload, string){
		"before the save":                   func(*testing.T, *SharesService, models.PendingUpload, string) {},
		"between the file and the database": inStorage,
		"after a save that gusset does not know": func(t *testing.T, svc *SharesService, u models.PendingUpload, path string) {
			inStorage(t, svc, u, path)
			if err := svc.SaveStored(t.Context(), u); err != nil {
				t.Fatalf("save: %v", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, user := newSharesService(t)
			drop := models.PendingUpload{OwnerID: user.ID, UploadSessionID: "drop", NewShare: true}
			first, firstPath := upload(t, svc, drop)
			if err := svc.SaveUpload(t.Context(), first, firstPath); err != nil {
				t.Fatalf("save the first file: %v", err)
			}
			last, path := upload(t, svc, drop)
			before(t, svc, last, path)
			if err := svc.Delete(user.ID, last.ShareID); err != nil {
				t.Fatalf("delete: %v", err)
			}

			if err := svc.SaveUpload(t.Context(), last, path); !errors.Is(err, ErrShareNotFound) {
				t.Errorf("expected ErrShareNotFound, got %v", err)
			}
			if shares, err := svc.List(user.ID); err != nil || len(shares) != 0 {
				t.Errorf("the share is back: %+v (err %v)", shares, err)
			}
			if used, err := svc.shares.OwnerUsage(user.ID); err != nil || used != 0 {
				t.Errorf("the reservation is still there: %d bytes (err %v)", used, err)
			}
			if _, err := os.Stat(svc.storage.Path(last.ShareID, last.ID)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the file is still on the disk (err %v)", err)
			}
		})
	}
}

// The removal of a folder can take longer than the next upload of the same drop.
func TestADeletionDoesNotTouchTheNextShareOfADrop(t *testing.T) {
	svc, user := newSharesService(t)
	drop := models.PendingUpload{OwnerID: user.ID, UploadSessionID: "drop", NewShare: true}
	first, path := upload(t, svc, drop)
	if err := svc.SaveUpload(t.Context(), first, path); err != nil {
		t.Fatalf("save the first file: %v", err)
	}
	if err := svc.shares.Delete(first.ShareID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	next, path := upload(t, svc, drop)
	if err := svc.SaveUpload(t.Context(), next, path); err != nil {
		t.Fatalf("save the next file: %v", err)
	}
	if err := svc.storage.RemoveShare(first.ShareID); err != nil {
		t.Fatalf("remove the folder: %v", err)
	}

	if _, err := os.Stat(svc.storage.Path(next.ShareID, next.ID)); err != nil {
		t.Errorf("the next file is gone: %v", err)
	}
}

// A client can use one session for a drop and for a Share that exists.
func TestADropKeepsItsShareNextToAnUploadIntoADifferentOne(t *testing.T) {
	svc, user := newSharesService(t)
	drop := models.PendingUpload{OwnerID: user.ID, UploadSessionID: "drop", NewShare: true}
	other := &models.Share{ID: "0", AccessToken: "other", OwnerID: user.ID, Mode: models.ShareModeSend}
	if err := svc.shares.Create(other); err != nil {
		t.Fatalf("create: %v", err)
	}
	first, firstPath := upload(t, svc, drop)
	u, path := upload(t, svc, models.PendingUpload{OwnerID: user.ID, ShareID: other.ID, UploadSessionID: "drop"})
	if err := svc.SaveUpload(t.Context(), u, path); err != nil {
		t.Fatalf("save into the other share: %v", err)
	}
	if err := svc.SaveUpload(t.Context(), first, firstPath); err != nil {
		t.Fatalf("save the first file: %v", err)
	}

	if next, _ := upload(t, svc, drop); next.ShareID != first.ShareID {
		t.Errorf("the next file goes to %s, want %s", next.ShareID, first.ShareID)
	}
	if found, err := svc.ShareForUploadSession(user.ID, "drop"); err != nil || found.ID != first.ShareID {
		t.Errorf("the session has the share %+v, want %s (err %v)", found, first.ShareID, err)
	}
}

// gusset also cancels an upload whose save it does not know.
func TestACancelRemovesOnlyAnUnsavedFile(t *testing.T) {
	svc, user := newSharesService(t)
	u, path := upload(t, svc, models.PendingUpload{OwnerID: user.ID, UploadSessionID: "drop", NewShare: true})
	blob := svc.storage.Path(u.ShareID, u.ID)

	for _, save := range []bool{true, false} {
		if err := svc.storage.Commit(path, u.ShareID, u.ID); err != nil {
			t.Fatalf("commit: %v", err)
		}
		if save {
			if err := svc.SaveStored(t.Context(), u); err != nil {
				t.Fatalf("save: %v", err)
			}
		} else if err := svc.shares.Delete(u.ShareID); err != nil {
			t.Fatalf("delete: %v", err)
		}
		if err := svc.CancelUpload(t.Context(), u); err != nil {
			t.Fatalf("cancel: %v", err)
		}
		if _, err := os.Stat(blob); (err == nil) != save {
			t.Errorf("saved: %v, and the file: %v", save, err)
		}
	}
}
