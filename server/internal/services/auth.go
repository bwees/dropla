package services

import (
	"cmp"
	"context"
	"strings"

	"app/internal/config"
	"app/internal/database/models"
	"app/internal/dtos"
	"app/internal/repositories"
	"app/internal/tokens"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/apperr"
	"github.com/bwees/gusset/secret"
	"github.com/bwees/gusset/session"
)

type AuthService struct {
	config   config.Config
	users    *repositories.UsersRepository
	devices  *repositories.SessionsRepository
	sessions *session.Sessions[models.Session]
	access   *repositories.AccessTokensRepository
	shares   *repositories.SharesRepository
}

func NewAuthService(
	c config.Config,
	users *repositories.UsersRepository,
	devices *repositories.SessionsRepository,
	sessions *session.Sessions[models.Session],
	access *repositories.AccessTokensRepository,
	shares *repositories.SharesRepository,
) *AuthService {
	return &AuthService{config: c, users: users, devices: devices, sessions: sessions, access: access, shares: shares}
}

func (s *AuthService) SetupRequired() (bool, error) {
	count, err := s.users.Count()
	return count == 0, err
}

func (s *AuthService) Setup(dto dtos.CreateUserDto) (*models.User, error) {
	required, err := s.SetupRequired()
	if err != nil {
		return nil, err
	}
	if !required {
		return nil, ErrSetupComplete
	}
	return s.createUser(dto.Username, dto.Password, true)
}

func (s *AuthService) CreateUser(dto dtos.CreateUserDto) (*models.User, error) {
	return s.createUser(dto.Username, dto.Password, dto.IsAdmin)
}

func (s *AuthService) createUser(username, password string, isAdmin bool) (*models.User, error) {
	username = strings.TrimSpace(username)

	existing, err := s.users.GetByUsername(username)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrUsernameTaken
	}

	user := &models.User{Username: username, PasswordHash: secret.HashPassword(password), IsAdmin: isAdmin}
	if err := s.users.Create(user); err != nil {
		return nil, err
	}
	return user, nil
}

func (s *AuthService) ListUsers() ([]*models.User, error) { return s.users.List() }

// DeleteUser cascades to the account's Shares, their files and their blobs.
// Links the user handed out stop working, and none of it is recoverable — the
// caller is expected to have warned first. Blob removal is the caller's job via
// the returned Share ids, since this layer does not touch the filesystem.
func (s *AuthService) DeleteUser(id string) ([]string, error) {
	shareIDs, err := s.shares.DeleteForOwner(id)
	if err != nil {
		return nil, err
	}
	if err := s.devices.DeleteForUser(id); err != nil {
		return nil, err
	}
	if err := s.access.DeleteForUser(id); err != nil {
		return nil, err
	}
	return shareIDs, s.users.Delete(id)
}

func (s *AuthService) Login(ctx context.Context, dto dtos.LoginDto) (*models.User, gusset.Secret, error) {
	user, err := s.users.GetByUsername(strings.TrimSpace(dto.Username))
	if err != nil {
		return nil, "", err
	}
	if user == nil {
		user = &models.User{} // CheckPassword needs the same time without a hash
	}
	if !secret.CheckPassword(dto.Password, user.PasswordHash) {
		return nil, "", ErrInvalidCredentials
	}
	if secret.IsOldPassword(user.PasswordHash) {
		if err := s.users.UpgradePassword(user.ID, user.PasswordHash, secret.HashPassword(dto.Password)); err != nil {
			return nil, "", err
		}
	}

	token, err := s.sessions.Start(ctx, &models.Session{UserID: user.ID})
	return user, token, err
}

func (s *AuthService) Logout(ctx context.Context, current *models.Session) error {
	return s.sessions.End(ctx, current)
}

// ChangeOwnPassword requires the current password. Like a reset, it drops every
// session for the user: people change passwords because they suspect compromise,
// so a change that left an attacker's session alive would be a false promise.
func (s *AuthService) ChangeOwnPassword(userID string, dto dtos.SetPasswordDto) error {
	user, err := s.users.GetByID(userID)
	if err != nil {
		return err
	}
	if user == nil {
		return ErrNotFound
	}
	if !secret.CheckPassword(dto.CurrentPassword, user.PasswordHash) {
		return ErrInvalidCredentials
	}
	return s.setPassword(userID, dto.NewPassword)
}

// ResetPassword is the admin path and needs no current password. Admins may
// reset anyone including other admins: they can already delete any account, so
// withholding this would guard a lesser power than one they hold.
func (s *AuthService) ResetPassword(userID, newPassword string) error {
	user, err := s.users.GetByID(userID)
	if err != nil {
		return err
	}
	if user == nil {
		return ErrNotFound
	}
	return s.setPassword(userID, newPassword)
}

// ResetPasswordOf is ResetPassword for the operator, who knows only the name.
func (s *AuthService) ResetPasswordOf(username, newPassword string) error {
	user, err := s.users.GetByUsername(username)
	if err != nil {
		return err
	}
	if user == nil {
		return apperr.NotFound("no such user %q", username)
	}
	return s.setPassword(user.ID, newPassword)
}

func (s *AuthService) setPassword(userID, password string) error {
	if err := s.users.UpdatePassword(userID, secret.HashPassword(password)); err != nil {
		return err
	}
	return s.devices.DeleteForUser(userID)
}

func (s *AuthService) SetQuota(userID string, quota *int64) error {
	return s.users.UpdateQuota(userID, quota)
}

// CreateAccessToken returns the secret exactly once, inlined into a runnable
// command. Nothing re-displays it, which is the point of storing only the hash.
// The command uses origin when no public address is configured.
func (s *AuthService) CreateAccessToken(userID, name, origin string) (*dtos.AccessTokenCreatedDto, error) {
	token := tokens.Access()
	record := &models.AccessToken{
		ID:        uuidString(),
		UserID:    userID,
		Name:      strings.TrimSpace(name),
		TokenHash: secret.HashToken(token),
	}
	if err := s.access.Create(record); err != nil {
		return nil, err
	}

	base := cmp.Or(string(s.config.PublicBaseURL), origin)

	return &dtos.AccessTokenCreatedDto{
		ID:    record.ID,
		Name:  record.Name,
		Token: token,
		Command: "curl -T ./file.zip \\\n" +
			"  -H \"Authorization: Bearer " + token + "\" \\\n  " +
			base + "/api/cli/upload | jq -r .url",
	}, nil
}

func (s *AuthService) ListAccessTokens(userID string) ([]*models.AccessToken, error) {
	return s.access.ListForUser(userID)
}

func (s *AuthService) DeleteAccessToken(userID, id string) error {
	deleted, err := s.access.Delete(userID, id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrNotFound
	}
	return nil
}

// AuthenticateAccessToken resolves a CLI bearer token to its owner.
func (s *AuthService) AuthenticateAccessToken(token string) (*models.User, error) {
	if token == "" {
		return nil, ErrInvalidCredentials
	}

	record, err := s.access.GetByHash(secret.HashToken(token))
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, ErrInvalidCredentials
	}

	user, err := s.users.GetByID(record.UserID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrInvalidCredentials
	}

	_ = s.access.TouchLastUsed(record.ID)
	return user, nil
}

func (s *AuthService) QuotaFor(user *models.User) int64 {
	if user.QuotaBytes != nil {
		return *user.QuotaBytes
	}
	return s.config.DefaultUserQuotaBytes
}
