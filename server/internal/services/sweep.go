package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"app/internal/config"
	"app/internal/repositories"
	"app/internal/storage"

	"github.com/bwees/gusset"
)

const sweepSchedule = "services.SweepService.Sweep"

// SweepService owns every scheduled cleanup:
//
//  1. Shares whose expiry plus the grace period has passed. Expiry closes the
//     public link immediately; the data survives the grace window so an Upload Box
//     that lapses before its Owner collects does not eat the files.
//  2. Abandoned tus uploads.
//  3. Expired sessions.
//
// Every job is idempotent, and the sweep also runs once at startup so an instance
// that was down for a week catches up rather than waiting for the first tick.
type SweepService struct {
	config   config.Config
	shares   *repositories.SharesRepository
	sessions *repositories.SessionsRepository
	storage  *storage.Storage
	jobs     *gusset.Jobs
}

func NewSweepService(
	c config.Config,
	shares *repositories.SharesRepository,
	sessions *repositories.SessionsRepository,
	store *storage.Storage,
	jobs *gusset.Jobs,
) *SweepService {
	return &SweepService{config: c, shares: shares, sessions: sessions, storage: store, jobs: jobs}
}

func (s *SweepService) RegisterHandlers(h *gusset.Handlers) {
	h.Schedule("@every "+s.config.SweepInterval.String(), s.Sweep)
}

func (s *SweepService) OnStart(ctx context.Context) error {
	return s.jobs.RunSchedule(ctx, sweepSchedule)
}

func (s *SweepService) Sweep(ctx context.Context) error {
	return errors.Join(s.sweepExpiredShares(ctx), s.sweepAbandonedUploads(ctx), s.sessions.DeleteExpired())
}

func (s *SweepService) sweepExpiredShares(ctx context.Context) error {
	shares, err := s.shares.SweepableShares(s.config.ShareGracePeriod)
	if err != nil {
		return fmt.Errorf("expired shares: %w", err)
	}

	var errs []error
	for _, share := range shares {
		if err := s.storage.RemoveShare(share.ID); err != nil {
			errs = append(errs, fmt.Errorf("remove blobs of share %s: %w", share.ID, err))
			continue
		}
		if err := s.shares.Delete(share.ID); err != nil {
			errs = append(errs, fmt.Errorf("delete share %s: %w", share.ID, err))
			continue
		}
		slog.InfoContext(ctx, "sweep: deleted expired share past its grace period", "share", share.ID)
	}
	return errors.Join(errs...)
}

// sweepAbandonedUploads keys expiry off the upload's own file mtime, not the
// pending_upload row's creation time — an upload someone is actively resuming has
// a recent mtime but an old row, and deleting it would destroy work in progress.
func (s *SweepService) sweepAbandonedUploads(ctx context.Context) error {
	cutoff := time.Now().Add(-s.config.AbandonedUploadAfter)

	pending, err := s.shares.PendingUploadsOlderThan(cutoff)
	if err != nil {
		return fmt.Errorf("pending uploads: %w", err)
	}

	var errs []error
	for _, p := range pending {
		binPath := filepath.Join(s.storage.TusDir(), p.ID)

		if info, err := os.Stat(binPath); err == nil && info.ModTime().After(cutoff) {
			continue
		}

		_ = os.Remove(binPath)
		_ = os.Remove(binPath + ".info")

		if err := s.shares.DeletePendingUpload(p.ID); err != nil {
			errs = append(errs, fmt.Errorf("delete pending upload %s: %w", p.ID, err))
			continue
		}
		slog.InfoContext(ctx, "sweep: removed abandoned upload", "upload", p.ID)
	}
	return errors.Join(errs...)
}
