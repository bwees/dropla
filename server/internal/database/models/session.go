package models

import (
	"time"

	"github.com/bwees/gusset/session"
	"github.com/skudra-go/ant"
)

const SessionLifetime = 30 * 24 * time.Hour

type Session struct {
	session.Fields
	UserID string
	User   *User
}

func (Session) Configure(b *ant.ModelBuilder[Session]) {
	b.Table("session")
	b.Key(&Sessions.TokenHash)
	b.BelongsTo(&Sessions.User).NoForeignKey()
	b.Index(&Sessions.UserID)
}

// AccessToken authorises CLI uploads. Kept separate from the password so a
// leaked script credential can be revoked on its own — changing a password drops
// every session, which would otherwise be the only remedy.
type AccessToken struct {
	ID         string     `json:"id"`
	UserID     string     `json:"-"`
	Name       string     `json:"name"`
	TokenHash  string     `json:"-"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt,omitempty"`
}

func (AccessToken) Configure(b *ant.ModelBuilder[AccessToken]) {
	b.Table("access_token")
	b.Index(&AccessTokens.UserID)
	b.Index(&AccessTokens.TokenHash).Unique()
}
