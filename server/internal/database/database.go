package database

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"app/internal/config"
	"app/internal/database/models"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/sqlite"
	"github.com/skudra-go/ant/migrate"
	_ "modernc.org/sqlite"
)

// The files that go run ./tools/schema diff <name> writes.
//
//go:embed migrations
var migrations embed.FS

func Open(c config.Config) (*sql.DB, error) {
	if err := os.MkdirAll(c.DatabaseDir, 0o755); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	// WAL matters here: uploads, downloads and the cleanup sweeps all touch the
	// database concurrently, and the default journal mode serialises them. A
	// transaction that reads first and then writes needs the immediate lock.
	return sql.Open("sqlite", filepath.Join(c.DatabaseDir, "dropla.db")+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_txlock=immediate")
}

// DB gives a repository the tables.
type DB struct{ Tables *models.Tables }

func New(pool *sql.DB) (*DB, error) {
	tables, err := ant.Wrap[models.Tables](sqlite.Dialect, pool, ant.WithLogger(slog.Default(), ant.SlowThreshold(time.Second)))
	return &DB{Tables: tables}, err
}

func (d *DB) Migrate(ctx context.Context) error {
	putBack, err := d.takeGormRows(ctx)
	if err != nil {
		return err
	}
	if err := migrate.Up(ctx, d.Tables, migrate.Config{FS: migrations, Dir: "migrations"}); err != nil {
		return err
	}
	return putBack()
}
