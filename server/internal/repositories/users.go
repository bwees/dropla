package repositories

import (
	"context"
	"errors"
	"time"

	"app/internal/database"
	"app/internal/database/models"

	"github.com/bwees/gusset/apperr"
	"github.com/skudra-go/ant"
)

type UsersRepository struct {
	db *models.Tables
}

func NewUsersRepository(db *database.DB) *UsersRepository {
	return &UsersRepository{db: db.Tables}
}

// notFoundAsNil lets callers distinguish "absent" from "failed" without
// inspecting ORM errors at every call site.
func notFoundAsNil[T any](out *T, err error) (*T, error) {
	if errors.Is(err, ant.ErrNotFound) {
		return nil, nil
	}
	return out, err
}

func (r *UsersRepository) Create(user *models.User) error {
	return r.db.Users.Insert(context.Background(), user)
}

func (r *UsersRepository) Count() (int64, error) {
	return r.db.Users.Count(context.Background())
}

func (r *UsersRepository) List() ([]*models.User, error) {
	return r.db.Users.OrderBy(&models.Users.Username).All(context.Background())
}

func (r *UsersRepository) GetByUsername(username string) (*models.User, error) {
	return notFoundAsNil(r.db.Users.Where(ant.Eq(&models.Users.Username, username)).First(context.Background()))
}

func (r *UsersRepository) GetByID(id string) (*models.User, error) {
	return notFoundAsNil(r.db.Users.Find(context.Background(), id))
}

func (r *UsersRepository) UpdatePassword(id, hash string) error {
	_, err := r.db.Users.Where(ant.Eq(&models.Users.ID, id)).
		Update(context.Background(), ant.Set(&models.Users.PasswordHash, hash))
	return err
}

// UpgradePassword keeps a password that somebody set after the caller read old.
func (r *UsersRepository) UpgradePassword(id, old, hash string) error {
	_, err := r.db.Users.Where(ant.Eq(&models.Users.ID, id), ant.Eq(&models.Users.PasswordHash, old)).
		Update(context.Background(), ant.Set(&models.Users.PasswordHash, hash))
	return err
}

func (r *UsersRepository) UpdateQuota(id string, quota *int64) error {
	_, err := r.db.Users.Where(ant.Eq(&models.Users.ID, id)).
		Update(context.Background(), ant.Set(&models.Users.QuotaBytes, quota))
	return err
}

func (r *UsersRepository) Delete(id string) error {
	_, err := r.db.Users.Where(ant.Eq(&models.Users.ID, id)).Delete(context.Background())
	return err
}

type SessionsRepository struct {
	db *models.Tables
}

func NewSessionsRepository(db *database.DB) *SessionsRepository {
	return &SessionsRepository{db: db.Tables}
}

func (r *SessionsRepository) Create(ctx context.Context, s *models.Session) error {
	return r.db.Sessions.InsertOnly(ctx, s)
}

func (r *SessionsRepository) ByTokenHash(ctx context.Context, hash string) (*models.Session, error) {
	s, err := r.db.Sessions.IncludeOne(&models.Sessions.User).Find(ctx, hash)
	if errors.Is(err, ant.ErrNotFound) {
		err = apperr.NotFound("session not found")
	}
	return s, err
}

func (r *SessionsRepository) Touch(ctx context.Context, hash string, usedAt time.Time) error {
	_, err := r.db.Sessions.Where(ant.Eq(&models.Sessions.TokenHash, hash)).Update(ctx, ant.Set(&models.Sessions.UsedAt, usedAt))
	return err
}

func (r *SessionsRepository) Delete(ctx context.Context, sessions ...*models.Session) error {
	hashes := make([]string, len(sessions))
	for i, s := range sessions {
		hashes[i] = s.TokenHash
	}
	_, err := r.db.Sessions.Where(ant.In(&models.Sessions.TokenHash, hashes...)).Delete(ctx)
	return err
}

func (r *SessionsRepository) DeleteOld(ctx context.Context, usedAt, startedAt time.Time) error {
	old := ant.Or(ant.Lt(&models.Sessions.UsedAt, usedAt), ant.Lt(&models.Sessions.StartedAt, startedAt))
	_, err := r.db.Sessions.Where(old).Delete(ctx)
	return err
}

func (r *SessionsRepository) DeleteForUser(userID string) error {
	_, err := r.db.Sessions.Where(ant.Eq(&models.Sessions.UserID, userID)).Delete(context.Background())
	return err
}

type AccessTokensRepository struct {
	db *models.Tables
}

func NewAccessTokensRepository(db *database.DB) *AccessTokensRepository {
	return &AccessTokensRepository{db: db.Tables}
}

func (r *AccessTokensRepository) Create(t *models.AccessToken) error {
	return r.db.AccessTokens.Insert(context.Background(), t)
}

func (r *AccessTokensRepository) ListForUser(userID string) ([]*models.AccessToken, error) {
	return r.db.AccessTokens.Where(ant.Eq(&models.AccessTokens.UserID, userID)).
		OrderByDesc(&models.AccessTokens.CreatedAt).All(context.Background())
}

func (r *AccessTokensRepository) GetByHash(hash string) (*models.AccessToken, error) {
	return notFoundAsNil(r.db.AccessTokens.Where(ant.Eq(&models.AccessTokens.TokenHash, hash)).
		First(context.Background()))
}

func (r *AccessTokensRepository) TouchLastUsed(id string) error {
	now := time.Now()
	_, err := r.db.AccessTokens.Where(ant.Eq(&models.AccessTokens.ID, id)).
		Update(context.Background(), ant.Set(&models.AccessTokens.LastUsedAt, &now))
	return err
}

func (r *AccessTokensRepository) Delete(userID, id string) (bool, error) {
	n, err := r.db.AccessTokens.
		Where(ant.Eq(&models.AccessTokens.ID, id), ant.Eq(&models.AccessTokens.UserID, userID)).
		Delete(context.Background())
	return n > 0, err
}

func (r *AccessTokensRepository) DeleteForUser(userID string) error {
	_, err := r.db.AccessTokens.Where(ant.Eq(&models.AccessTokens.UserID, userID)).Delete(context.Background())
	return err
}
