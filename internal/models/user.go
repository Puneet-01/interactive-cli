package models

import "time"

// User represents a registered account.
type User struct {
	ID             int64
	Username       string
	PasswordHash   string
	TOTPSecret     *string
	TOTPEnabled    bool
	FailedAttempts int
	LockedUntil    *time.Time
	CreatedAt      time.Time
	LastLoginAt    *time.Time
}

// Session represents an authenticated user session.
type Session struct {
	ID        string
	UserID    int64
	ExpiresAt time.Time
	CreatedAt time.Time
}
