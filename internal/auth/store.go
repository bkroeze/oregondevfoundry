package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const (
	RoleUser   Role = "user"
	RoleClient Role = "client"
	RoleAdmin  Role = "admin"

	StatusVisitor     Status = "Visitor"
	StatusNewCustomer Status = "New Customer"
	StatusCustomer    Status = "Customer"
	StatusClient      Status = "Client"
	StatusAdmin       Status = "Admin"

	PasswordProvider = "password"

	minimumPasswordLength = 12
	passwordCost          = 12
	dummyPasswordHash     = "$2a$12$3V5Y7fMrWZ9rrJzY.5HfSe6Wf6x0PptuYLM2lGXB7k4f7w2bxAxeW"
	sessionLifetime       = 24 * time.Hour
	databaseBusyTimeout   = 5 * time.Second
)

var (
	ErrNotFound            = errors.New("user not found")
	ErrInvalidCredential   = errors.New("invalid username or password")
	ErrUsernameExists      = errors.New("username already exists")
	ErrEmailExists         = errors.New("email already exists")
	ErrConcurrentUpdate    = errors.New("user was updated by another process")
	ErrAdminPasswordChange = errors.New("admin passwords may only be changed by the users CLI")
	ErrInvitationNotFound  = errors.New("invitation not found")
	ErrInvitationUsed      = errors.New("invitation has already been used")
	usernamePattern        = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{2,63}$`)
)

type Role string

type Status string

type User struct {
	ID           int64
	Username     string
	Email        string
	DisplayName  string
	Role         Role
	HasPurchases bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
	Version      int64
}

type Invitation struct {
	ID        int64
	UserID    int64
	Email     string
	SentAt    *time.Time
	UsedAt    *time.Time
	CreatedAt time.Time
}

func (u User) CustomerStatus() Status {
	switch u.Role {
	case RoleAdmin:
		return StatusAdmin
	case RoleClient:
		return StatusClient
	case RoleUser:
		if u.HasPurchases {
			return StatusCustomer
		}
		return StatusNewCustomer
	default:
		return StatusVisitor
	}
}

func ValidRole(role Role) bool {
	return role == RoleUser || role == RoleClient || role == RoleAdmin
}

type CreateUserParams struct {
	Username     string
	Email        string
	DisplayName  string
	Role         Role
	HasPurchases bool
	Password     []byte
}

type UpdateUserParams struct {
	Username             string
	Email                string
	DisplayName          string
	Role                 Role
	HasPurchases         bool
	Password             []byte
	ProtectAdminPassword bool
	ExpectedVersion      int64
}

type Store struct {
	db  *sql.DB
	now func() time.Time
}

func Open(path string) (*Store, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, errors.New("database path is required")
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite", connectionDSN(path))
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	db.SetMaxOpenConns(1)
	store := &Store{db: db, now: time.Now}
	if err := store.migrate(context.Background()); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error { return s.db.Close() }

// DB exposes the shared database connection for packages that need to
// participate in the same SQLite database and transaction domain.
func (s *Store) DB() *sql.DB { return s.db }

func (s *Store) migrate(ctx context.Context) error {
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("connect for auth migration: %w", err)
	}
	defer conn.Close()

	if err := enableWAL(ctx, conn); err != nil {
		return fmt.Errorf("enable WAL for auth migration: %w", err)
	}
	// Take the write lock before reading the schema so another opener cannot
	// add a column between our inspection and ALTER TABLE.
	if _, err := conn.ExecContext(ctx, `BEGIN IMMEDIATE`); err != nil {
		return fmt.Errorf("begin auth migration: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = conn.ExecContext(context.WithoutCancel(ctx), `ROLLBACK`)
		}
	}()
	if err := migrateAuthSchema(ctx, conn); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `COMMIT`); err != nil {
		return fmt.Errorf("commit auth migration: %w", err)
	}
	committed = true
	return nil
}

func enableWAL(ctx context.Context, conn *sql.Conn) error {
	// Switching from a rollback journal to WAL can return BUSY without running
	// SQLite's busy handler. Retry that transition outside the transaction.
	ctx, cancel := context.WithTimeout(ctx, databaseBusyTimeout)
	defer cancel()
	retry := time.NewTicker(10 * time.Millisecond)
	defer retry.Stop()
	for {
		_, err := conn.ExecContext(ctx, `PRAGMA journal_mode = WAL`)
		var sqliteErr *sqlite.Error
		if !errors.As(err, &sqliteErr) || sqliteErr.Code()&0xff != sqlite3.SQLITE_BUSY {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %w", ctx.Err(), err)
		case <-retry.C:
		}
	}
}

func migrateAuthSchema(ctx context.Context, conn *sql.Conn) error {
	const schema = `
CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY,
    username TEXT NOT NULL COLLATE NOCASE UNIQUE,
    email TEXT NOT NULL DEFAULT '',
    display_name TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('user', 'client', 'admin')),
    has_purchases INTEGER NOT NULL DEFAULT 0 CHECK (has_purchases IN (0, 1)),
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    version INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS auth_identities (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    subject TEXT NOT NULL,
    credential_hash TEXT,
    UNIQUE(provider, subject)
);
CREATE INDEX IF NOT EXISTS auth_identities_user_id ON auth_identities(user_id);
CREATE TABLE IF NOT EXISTS sessions (
    token_hash BLOB PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_user_id ON sessions(user_id);
CREATE INDEX IF NOT EXISTS sessions_expires_at ON sessions(expires_at);
`
	if _, err := conn.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}
	if err := ensureUserColumn(ctx, conn, "version", "INTEGER NOT NULL DEFAULT 1"); err != nil {
		return err
	}
	if err := ensureUserColumn(ctx, conn, "email", "TEXT NOT NULL DEFAULT ''"); err != nil {
		return err
	}
	if err := backfillUserEmails(ctx, conn); err != nil {
		return err
	}
	if _, err := conn.ExecContext(ctx, `CREATE UNIQUE INDEX IF NOT EXISTS users_email_unique ON users(email COLLATE NOCASE) WHERE email <> ''`); err != nil {
		return fmt.Errorf("create users email index: %w", err)
	}
	return nil
}

func connectionDSN(path string) string {
	separator := "?"
	if strings.Contains(path, "?") {
		separator = "&"
	}
	return fmt.Sprintf("%s%s_pragma=busy_timeout(%d)&_pragma=foreign_keys(1)", path, separator, databaseBusyTimeout.Milliseconds())
}

func ensureUserColumn(ctx context.Context, conn *sql.Conn, name, definition string) error {
	found, err := userColumnExists(ctx, conn, name)
	if err != nil || found {
		return err
	}
	if _, err := conn.ExecContext(ctx, `ALTER TABLE users ADD COLUMN `+name+` `+definition); err != nil {
		return fmt.Errorf("add users %s: %w", name, err)
	}
	return nil
}

func userColumnExists(ctx context.Context, conn *sql.Conn, target string) (bool, error) {
	rows, err := conn.QueryContext(ctx, `PRAGMA table_info(users)`)
	if err != nil {
		return false, fmt.Errorf("inspect users schema: %w", err)
	}
	found := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			_ = rows.Close()
			return false, fmt.Errorf("inspect users column: %w", err)
		}
		if name == target {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return false, fmt.Errorf("inspect users schema rows: %w", err)
	}
	if err := rows.Close(); err != nil {
		return false, fmt.Errorf("close users schema rows: %w", err)
	}
	return found, nil
}

func backfillUserEmails(ctx context.Context, conn *sql.Conn) error {
	rows, err := conn.QueryContext(ctx, `SELECT id, username FROM users WHERE email = ''`)
	if err != nil {
		return fmt.Errorf("load users for email backfill: %w", err)
	}
	type candidate struct {
		id    int64
		email string
	}
	var candidates []candidate
	for rows.Next() {
		var id int64
		var username string
		if err := rows.Scan(&id, &username); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan user email backfill: %w", err)
		}
		email, err := normalizeEmail(username)
		if err == nil && email != "" {
			candidates = append(candidates, candidate{id: id, email: email})
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("load users for email backfill: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close user email backfill rows: %w", err)
	}
	for _, candidate := range candidates {
		if _, err := conn.ExecContext(ctx, `UPDATE users SET email = ? WHERE id = ? AND email = ''`, candidate.email, candidate.id); err != nil {
			return fmt.Errorf("backfill user email: %w", err)
		}
	}
	return nil
}

func (s *Store) CreateUser(ctx context.Context, params CreateUserParams) (User, error) {
	params.Username = normalizeUsername(params.Username)
	var err error
	params.Email, err = normalizeEmail(params.Email)
	if err != nil {
		return User{}, err
	}
	params.DisplayName = strings.TrimSpace(params.DisplayName)
	if err := validateUser(params.Username, params.DisplayName, params.Role); err != nil {
		return User{}, err
	}
	hash, err := hashPassword(params.Password)
	if err != nil {
		return User{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, fmt.Errorf("begin create user: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	now := s.now().UTC().Truncate(time.Second)
	result, err := tx.ExecContext(ctx, `INSERT INTO users (username, email, display_name, role, has_purchases, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`, params.Username, params.Email, params.DisplayName, params.Role, params.HasPurchases, now.Unix(), now.Unix())
	if isEmailUniqueConstraint(err) {
		return User{}, ErrEmailExists
	}
	if isUniqueConstraint(err) {
		return User{}, ErrUsernameExists
	}
	if err != nil {
		return User{}, fmt.Errorf("insert user: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return User{}, fmt.Errorf("read user id: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO auth_identities (user_id, provider, subject, credential_hash) VALUES (?, ?, ?, ?)`, id, PasswordProvider, params.Username, string(hash)); err != nil {
		return User{}, fmt.Errorf("insert password identity: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return User{}, fmt.Errorf("commit create user: %w", err)
	}
	return User{ID: id, Username: params.Username, Email: params.Email, DisplayName: params.DisplayName, Role: params.Role, HasPurchases: params.HasPurchases, CreatedAt: now, UpdatedAt: now, Version: 1}, nil
}

func (s *Store) Authenticate(ctx context.Context, username string, password []byte) (User, error) {
	username = normalizeUsername(username)
	var user User
	var hash string
	var createdAt, updatedAt int64
	err := s.db.QueryRowContext(ctx, `
SELECT u.id, u.username, u.email, u.display_name, u.role, u.has_purchases, u.created_at, u.updated_at, u.version, i.credential_hash
FROM auth_identities i
JOIN users u ON u.id = i.user_id
WHERE i.provider = ? AND i.subject = ?`, PasswordProvider, username).Scan(&user.ID, &user.Username, &user.Email, &user.DisplayName, &user.Role, &user.HasPurchases, &createdAt, &updatedAt, &user.Version, &hash)
	if errors.Is(err, sql.ErrNoRows) {
		// Keep the missing-user path computationally similar to a wrong password.
		_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), password)
		return User{}, ErrInvalidCredential
	}
	if err != nil {
		return User{}, fmt.Errorf("load password identity: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), password) != nil {
		return User{}, ErrInvalidCredential
	}
	user.CreatedAt = time.Unix(createdAt, 0).UTC()
	user.UpdatedAt = time.Unix(updatedAt, 0).UTC()
	return user, nil
}

