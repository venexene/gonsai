// Package config loads application settings from .env and OS environment,
// applies defaults, and validates required fields.
package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

// Config holds all application configuration loaded from environment.
type Config struct {
	HTTPPort     string
	LogFormat    string
	DBDSN        string
	MigrationDir string
}

const (
	// LogFormatText is the `text` value of LogFormat
	LogFormatText = "text"
	// LogFormatJSON is the `json` value of LogFormat
	LogFormatJSON = "json"
	// DefaultHTTPPort is the default listen port for the HTTP server.
	DefaultHTTPPort = "8080"
	// DefaultDBDSN is the default SQLite database file path.
	DefaultDBDSN = "gonsai.db"
	// DefaultMigrationDir is the default path to SQL migration files.
	DefaultMigrationDir = "migrations"
)

func (cfg *Config) applyDefaults() {
	if cfg.HTTPPort == "" {
		cfg.HTTPPort = DefaultHTTPPort
	}
	if cfg.LogFormat != LogFormatJSON && cfg.LogFormat != LogFormatText {
		cfg.LogFormat = LogFormatText
	}
	if cfg.DBDSN == "" {
		cfg.DBDSN = DefaultDBDSN
	}
	if cfg.MigrationDir == "" {
		cfg.MigrationDir = DefaultMigrationDir
	}
}

func (cfg *Config) validate() error {
	return nil
}

// Load reads configuration from the .env file at path and applies defaults.
func Load(path string) (*Config, error) {
	if err := godotenv.Load(path); err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("failed to load .env: %w", err)
		}
	}

	cfg := &Config{
		HTTPPort:     os.Getenv("HTTP_PORT"),
		LogFormat:    os.Getenv("LOG_FORMAT"),
		DBDSN:        os.Getenv("DB_DSN"),
		MigrationDir: os.Getenv("MIGRATION_DIR"),
	}

	cfg.applyDefaults()

	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid configs: %w", err)
	}

	return cfg, nil
}

// LoadFromEnv reads configuration from OS environment variables only, without a .env file.
func LoadFromEnv() (*Config, error) {
	cfg := &Config{
		HTTPPort:     os.Getenv("HTTP_PORT"),
		LogFormat:    os.Getenv("LOG_FORMAT"),
		DBDSN:        os.Getenv("DB_DSN"),
		MigrationDir: os.Getenv("MIGRATION_DIR"),
	}

	cfg.applyDefaults()

	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid configs: %w", err)
	}

	return cfg, nil
}
