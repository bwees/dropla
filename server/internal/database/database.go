package database

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"app/internal/config"
	"app/internal/database/models"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open makes the directory itself, because GORM connects immediately.
func Open(c config.Config) (*gorm.DB, error) {
	if err := os.MkdirAll(c.DatabaseDir, 0o755); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	// WAL matters here: uploads, downloads and the cleanup sweeps all touch the
	// database concurrently, and the default journal mode serialises them. A
	// transaction that reads first and then writes needs the immediate lock.
	dsn := filepath.Join(c.DatabaseDir, "dropla.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_txlock=immediate"

	// A missing row is a normal outcome throughout the repository layer, which
	// maps it to a nil result, so GORM must not log it as an error.
	gormLogger := logger.New(log.New(os.Stderr, "", log.LstdFlags), logger.Config{
		SlowThreshold:             time.Second,
		LogLevel:                  logger.Warn,
		IgnoreRecordNotFoundError: true,
	})

	return gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: gormLogger})
}

// SQL gives gusset the database to close.
func SQL(db *gorm.DB) (*sql.DB, error) { return db.DB() }

type Tables struct{ db *gorm.DB }

func NewTables(db *gorm.DB) *Tables { return &Tables{db: db} }

func (t *Tables) Migrate(ctx context.Context) error {
	db := t.db.WithContext(ctx)
	err := db.AutoMigrate(
		&models.User{},
		&models.SessionTable{},
		&models.AccessToken{},
		&models.Share{},
		&models.ShareFile{},
		&models.PendingUpload{},
	)
	if err != nil {
		return err
	}
	return completeSessions(db)
}

// completeSessions fills the times of the sessions from a version that stored only
// their end, so that nobody must sign in again.
func completeSessions(db *gorm.DB) error {
	var old []models.SessionTable
	if err := db.Find(&old, "started_at IS NULL OR used_at IS NULL").Error; err != nil {
		return err
	}
	for _, s := range old {
		started := s.ExpiresAt.Add(-models.SessionLifetime)
		s.StartedAt, s.UsedAt = &started, &started
		if err := db.Save(&s).Error; err != nil {
			return err
		}
	}
	return nil
}