func (s *Store) VerifyPassword(ctx context.Context, userID int64, password []byte) error {
	var hash string
	err := s.db.QueryRowContext(ctx, `SELECT credential_hash FROM auth_identities WHERE user_id = ? AND provider = ?`, userID, PasswordProvider).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), password)
		return ErrInvalidCredential
	}
	if err != nil {
		return fmt.Errorf("load password identity: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), password) != nil {
		return ErrInvalidCredential
	}
	return nil
}

func (s *Store) ChangePassword(ctx context.Context, userID int64, current, newPassword []byte) error {
	newHash, err := hashPassword(newPassword)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin password change: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var role Role
	var currentHash string
	err = tx.QueryRowContext(ctx, `
SELECT u.role, i.credential_hash
FROM users u
JOIN auth_identities i ON i.user_id = u.id AND i.provider = ?
WHERE u.id = ?`, PasswordProvider, userID).Scan(&role, &currentHash)
	if errors.Is(err, sql.ErrNoRows) {
		_ = bcrypt.CompareHashAndPassword([]byte(dummyPasswordHash), current)
		return ErrInvalidCredential
	}
	if err != nil {
		return fmt.Errorf("load password identity for change: %w", err)
	}
	if bcrypt.CompareHashAndPassword([]byte(currentHash), current) != nil {
		return ErrInvalidCredential
	}
	if role == RoleAdmin {
		return ErrAdminPasswordChange
	}
	if _, err := tx.ExecContext(ctx, `UPDATE auth_identities SET credential_hash = ? WHERE user_id = ? AND provider = ?`, string(newHash), userID, PasswordProvider); err != nil {
		return fmt.Errorf("update password identity: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("revoke user sessions: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit password change: %w", err)
	}
	return nil
}

func (s *Store) UserByID(ctx context.Context, id int64) (User, error) {
	return s.queryUser(ctx, `SELECT id, username, email, display_name, role, has_purchases, created_at, updated_at, version FROM users WHERE id = ?`, id)
}

func (s *Store) UserByUsername(ctx context.Context, username string) (User, error) {
	return s.queryUser(ctx, `SELECT id, username, email, display_name, role, has_purchases, created_at, updated_at, version FROM users WHERE username = ?`, normalizeUsername(username))
}

func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, username, email, display_name, role, has_purchases, created_at, updated_at, version FROM users ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()

	users := make([]User, 0)
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	return users, nil
}

