package db

import (
	"context"
	"embed"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/puneet/cli-auth/internal/models"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// DB wraps a PostgreSQL connection pool and user/session operations.
type DB struct {
	pool *pgxpool.Pool
}

// Connect establishes a database connection and runs migrations.
func Connect(ctx context.Context, databaseURL string) (*DB, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	d := &DB{pool: pool}
	if err := d.migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	return d, nil
}

func (d *DB) migrate(ctx context.Context) error {
	sql, err := migrationsFS.ReadFile("migrations/001_init.sql")
	if err != nil {
		return fmt.Errorf("read migration: %w", err)
	}

	if _, err := d.pool.Exec(ctx, string(sql)); err != nil {
		return fmt.Errorf("run migration: %w", err)
	}
	return nil
}

// Close closes the connection pool.
func (d *DB) Close() {
	d.pool.Close()
}

// CreateUser inserts a new user with the given username and password hash.
func (d *DB) CreateUser(ctx context.Context, username, passwordHash string) (*models.User, error) {
	var u models.User
	err := d.pool.QueryRow(ctx, `
		INSERT INTO users (username, password_hash)
		VALUES ($1, $2)
		RETURNING id, username, password_hash, totp_secret, totp_enabled,
		          failed_attempts, locked_until, created_at, last_login_at
	`, username, passwordHash).Scan(
		&u.ID, &u.Username, &u.PasswordHash, &u.TOTPSecret, &u.TOTPEnabled,
		&u.FailedAttempts, &u.LockedUntil, &u.CreatedAt, &u.LastLoginAt,
	)
	if err != nil {
		return nil, fmt.Errorf("create user: %w", err)
	}
	return &u, nil
}

// GetUserByUsername returns a user by username.
func (d *DB) GetUserByUsername(ctx context.Context, username string) (*models.User, error) {
	var u models.User
	err := d.pool.QueryRow(ctx, `
		SELECT id, username, password_hash, totp_secret, totp_enabled,
		       failed_attempts, locked_until, created_at, last_login_at
		FROM users WHERE username = $1
	`, username).Scan(
		&u.ID, &u.Username, &u.PasswordHash, &u.TOTPSecret, &u.TOTPEnabled,
		&u.FailedAttempts, &u.LockedUntil, &u.CreatedAt, &u.LastLoginAt,
	)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// GetUserByID returns a user by ID.
func (d *DB) GetUserByID(ctx context.Context, id int64) (*models.User, error) {
	var u models.User
	err := d.pool.QueryRow(ctx, `
		SELECT id, username, password_hash, totp_secret, totp_enabled,
		       failed_attempts, locked_until, created_at, last_login_at
		FROM users WHERE id = $1
	`, id).Scan(
		&u.ID, &u.Username, &u.PasswordHash, &u.TOTPSecret, &u.TOTPEnabled,
		&u.FailedAttempts, &u.LockedUntil, &u.CreatedAt, &u.LastLoginAt,
	)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// IncrementFailedAttempts increments failed login attempts and locks the account if threshold reached.
func (d *DB) IncrementFailedAttempts(ctx context.Context, userID int64, maxAttempts int, lockout time.Duration) error {
	_, err := d.pool.Exec(ctx, `
		UPDATE users SET
			failed_attempts = failed_attempts + 1,
			locked_until = CASE
				WHEN failed_attempts + 1 >= $2 THEN NOW() + $3::interval
				ELSE locked_until
			END
		WHERE id = $1
	`, userID, maxAttempts, fmt.Sprintf("%d seconds", int(lockout.Seconds())))
	return err
}

// ResetFailedAttempts clears failed attempts and lockout after successful login.
func (d *DB) ResetFailedAttempts(ctx context.Context, userID int64) error {
	_, err := d.pool.Exec(ctx, `
		UPDATE users SET failed_attempts = 0, locked_until = NULL, last_login_at = NOW()
		WHERE id = $1
	`, userID)
	return err
}

// EnableTOTP stores the TOTP secret and enables MFA for a user.
func (d *DB) EnableTOTP(ctx context.Context, userID int64, secret string) error {
	_, err := d.pool.Exec(ctx, `
		UPDATE users SET totp_secret = $2, totp_enabled = TRUE WHERE id = $1
	`, userID, secret)
	return err
}

// DisableTOTP removes TOTP configuration for a user.
func (d *DB) DisableTOTP(ctx context.Context, userID int64) error {
	_, err := d.pool.Exec(ctx, `
		UPDATE users SET totp_secret = NULL, totp_enabled = FALSE WHERE id = $1
	`, userID)
	return err
}

// CreateSession stores a new session.
func (d *DB) CreateSession(ctx context.Context, session *models.Session) error {
	_, err := d.pool.Exec(ctx, `
		INSERT INTO sessions (id, user_id, expires_at) VALUES ($1, $2, $3)
	`, session.ID, session.UserID, session.ExpiresAt)
	return err
}

// GetSession returns a session by ID if it has not expired.
func (d *DB) GetSession(ctx context.Context, sessionID string) (*models.Session, error) {
	var s models.Session
	err := d.pool.QueryRow(ctx, `
		SELECT id, user_id, expires_at, created_at
		FROM sessions
		WHERE id = $1 AND expires_at > NOW()
	`, sessionID).Scan(&s.ID, &s.UserID, &s.ExpiresAt, &s.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// DeleteSession removes a session (logout).
func (d *DB) DeleteSession(ctx context.Context, sessionID string) error {
	_, err := d.pool.Exec(ctx, `DELETE FROM sessions WHERE id = $1`, sessionID)
	return err
}

// DeleteExpiredSessions removes all expired sessions.
func (d *DB) DeleteExpiredSessions(ctx context.Context) error {
	_, err := d.pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at <= NOW()`)
	return err
}
