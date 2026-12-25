package models

import (
	"time"

	"github.com/google/uuid"
	"github.com/skudra-go/ant"
)

// User is an account. IsAdmin grants server administration only — never access
// to another account's Shares. Every Share query filters on owner_id with no
// branch on IsAdmin, which is what makes Upload Box privacy hold against admins.
type User struct {
	ID           string `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	IsAdmin      bool   `json:"isAdmin"`

	// QuotaBytes nil means inherit the server default; 0 means unlimited.
	QuotaBytes *int64 `json:"quotaBytes,omitempty"`

	CreatedAt time.Time `json:"createdAt"`
}

func (User) Configure(b *ant.ModelBuilder[User]) {
	b.Table("user")
	ant.GenerateKey(b, &Users.ID, uuid.NewString)
	b.Index(&Users.Username).Unique()
}