func (s *Store) UpdateUser(ctx context.Context, id int64, params UpdateUserParams) (User, error) {
	params.Username = normalizeUsername(params.Username)
	var err error
	params.Email, err = normalizeEmail(params.Email)
	if err != nil {
		return User{}, err
	}
	params.DisplayName = strings.TrimSpace(params.DisplayName)
	if err := validateUser(params.Username, params.DisplayName, params.Role); err != nil {
		return User{}, err
	}
	if params.ExpectedVersion < 1 {
		return User{}, errors.New("expected user version is required")
	}
	var hash []byte
	if len(params.Password) > 0 {
		hash, err = hashPassword(params.Password)
		if err != nil {
			return User{}, err
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, fmt.Errorf("begin update user: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if len(hash) > 0 && params.ProtectAdminPassword {
		var currentRole Role
		if err := tx.QueryRowContext(ctx, `SELECT role FROM users WHERE id = ?`, id).Scan(&currentRole); errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrNotFound
		} else if err != nil {
			return User{}, fmt.Errorf("load user role for password protection: %w", err)
		}
		if currentRole == RoleAdmin || params.Role == RoleAdmin {
			return User{}, ErrAdminPasswordChange
		}
	}

	now := s.now().UTC().Truncate(time.Second)
	result, err := tx.ExecContext(ctx, `UPDATE users SET username = ?, email = ?, display_name = ?, role = ?, has_purchases = ?, updated_at = ?, version = version + 1 WHERE id = ? AND version = ?`, params.Username, params.Email, params.DisplayName, params.Role, params.HasPurchases, now.Unix(), id, params.ExpectedVersion)
	if isEmailUniqueConstraint(err) {
		return User{}, ErrEmailExists
	}
	if isUniqueConstraint(err) {
		return User{}, ErrUsernameExists
	}
	if err != nil {
		return User{}, fmt.Errorf("update user: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return User{}, fmt.Errorf("read updated rows: %w", err)
	}
	if changed == 0 {
		var exists int
		if err := tx.QueryRowContext(ctx, `SELECT 1 FROM users WHERE id = ?`, id).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
			return User{}, ErrNotFound
		} else if err != nil {
			return User{}, fmt.Errorf("check updated user: %w", err)
		}
		return User{}, ErrConcurrentUpdate
	}
	if len(hash) > 0 {
		result, err := tx.ExecContext(ctx, `UPDATE auth_identities SET subject = ?, credential_hash = ? WHERE user_id = ? AND provider = ?`, params.Username, string(hash), id, PasswordProvider)
		if err != nil {
			return User{}, fmt.Errorf("update password identity: %w", err)
		}
		changed, err := result.RowsAffected()
		if err != nil {
			return User{}, fmt.Errorf("read updated password identities: %w", err)
		}
		if changed == 0 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO auth_identities (user_id, provider, subject, credential_hash) VALUES (?, ?, ?, ?)`, id, PasswordProvider, params.Username, string(hash)); err != nil {
				return User{}, fmt.Errorf("insert password identity: %w", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, id); err != nil {
			return User{}, fmt.Errorf("revoke user sessions: %w", err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE auth_identities SET subject = ? WHERE user_id = ? AND provider = ?`, params.Username, id, PasswordProvider); err != nil {
			return User{}, fmt.Errorf("update password identity: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return User{}, fmt.Errorf("commit update user: %w", err)
	}
	return s.UserByID(ctx, id)
}

func (s *Store) DeleteUser(ctx context.Context, id int64) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete user: %w", err)
	}
	changed, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read deleted rows: %w", err)
	}
	if changed == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) CreateSession(ctx context.Context, userID int64) (string, time.Time, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", time.Time{}, fmt.Errorf("generate session token: %w", err)
	}
	token := fmt.Sprintf("%x", raw)
	hash := sha256.Sum256([]byte(token))
	now := s.now().UTC()
	expires := now.Add(sessionLifetime)
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now.Unix()); err != nil {
		return "", time.Time{}, fmt.Errorf("delete expired sessions: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO sessions (token_hash, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`, hash[:], userID, expires.Unix(), now.Unix()); err != nil {
		return "", time.Time{}, fmt.Errorf("create session: %w", err)
	}
	return token, expires, nil
}

