package authkit

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

type User struct {
	ID          string
	Name        string
	Role        string
	Provider    string
	Subject     string
	CreatedAt   time.Time
	Credentials []webauthn.Credential
}

func (u *User) WebAuthnID() []byte {
	if u == nil {
		return nil
	}
	id, _ := base64.RawURLEncoding.DecodeString(u.ID)
	return id
}
func (u *User) WebAuthnName() string {
	if u == nil {
		return ""
	}
	return u.Name
}
func (u *User) WebAuthnDisplayName() string { return u.WebAuthnName() }
func (u *User) WebAuthnCredentials() []webauthn.Credential {
	if u == nil {
		return nil
	}
	return u.Credentials
}

type Invitation struct {
	Hash      string
	Name      string
	CreatedBy string
	ExpiresAt time.Time
}

// Store is the persistence boundary between the shared authentication library
// and an application's existing data store.
type Store interface {
	CountUsers(context.Context) (int, error)
	UserByID(context.Context, string) (*User, error)
	UserByCredential(context.Context, []byte, []byte) (*User, error)
	UserByIdentity(context.Context, string, string) (*User, error)
	CreateFirstUser(context.Context, *User) error
	CreateInvitedUser(context.Context, string, *User) error
	PutCredential(context.Context, string, webauthn.Credential, bool) error
	InvitationByHash(context.Context, string) (*Invitation, error)
	CreateInvitation(context.Context, Invitation) error
	ListUsers(context.Context) ([]User, error)
	SetUserRole(context.Context, string, string) error
	DeleteUser(context.Context, string) error
	CreateSession(context.Context, string, string, time.Time) error
	UserForSession(context.Context, string) (*User, error)
	DeleteSession(context.Context, string) error
}

func HashSecret(value string) string {
	hash := sha256.Sum256([]byte(value))
	return hex.EncodeToString(hash[:])
}
