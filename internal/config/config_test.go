package config

import (
	"os"
	"testing"
)

func TestLoad_Defaults(t *testing.T) {
	tests := []struct {
		name        string
		env         map[string]string
		want        Config
		wantErr     bool
		errContains string
	}{
		{
			name: "all defaults",
			env: map[string]string{
				"DB_DSN": "test.db",
			},
			want: Config{
				HTTPPort:     DefaultHTTPPort,
				LogFormat:    LogFormatText,
				DBDSN:        "test.db",
				MigrationDir: DefaultMigrationDir,
			},
		},
		{
			name: "all custom values",
			env: map[string]string{
				"HTTP_PORT":     "9090",
				"LOG_FORMAT":    "json",
				"DB_DSN":        "prod.db",
				"MIGRATION_DIR": "db/migrations",
			},
			want: Config{
				HTTPPort:     "9090",
				LogFormat:    LogFormatJSON,
				DBDSN:        "prod.db",
				MigrationDir: "db/migrations",
			},
		},
		{
			name: "invalid log format falls back to text",
			env: map[string]string{
				"DB_DSN":     "test.db",
				"LOG_FORMAT": "yaml",
			},
			want: Config{
				HTTPPort:     DefaultHTTPPort,
				LogFormat:    LogFormatText,
				DBDSN:        "test.db",
				MigrationDir: DefaultMigrationDir,
			},
		},
		{
			name:        "missing DB_DSN returns error",
			env:         map[string]string{},
			wantErr:     true,
			errContains: "DB_DSN is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range []string{"HTTP_PORT", "LOG_FORMAT", "DB_DSN", "MIGRATION_DIR"} {
				_ = os.Unsetenv(k)
			}
			for k, v := range tt.env {
				_ = os.Setenv(k, v)
			}

			cfg, err := LoadFromEnv()

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				if tt.errContains != "" {
					errStr := err.Error()
					if !contains(errStr, tt.errContains) {
						t.Errorf("error %q should contain %q", errStr, tt.errContains)
					}
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if cfg.HTTPPort != tt.want.HTTPPort {
				t.Errorf("HTTPPort: got %q, want %q", cfg.HTTPPort, tt.want.HTTPPort)
			}
			if cfg.LogFormat != tt.want.LogFormat {
				t.Errorf("LogFormat: got %q, want %q", cfg.LogFormat, tt.want.LogFormat)
			}
			if cfg.DBDSN != tt.want.DBDSN {
				t.Errorf("DBDSN: got %q, want %q", cfg.DBDSN, tt.want.DBDSN)
			}
			if cfg.MigrationDir != tt.want.MigrationDir {
				t.Errorf("MigrationDir: got %q, want %q", cfg.MigrationDir, tt.want.MigrationDir)
			}
		})
	}
}

func TestLoadFromEnv_NoEnvFile(t *testing.T) {
	_ = os.Unsetenv("DB_DSN")
	_ = os.Setenv("DB_DSN", "from_os.db")
	_ = os.Setenv("HTTP_PORT", "3000")

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DBDSN != "from_os.db" {
		t.Errorf("DBDSN: got %q, want %q", cfg.DBDSN, "from_os.db")
	}
	if cfg.HTTPPort != "3000" {
		t.Errorf("HTTPPort: got %q, want %q", cfg.HTTPPort, "3000")
	}
}

func TestConfig_ApplyDefaults(t *testing.T) {
	tests := []struct {
		name string
		cfg  Config
		want Config
	}{
		{
			name: "empty fields get defaults",
			cfg:  Config{DBDSN: "x.db"},
			want: Config{
				HTTPPort:     DefaultHTTPPort,
				LogFormat:    LogFormatText,
				DBDSN:        "x.db",
				MigrationDir: DefaultMigrationDir,
			},
		},
		{
			name: "filled fields stay",
			cfg: Config{
				HTTPPort:     "9999",
				LogFormat:    LogFormatJSON,
				DBDSN:        "x.db",
				MigrationDir: "some/dir",
			},
			want: Config{
				HTTPPort:     "9999",
				LogFormat:    LogFormatJSON,
				DBDSN:        "x.db",
				MigrationDir: "some/dir",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := tt.cfg
			cfg.applyDefaults()
			if cfg != tt.want {
				t.Errorf("got %+v, want %+v", cfg, tt.want)
			}
		})
	}
}

func contains(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
