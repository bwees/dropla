package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"app/internal/config"
	"app/internal/repositories"
	"app/internal/storage"

	"github.com/bwees/gusset"
)

// SweepService deletes Shares whose expiry plus the grace period has passed.
// Expiry closes the public link immediately; the data survives the grace window so
// an Upload Box that lapses before its Owner collects does not eat the files.
type SweepService struct {
	config  config.Config
	shares  *repositories.SharesRepository
	storage *storage.Storage
}

func NewSweepService(
	c config.Config,
	shares *repositories.SharesRepository,
	store *storage.Storage,
) *SweepService {
	return &SweepService{config: c, shares: shares, storage: store}
}

func (s *SweepService) RegisterHandlers(h *gusset.Handlers) {
	h.Every(s.config.SweepInterval, s.sweepExpiredShares)
}

// OnStart runs before the first request, so it cannot see an upload that runs.
func (s *SweepService) OnStart(context.Context) error { return s.shares.DeleteInterruptedUploads() }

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
