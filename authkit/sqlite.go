package authkit

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

// SQLiteStore persists authkit data in the application's SQLite database.
// The auth_* tables are namespaced and can coexist with app-owned tables.
type SQLiteStore struct{ db *sql.DB }

func NewSQLiteStore(db *sql.DB) (*SQLiteStore, error) {
	if db == nil {
		return nil, errors.New("authkit: SQLite database is required")
	}
	store := &SQLiteStore{db: db}
	if err := store.Migrate(context.Background()); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *SQLiteStore) Migrate(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS auth_users (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			role TEXT NOT NULL,
			created_at INTEGER NOT NULL
		);
		CREATE TABLE IF NOT EXISTS auth_credentials (
			credential_id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			credential_json BLOB NOT NULL
		);
		CREATE INDEX IF NOT EXISTS auth_credentials_user_id ON auth_credentials(user_id);
		CREATE TABLE IF NOT EXISTS auth_identities (
			provider TEXT NOT NULL,
			subject TEXT NOT NULL,
			user_id TEXT NOT NULL,
			PRIMARY KEY (provider, subject)
		);
		CREATE INDEX IF NOT EXISTS auth_identities_user_id ON auth_identities(user_id);
		CREATE TABLE IF NOT EXISTS auth_invitations (
			hash TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			created_by TEXT NOT NULL,
			expires_at INTEGER NOT NULL
		);
		CREATE TABLE IF NOT EXISTS auth_sessions (
			hash TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			expires_at INTEGER NOT NULL
		);
		CREATE INDEX IF NOT EXISTS auth_sessions_user_id ON auth_sessions(user_id);
	`)
	return err
}

func (s *SQLiteStore) CountUsers(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM auth_users").Scan(&count)
	return count, err
}

func (s *SQLiteStore) UserByID(ctx context.Context, id string) (*User, error) {
	user := &User{ID: id}
	var created int64
	err := s.db.QueryRowContext(ctx, "SELECT name, role, created_at FROM auth_users WHERE id = ?", id).Scan(&user.Name, &user.Role, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	user.CreatedAt = time.Unix(created, 0).UTC()
	rows, err := s.db.QueryContext(ctx, "SELECT credential_json FROM auth_credentials WHERE user_id = ? ORDER BY credential_id", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var encoded []byte
		var credential webauthn.Credential
		if err := rows.Scan(&encoded); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(encoded, &credential); err != nil {
			return nil, err
		}
		user.Credentials = append(user.Credentials, credential)
	}
	return user, rows.Err()
}

func (s *SQLiteStore) UserByCredential(ctx context.Context, rawID, handle []byte) (*User, error) {
	userID := base64.RawURLEncoding.EncodeToString(handle)
	var storedID string
	err := s.db.QueryRowContext(ctx, `SELECT credential_id FROM auth_credentials
		WHERE user_id = ? AND credential_id = ?`, userID, base64.RawURLEncoding.EncodeToString(rawID)).Scan(&storedID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("authkit: unknown passkey")
	}
	if err != nil {
		return nil, err
	}
	return s.UserByID(ctx, userID)
}

func (s *SQLiteStore) UserByIdentity(ctx context.Context, provider, subject string) (*User, error) {
	var userID string
	err := s.db.QueryRowContext(ctx, `SELECT user_id FROM auth_identities WHERE provider = ? AND subject = ?`, provider, subject).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	user, err := s.UserByID(ctx, userID)
	if user != nil {
		user.Provider, user.Subject = provider, subject
	}
	return user, err
}

func (s *SQLiteStore) CreateFirstUser(ctx context.Context, user *User) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var count int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM auth_users").Scan(&count); err != nil {
		return err
	}
	if count != 0 || user == nil || (len(user.Credentials) == 0 && (user.Provider == "" || user.Subject == "")) {
		return errors.New("authkit: first-user setup is unavailable")
	}
	user.Role = "admin"
	if err := insertUser(ctx, tx, user); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) CreateInvitedUser(ctx context.Context, inviteHash string, user *User) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var name string
	var expires int64
	if err := tx.QueryRowContext(ctx, "SELECT name, expires_at FROM auth_invitations WHERE hash = ?", inviteHash).Scan(&name, &expires); err != nil {
		return errors.New("authkit: invitation was used or expired")
	}
	if time.Unix(expires, 0).Before(time.Now()) {
		return errors.New("authkit: invitation was used or expired")
	}
	if user == nil || (len(user.Credentials) == 0 && (user.Provider == "" || user.Subject == "")) {
		return errors.New("authkit: passkey required")
	}
	user.Name = name
	user.Role = "member"
	if err := insertUser(ctx, tx, user); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM auth_invitations WHERE hash = ?", inviteHash); err != nil {
		return err
	}
	return tx.Commit()
}

func insertUser(ctx context.Context, tx *sql.Tx, user *User) error {
	if user == nil || user.ID == "" || user.Name == "" || user.Role == "" || (len(user.Credentials) == 0 && (user.Provider == "" || user.Subject == "")) {
		return errors.New("authkit: incomplete user")
	}
	created := user.CreatedAt
	if created.IsZero() {
		created = time.Now().UTC()
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO auth_users (id, name, role, created_at) VALUES (?, ?, ?, ?)", user.ID, user.Name, user.Role, created.Unix()); err != nil {
		return err
	}
	for _, credential := range user.Credentials {
		if err := insertCredential(ctx, tx, user.ID, credential); err != nil {
			return err
		}
	}
	if user.Provider != "" && user.Subject != "" {
		if _, err := tx.ExecContext(ctx, `INSERT INTO auth_identities (provider, subject, user_id) VALUES (?, ?, ?)`, user.Provider, user.Subject, user.ID); err != nil {
			return err
		}
	}
	return nil
}

func insertCredential(ctx context.Context, tx *sql.Tx, userID string, credential webauthn.Credential) error {
	encoded, err := json.Marshal(credential)
	if err != nil {
		return err
	}
	credentialID := base64.RawURLEncoding.EncodeToString(credential.ID)
	_, err = tx.ExecContext(ctx, `INSERT INTO auth_credentials (credential_id, user_id, credential_json)
		VALUES (?, ?, ?)`, credentialID, userID, encoded)
	return err
}

func (s *SQLiteStore) PutCredential(ctx context.Context, userID string, credential webauthn.Credential, replace bool) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if replace {
		encoded, err := json.Marshal(credential)
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, `UPDATE auth_credentials SET credential_json = ?
			WHERE credential_id = ? AND user_id = ?`, encoded, base64.RawURLEncoding.EncodeToString(credential.ID), userID)
		if err != nil {
			return err
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if changed != 1 {
			return errors.New("authkit: passkey not found for user")
		}
		return tx.Commit()
	}
	if err := insertCredential(ctx, tx, userID, credential); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) InvitationByHash(ctx context.Context, hash string) (*Invitation, error) {
	invite := &Invitation{Hash: hash}
	var expires int64
	err := s.db.QueryRowContext(ctx, `SELECT name, created_by, expires_at FROM auth_invitations WHERE hash = ?`, hash).
		Scan(&invite.Name, &invite.CreatedBy, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	invite.ExpiresAt = time.Unix(expires, 0).UTC()
	return invite, nil
}

func (s *SQLiteStore) CreateInvitation(ctx context.Context, invite Invitation) error {
	if invite.Hash == "" || invite.Name == "" || invite.CreatedBy == "" || !invite.ExpiresAt.After(time.Now()) {
		return errors.New("authkit: invalid invitation")
	}
	var isAdmin bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM auth_users WHERE id = ? AND role = 'admin')`, invite.CreatedBy).Scan(&isAdmin); err != nil {
		return err
	}
	if !isAdmin {
		return errors.New("authkit: invitations require an administrator")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO auth_invitations (hash, name, created_by, expires_at)
		VALUES (?, ?, ?, ?)`, invite.Hash, invite.Name, invite.CreatedBy, invite.ExpiresAt.Unix())
	return err
}

func (s *SQLiteStore) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, role, created_at FROM auth_users ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := make([]User, 0)
	for rows.Next() {
		var user User
		var created int64
		if err := rows.Scan(&user.ID, &user.Name, &user.Role, &created); err != nil {
			return nil, err
		}
		user.CreatedAt = time.Unix(created, 0).UTC()
		users = append(users, user)
	}
	return users, rows.Err()
}

func (s *SQLiteStore) SetUserRole(ctx context.Context, userID, role string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var oldRole string
	if err := tx.QueryRowContext(ctx, "SELECT role FROM auth_users WHERE id = ?", userID).Scan(&oldRole); err != nil {
		return err
	}
	if oldRole == "admin" && role != "admin" {
		var admins int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM auth_users WHERE role = 'admin'").Scan(&admins); err != nil {
			return err
		}
		if admins <= 1 {
			return errors.New("authkit: cannot demote the last administrator")
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE auth_users SET role = ? WHERE id = ?", role, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) DeleteUser(ctx context.Context, userID string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var role string
	if err := tx.QueryRowContext(ctx, "SELECT role FROM auth_users WHERE id = ?", userID).Scan(&role); err != nil {
		return err
	}
	if role == "admin" {
		var admins int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM auth_users WHERE role = 'admin'").Scan(&admins); err != nil {
			return err
		}
		if admins <= 1 {
			return errors.New("authkit: cannot delete the last administrator")
		}
	}
	for _, table := range []string{"auth_credentials", "auth_identities", "auth_sessions", "auth_invitations"} {
		column := "user_id"
		if table == "auth_invitations" {
			column = "created_by"
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE "+column+" = ?", userID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM auth_users WHERE id = ?", userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLiteStore) CreateSession(ctx context.Context, hash, userID string, expires time.Time) error {
	if hash == "" || userID == "" || !expires.After(time.Now()) {
		return errors.New("authkit: invalid session")
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO auth_sessions (hash, user_id, expires_at) VALUES (?, ?, ?)`, hash, userID, expires.Unix())
	return err
}

func (s *SQLiteStore) UserForSession(ctx context.Context, hash string) (*User, error) {
	var userID string
	var expires int64
	err := s.db.QueryRowContext(ctx, `SELECT user_id, expires_at FROM auth_sessions WHERE hash = ?`, hash).Scan(&userID, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if time.Unix(expires, 0).Before(time.Now()) {
		_, _ = s.db.ExecContext(ctx, "DELETE FROM auth_sessions WHERE hash = ?", hash)
		return nil, nil
	}
	return s.UserByID(ctx, userID)
}

func (s *SQLiteStore) DeleteSession(ctx context.Context, hash string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM auth_sessions WHERE hash = ?", hash)
	return err
}
