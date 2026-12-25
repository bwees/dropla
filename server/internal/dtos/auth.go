package dtos

import "time"

type LoginDto struct {
	Username string `json:"username" minLength:"1"`
	Password string `json:"password" minLength:"1"`
}

type CreateUserDto struct {
	Username string `json:"username" minLength:"1"`
	Password string `json:"password" minLength:"8"`
	IsAdmin  bool   `json:"isAdmin,omitzero"`
}

type SetPasswordDto struct {
	// CurrentPassword is required when changing your own password and ignored
	// when an admin resets someone else's.
	CurrentPassword string `json:"currentPassword,omitzero"`
	NewPassword     string `json:"newPassword" minLength:"8"`
}

type SetQuotaDto struct {
	// QuotaBytes nil inherits the server default; 0 means unlimited.
	QuotaBytes *int64 `json:"quotaBytes"`
}

type UserDto struct {
	ID         string `json:"id"`
	Username   string `json:"username"`
	IsAdmin    bool   `json:"isAdmin"`
	QuotaBytes *int64 `json:"quotaBytes,omitempty"`
}

type SetupStatusDto struct {
	SetupRequired bool `json:"setupRequired"`
}

type CreateAccessTokenDto struct {
	Name string `json:"name" minLength:"1"`
}

// AccessTokenCreatedDto carries the only moment the secret is ever readable,
// together with a ready-to-run command so the token never has to be re-displayed.
type AccessTokenCreatedDto struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Token   string `json:"token"`
	Command string `json:"command"`
}

type AccessTokenDto struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}