func (s *Store) UserBySession(ctx context.Context, token string) (User, error) {
	if len(token) != 64 {
		return User{}, ErrNotFound
	}
	hash := sha256.Sum256([]byte(token))
	now := s.now().UTC().Unix()
	user, err := s.queryUser(ctx, `
SELECT u.id, u.username, u.email, u.display_name, u.role, u.has_purchases, u.created_at, u.updated_at, u.version
FROM sessions s
JOIN users u ON u.id = s.user_id
WHERE s.token_hash = ? AND s.expires_at > ?`, hash[:], now)
	if err == nil {
		return user, nil
	}
	return User{}, err
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	if token == "" {
		return nil
	}
	hash := sha256.Sum256([]byte(token))
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, hash[:]); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *Store) InvitationByToken(ctx context.Context, token string) (Invitation, User, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return Invitation{}, User{}, ErrInvitationNotFound
	}
	hash := sha256.Sum256([]byte(token))
	var invitation Invitation
	var user User
	var sentAt, usedAt sql.NullInt64
	var invitationCreated, userCreated, userUpdated int64
	err := s.db.QueryRowContext(ctx, `
SELECT i.id, i.user_id, i.email, i.sent_at, i.used_at, i.created_at,
       u.id, u.username, u.email, u.display_name, u.role, u.has_purchases, u.created_at, u.updated_at, u.version
FROM commerce_invitations i
JOIN users u ON u.id = i.user_id
WHERE i.token_hash = ?`, hash[:]).Scan(
		&invitation.ID, &invitation.UserID, &invitation.Email, &sentAt, &usedAt, &invitationCreated,
		&user.ID, &user.Username, &user.Email, &user.DisplayName, &user.Role, &user.HasPurchases, &userCreated, &userUpdated, &user.Version,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Invitation{}, User{}, ErrInvitationNotFound
	}
	if err != nil {
		return Invitation{}, User{}, fmt.Errorf("load invitation: %w", err)
	}
	invitation.CreatedAt = time.Unix(invitationCreated, 0).UTC()
	if sentAt.Valid {
		value := time.Unix(sentAt.Int64, 0).UTC()
		invitation.SentAt = &value
	}
	if usedAt.Valid {
		value := time.Unix(usedAt.Int64, 0).UTC()
		invitation.UsedAt = &value
	}
	user.CreatedAt = time.Unix(userCreated, 0).UTC()
	user.UpdatedAt = time.Unix(userUpdated, 0).UTC()
	return invitation, user, nil
}

