package models

import (
	"time"

	"github.com/bwees/gusset/session"
)

const (
	SessionLifetime = 30 * 24 * time.Hour

	sessionTable = "session"
)

type Session struct {
	session.Fields
	UserID string
	User   *User
	// ExpiresAt is for a version of dropla without StartedAt, which still reads
	// this table after a rollback.
	ExpiresAt time.Time
}

func (Session) TableName() string { return sessionTable }

// SessionTable is Session for the migration, because session.Fields has no keys.
type SessionTable struct {
	TokenHash string    `gorm:"primaryKey"`
	UserID    string    `gorm:"index;not null"`
	ExpiresAt time.Time `gorm:"not null"`
	StartedAt *time.Time
	UsedAt    *time.Time
}

func (SessionTable) TableName() string { return sessionTable }

// AccessToken authorises CLI uploads. Kept separate from the password so a
// leaked script credential can be revoked on its own — changing a password drops
// every session, which would otherwise be the only remedy.
type AccessToken struct {
	ID         string     `gorm:"primaryKey" json:"id"`
	UserID     string     `gorm:"index;not null" json:"-"`
	Name       string     `gorm:"not null" json:"name"`
	TokenHash  string     `gorm:"uniqueIndex;not null" json:"-"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

func (AccessToken) TableName() string { return "access_token" }
