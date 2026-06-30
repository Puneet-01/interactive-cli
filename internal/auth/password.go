package auth

import (
	"errors"
	"fmt"
	"time"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrPasswordTooShort = errors.New("password must be at least 8 characters")
	ErrPasswordTooLong  = errors.New("password must be at most 72 characters")
)

// HashPassword hashes a plaintext password using bcrypt.
func HashPassword(password string, cost int) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), cost)
	if err != nil {
		return "", fmt.Errorf("hash password: %w", err)
	}
	return string(hash), nil
}

// CheckPassword compares a plaintext password against a bcrypt hash.
func CheckPassword(password, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// ValidatePassword enforces minimum password requirements.
func ValidatePassword(password string) error {
	if len(password) < 8 {
		return ErrPasswordTooShort
	}
	if len(password) > 72 {
		return ErrPasswordTooLong
	}
	return nil
}

// ValidateUsername enforces username constraints.
func ValidateUsername(username string) error {
	if len(username) < 3 {
		return errors.New("username must be at least 3 characters")
	}
	if len(username) > 64 {
		return errors.New("username must be at most 64 characters")
	}
	for _, c := range username {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return errors.New("username may only contain letters, numbers, underscores, and hyphens")
		}
	}
	return nil
}

// IsAccountLocked returns true if the account is currently locked.
func IsAccountLocked(lockedUntil *time.Time) bool {
	if lockedUntil == nil {
		return false
	}
	return time.Now().Before(*lockedUntil)
}

// LockoutRemaining returns how long until the lockout expires.
func LockoutRemaining(lockedUntil *time.Time) time.Duration {
	if lockedUntil == nil {
		return 0
	}
	remaining := time.Until(*lockedUntil)
	if remaining < 0 {
		return 0
	}
	return remaining
}
