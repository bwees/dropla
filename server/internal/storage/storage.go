// Package storage keeps uploaded blobs on disk. Files are addressed only by the
// Share and file UUIDs, never by their original names, so nothing a visitor
// supplies ever reaches the filesystem.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"app/internal/config"
)

const (
	// oldPartsDir has uploads from before dropla used gusset. They cannot continue.
	oldPartsDir = "incoming"

	blobPermissions = 0o644
	partSuffix      = ".part" // of a copy that is not complete
)

type Storage struct {
	root string
}

func New(c config.Config) *Storage { return &Storage{root: c.UploadDir} }

func (s *Storage) OnStart(context.Context) error {
	if err := os.MkdirAll(s.root, 0o755); err != nil {
		return fmt.Errorf("create upload dir: %w", err)
	}
	if err := os.RemoveAll(filepath.Join(s.root, oldPartsDir)); err != nil {
		slog.Warn("could not remove the unfinished uploads of an older version", "error", err)
	}
	return nil
}

// Root is where tusd keeps its own state, alongside the committed blobs.
func (s *Storage) Root() string { return s.root }

func (s *Storage) ShareDir(shareID string) string {
	return filepath.Join(s.root, "shares", shareID)
}

func (s *Storage) Path(shareID, fileID string) string {
	return filepath.Join(s.ShareDir(shareID), fileID)
}

// Commit puts a completed upload into its Share. It keeps src if it can, because the
// process can stop before the database knows the file, and the upload then continues
// from src. A second call for the same file changes nothing.
func (s *Storage) Commit(src, shareID, fileID string) error {
	if err := os.MkdirAll(s.ShareDir(shareID), 0o755); err != nil {
		return err
	}

	if err := os.Chmod(src, blobPermissions); err != nil {
		return err
	}

	dst := s.Path(shareID, fileID)
	if err := os.Link(src, dst); err == nil || errors.Is(err, fs.ErrExist) {
		return nil
	}
	// Some network drives have no hard links. A copy of a large file is slow, so it is
	// only for a Share on a different drive.
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	return copyFile(src, dst)
}

// copyFile gives the copy its name last, so that dst is always complete.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	part := dst + partSuffix
	out, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, blobPermissions)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if err := errors.Join(err, out.Close()); err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, dst)
}

// Write streams a reader straight to a Share, used by the CLI path where there
// is no tus upload to commit.
func (s *Storage) Write(shareID, fileID string, r io.Reader) (int64, error) {
	if err := os.MkdirAll(s.ShareDir(shareID), 0o755); err != nil {
		return 0, err
	}

	dst := s.Path(shareID, fileID)
	f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, blobPermissions)
	if err != nil {
		return 0, err
	}

	written, err := io.Copy(f, r)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(dst)
		return 0, err
	}
	return written, nil
}

func (s *Storage) Open(shareID, fileID string) (*os.File, error) {
	return os.Open(s.Path(shareID, fileID))
}

func (s *Storage) Remove(shareID, fileID string) error {
	for _, name := range []string{s.Path(shareID, fileID), s.Path(shareID, fileID) + partSuffix} {
		if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (s *Storage) RemoveShare(shareID string) error {
	if err := os.RemoveAll(s.ShareDir(shareID)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// FreeBytes reports free space on the upload volume. Quotas have no global
// ceiling, so they can over-commit the disk and an admin needs to see this.
func (s *Storage) FreeBytes() (int64, error) {
	return freeBytes(s.root)
}
