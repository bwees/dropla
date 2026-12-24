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
	// database concurrently, and the default journal mode serialises them.
	dsn := filepath.Join(c.DatabaseDir, "dropla.db") + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"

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
	return t.db.WithContext(ctx).AutoMigrate(
		&models.User{},
		&models.Session{},
		&models.AccessToken{},
		&models.Share{},
		&models.ShareFile{},
		&models.PendingUpload{},
	)
}
