package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/puneet/cli-auth/internal/config"
	"github.com/puneet/cli-auth/internal/db"
	"github.com/puneet/cli-auth/internal/models"
)

var (
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrAccountLocked      = errors.New("account is locked due to too many failed login attempts")
	ErrInvalidTOTP        = errors.New("invalid TOTP code")
	ErrSessionExpired     = errors.New("session has expired")
	ErrUserExists         = errors.New("username already exists")
	ErrNotAuthenticated   = errors.New("not authenticated")
	ErrTOTPAlreadyEnabled = errors.New("TOTP is already enabled")
	ErrTOTPNotEnabled     = errors.New("TOTP is not enabled")
)

// Service provides authentication operations.
type Service struct {
	db     *db.DB
	config config.Config
}

// NewService creates an authentication service.
func NewService(database *db.DB, cfg config.Config) *Service {
	return &Service{db: database, config: cfg}
}

// Register creates a new user account.
func (s *Service) Register(ctx context.Context, username, password string) (*models.User, error) {
	if err := ValidateUsername(username); err != nil {
		return nil, err
	}

	hash, err := HashPassword(password, s.config.BcryptCost)
	if err != nil {
		return nil, err
	}

	user, err := s.db.CreateUser(ctx, username, hash)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, ErrUserExists
		}
		return nil, fmt.Errorf("register user: %w", err)
	}
	return user, nil
}

// LoginResult holds the outcome of a login attempt.
type LoginResult struct {
	Session           *models.Session
	User              *models.User
	NeedsTOTP         bool
	RemainingAttempts int // only set on ErrInvalidCredentials
}

// Login authenticates a user with username and password.
// If TOTP is enabled, NeedsTOTP is true and no session is created until VerifyTOTP is called.
func (s *Service) Login(ctx context.Context, username, password string) (*LoginResult, error) {
	user, err := s.db.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("lookup user: %w", err)
	}

	if IsAccountLocked(user.LockedUntil) {
		remaining := LockoutRemaining(user.LockedUntil)
		return nil, fmt.Errorf("%w (try again in %s)", ErrAccountLocked, remaining.Round(time.Second))
	}

	if !CheckPassword(password, user.PasswordHash) {
		if err := s.db.IncrementFailedAttempts(ctx, user.ID, s.config.MaxFailedAttempts, s.config.LockoutDuration); err != nil {
			return nil, fmt.Errorf("record failed attempt: %w", err)
		}
		remaining := s.config.MaxFailedAttempts - (user.FailedAttempts + 1)
		if remaining < 0 {
			remaining = 0
		}
		return &LoginResult{RemainingAttempts: remaining}, ErrInvalidCredentials
	}

	if user.TOTPEnabled {
		return &LoginResult{User: user, NeedsTOTP: true}, nil
	}

	session, err := s.createSession(ctx, user)
	if err != nil {
		return nil, err
	}

	return &LoginResult{Session: session, User: user, NeedsTOTP: false}, nil
}

// VerifyTOTP completes login for users with MFA enabled.
func (s *Service) VerifyTOTP(ctx context.Context, user *models.User, code string) (*models.Session, error) {
	if !user.TOTPEnabled || user.TOTPSecret == nil {
		return nil, ErrTOTPNotEnabled
	}

	if !ValidateTOTP(*user.TOTPSecret, code) {
		if err := s.db.IncrementFailedAttempts(ctx, user.ID, s.config.MaxFailedAttempts, s.config.LockoutDuration); err != nil {
			return nil, fmt.Errorf("record failed attempt: %w", err)
		}
		return nil, ErrInvalidTOTP
	}

	return s.createSession(ctx, user)
}

func (s *Service) createSession(ctx context.Context, user *models.User) (*models.Session, error) {
	if err := s.db.ResetFailedAttempts(ctx, user.ID); err != nil {
		return nil, fmt.Errorf("reset failed attempts: %w", err)
	}

	session := &models.Session{
		ID:        uuid.New().String(),
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(s.config.SessionTimeout),
		CreatedAt: time.Now(),
	}

	if err := s.db.CreateSession(ctx, session); err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	return session, nil
}

// ValidateSession checks that a session is still valid and returns the associated user.
func (s *Service) ValidateSession(ctx context.Context, sessionID string) (*models.User, *models.Session, error) {
	session, err := s.db.GetSession(ctx, sessionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, ErrSessionExpired
		}
		return nil, nil, fmt.Errorf("get session: %w", err)
	}

	user, err := s.db.GetUserByID(ctx, session.UserID)
	if err != nil {
		return nil, nil, fmt.Errorf("get user: %w", err)
	}

	return user, session, nil
}

// Logout ends a session.
func (s *Service) Logout(ctx context.Context, sessionID string) error {
	return s.db.DeleteSession(ctx, sessionID)
}

// EnableTOTP generates a TOTP secret for the user (not yet enabled until confirmed).
type TOTPSetup struct {
	Secret string
	URI    string
}

// PrepareEnableTOTP generates a new secret without enabling MFA yet.
func (s *Service) PrepareEnableTOTP(username string) (*TOTPSetup, error) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		return nil, err
	}
	return &TOTPSetup{
		Secret: secret,
		URI:    TOTPProvisioningURI(username, secret, "CLI-Auth"),
	}, nil
}

// ConfirmEnableTOTP verifies a TOTP code and enables MFA.
func (s *Service) ConfirmEnableTOTP(ctx context.Context, userID int64, secret, code string) error {
	user, err := s.db.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if user.TOTPEnabled {
		return ErrTOTPAlreadyEnabled
	}

	if !ValidateTOTP(secret, code) {
		return ErrInvalidTOTP
	}

	return s.db.EnableTOTP(ctx, userID, secret)
}

// DisableTOTP turns off MFA for a user after password verification.
func (s *Service) DisableTOTP(ctx context.Context, userID int64, password string) error {
	user, err := s.db.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if !user.TOTPEnabled {
		return ErrTOTPNotEnabled
	}
	if !CheckPassword(password, user.PasswordHash) {
		return ErrInvalidCredentials
	}
	return s.db.DisableTOTP(ctx, userID)
}

func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "duplicate key") || strings.Contains(msg, "unique constraint")
}
