package config

import (
	"os"
	"strconv"
	"time"
)

// Config holds application configuration loaded from environment variables.
type Config struct {
	DatabaseURL      string
	SessionTimeout   time.Duration
	MaxFailedAttempts int
	LockoutDuration  time.Duration
	BcryptCost       int
}

// Load reads configuration from environment variables with sensible defaults.
func Load() Config {
	return Config{
		DatabaseURL:       envOr("DATABASE_URL", "postgres://authuser:authpass@db:5432/authdb?sslmode=disable"),
		SessionTimeout:    envDuration("SESSION_TIMEOUT", 30*time.Minute),
		MaxFailedAttempts: envInt("MAX_FAILED_ATTEMPTS", 5),
		LockoutDuration:   envDuration("LOCKOUT_DURATION", 15*time.Minute),
		BcryptCost:        envInt("BCRYPT_COST", 12),
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func envDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}
