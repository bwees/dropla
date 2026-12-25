package database

import (
	"context"
	"errors"

	"app/internal/database/models"

	"github.com/skudra-go/ant"
)

// takeGormRows is the upgrade from v0.4.0, the last version with GORM. It removes the
// tables of GORM, after a copy of the database to dropla.db.v0.4.0, and gives a function
// that puts the rows into the new tables. ant writes the times again in UTC.
func (d *DB) takeGormRows(ctx context.Context) (putBack func() error, err error) {
	db := d.Tables
	files, err := ant.Raw[string](db, "SELECT file FROM pragma_database_list, sqlite_master WHERE sqlite_master.name = 'idx_user_username'").All(ctx)
	if err != nil || len(files) == 0 {
		return func() error { return nil }, err
	}
	if _, err := ant.Raw[any](db, "UPDATE share SET drop_session_id = '' WHERE drop_session_id IS NULL").Exec(ctx); err != nil {
		return nil, err
	}

	users, err1 := db.Users.All(ctx)
	sessions, err2 := db.Sessions.All(ctx)
	tokens, err3 := db.AccessTokens.All(ctx)
	shares, err4 := db.Shares.All(ctx)
	shareFiles, err5 := db.ShareFiles.All(ctx)
	uploads, err6 := db.PendingUploads.All(ctx)
	if err := errors.Join(err1, err2, err3, err4, err5, err6); err != nil {
		return nil, err
	}

	if _, err := ant.Raw[any](db, "VACUUM INTO ?", files[0]+".v0.4.0").Exec(ctx); err != nil {
		return nil, err
	}
	for _, table := range []string{"pending_upload", "share_file", "share", "access_token", "session", "user"} {
		if _, err := ant.Raw[any](db, "DROP TABLE "+table).Exec(ctx); err != nil {
			return nil, err
		}
	}

	return func() error {
		return db.Tx(ctx, func(tx *models.Tables) error {
			return errors.Join(
				insert(ctx, &tx.Users, users),
				insert(ctx, &tx.Sessions, sessions),
				insert(ctx, &tx.AccessTokens, tokens),
				insert(ctx, &tx.Shares, shares),
				insert(ctx, &tx.ShareFiles, shareFiles),
				insert(ctx, &tx.PendingUploads, uploads),
			)
		})
	}, nil
}

func insert[T any](ctx context.Context, table *ant.Table[T], rows []*T) error {
	_, err := table.InsertMany(ctx, rows)
	return err
}
