package auth_test

import (
	"testing"

	"github.com/puneet/cli-auth/internal/auth"
)

func TestValidatePassword(t *testing.T) {
	tests := []struct {
		name    string
		pass    string
		wantErr bool
	}{
		{"valid password", "securepass123", false},
		{"too short", "short", true},
		{"empty", "", true},
		{"exactly 8 chars", "12345678", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := auth.ValidatePassword(tt.pass)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidatePassword(%q) error = %v, wantErr %v", tt.pass, err, tt.wantErr)
			}
		})
	}
}

func TestValidateUsername(t *testing.T) {
	tests := []struct {
		name     string
		username string
		wantErr  bool
	}{
		{"valid", "alice", false},
		{"with underscore", "alice_smith", false},
		{"too short", "ab", true},
		{"invalid chars", "alice@smith", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := auth.ValidateUsername(tt.username)
			if (err != nil) != tt.wantErr {
				t.Errorf("ValidateUsername(%q) error = %v, wantErr %v", tt.username, err, tt.wantErr)
			}
		})
	}
}

func TestHashAndCheckPassword(t *testing.T) {
	password := "mysecurepassword"
	hash, err := auth.HashPassword(password, 4) // low cost for tests
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}

	if !auth.CheckPassword(password, hash) {
		t.Error("CheckPassword should return true for correct password")
	}

	if auth.CheckPassword("wrongpassword", hash) {
		t.Error("CheckPassword should return false for wrong password")
	}
}

func TestGenerateTOTPSecret(t *testing.T) {
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		t.Fatalf("GenerateTOTPSecret failed: %v", err)
	}
	if len(secret) == 0 {
		t.Error("secret should not be empty")
	}

	uri := auth.TOTPProvisioningURI("testuser", secret, "CLI-Auth")
	if uri == "" {
		t.Error("URI should not be empty")
	}
}

func TestIsAccountLocked(t *testing.T) {
	if auth.IsAccountLocked(nil) {
		t.Error("nil lockedUntil should not be locked")
	}
}