func (s *Store) CompleteInvitation(ctx context.Context, token string, password []byte) (User, error) {
	return s.CompleteInvitationProfile(ctx, token, "", "", password)
}

func (s *Store) CompleteInvitationProfile(ctx context.Context, token, username, displayName string, password []byte) (User, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return User{}, ErrInvitationNotFound
	}
	credentialHash, err := hashPassword(password)
	if err != nil {
		return User{}, err
	}
	tokenDigest := sha256.Sum256([]byte(token))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return User{}, fmt.Errorf("begin invitation activation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var user User
	var usedAt sql.NullInt64
	var createdAt, updatedAt int64
	err = tx.QueryRowContext(ctx, `
SELECT u.id, u.username, u.email, u.display_name, u.role, u.has_purchases, u.created_at, u.updated_at, u.version, i.used_at
FROM commerce_invitations i
JOIN users u ON u.id = i.user_id
WHERE i.token_hash = ?`, tokenDigest[:]).Scan(&user.ID, &user.Username, &user.Email, &user.DisplayName, &user.Role, &user.HasPurchases, &createdAt, &updatedAt, &user.Version, &usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrInvitationNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("load invitation activation: %w", err)
	}
	if usedAt.Valid {
		return User{}, ErrInvitationUsed
	}
	customProfile := strings.TrimSpace(username) != "" || strings.TrimSpace(displayName) != ""
	if strings.TrimSpace(username) != "" {
		user.Username = normalizeUsername(username)
	}
	if strings.TrimSpace(displayName) != "" {
		user.DisplayName = strings.TrimSpace(displayName)
	}
	if customProfile {
		if err := validateUser(user.Username, user.DisplayName, user.Role); err != nil {
			return User{}, err
		}
	}
	now := s.now().UTC().Truncate(time.Second)
	result, err := tx.ExecContext(ctx, `UPDATE commerce_invitations SET used_at = ? WHERE token_hash = ? AND used_at IS NULL`, now.Unix(), tokenDigest[:])
	if err != nil {
		return User{}, fmt.Errorf("consume invitation: %w", err)
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return User{}, ErrInvitationUsed
	}
	result, err = tx.ExecContext(ctx, `UPDATE users SET username = ?, display_name = ?, updated_at = ?, version = version + 1 WHERE id = ? AND version = ?`, user.Username, user.DisplayName, now.Unix(), user.ID, user.Version)
	if isUniqueConstraint(err) {
		return User{}, ErrUsernameExists
	}
	if err != nil {
		return User{}, fmt.Errorf("update invited user profile: %w", err)
	}
	if changed, _ := result.RowsAffected(); changed != 1 {
		return User{}, ErrConcurrentUpdate
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO auth_identities (user_id, provider, subject, credential_hash) VALUES (?, ?, ?, ?)`, user.ID, PasswordProvider, user.Username, string(credentialHash)); err != nil {
		return User{}, fmt.Errorf("create invited password identity: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return User{}, fmt.Errorf("commit invitation activation: %w", err)
	}
	user.CreatedAt = time.Unix(createdAt, 0).UTC()
	user.UpdatedAt = now
	user.Version++
	return user, nil
}

func (s *Store) queryUser(ctx context.Context, query string, args ...any) (User, error) {
	user, err := scanUser(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return user, err
}

type scanner interface {
	Scan(...any) error
}

func scanUser(row scanner) (User, error) {
	var user User
	var createdAt, updatedAt int64
	if err := row.Scan(&user.ID, &user.Username, &user.Email, &user.DisplayName, &user.Role, &user.HasPurchases, &createdAt, &updatedAt, &user.Version); err != nil {
		return User{}, err
	}
	user.CreatedAt = time.Unix(createdAt, 0).UTC()
	user.UpdatedAt = time.Unix(updatedAt, 0).UTC()
	return user, nil
}

func validateUser(username, displayName string, role Role) error {
	if !usernamePattern.MatchString(username) {
		return errors.New("username must be 3-64 characters using letters, numbers, dots, underscores, or hyphens")
	}
	if displayName == "" || len(displayName) > 120 {
		return errors.New("display name must be 1-120 characters")
	}
	if !ValidRole(role) {
		return errors.New("role must be user, client, or admin")
	}
	return nil
}

func hashPassword(password []byte) ([]byte, error) {
	if len(password) < minimumPasswordLength {
		return nil, fmt.Errorf("password must be at least %d characters", minimumPasswordLength)
	}
	if len(password) > 72 {
		return nil, errors.New("password must be at most 72 bytes")
	}
	hash, err := bcrypt.GenerateFromPassword(password, passwordCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}
	return hash, nil
}

func normalizeUsername(username string) string {
	return strings.ToLower(strings.TrimSpace(username))
}

func normalizeEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return "", nil
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return "", errors.New("email must be a valid address")
	}
	return strings.ToLower(email), nil
}

func isEmailUniqueConstraint(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed: users.email")
}

func isUniqueConstraint(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed")
}
