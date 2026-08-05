package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/venexene/gonsai/internal/config"
	_ "modernc.org/sqlite"
)

type Interface interface {
	runMigrations(ctx context.Context, dir string) error
}

type Repository struct {
	db *sql.DB
}

func New(ctx context.Context, cfg *config.Config) (*Repository, error) {
	db, err := sql.Open("sqlite", cfg.DBDSN)
	if err != nil {
		return nil, fmt.Errorf("failed to open sql connnection: %w", err)
	}

	db.SetMaxOpenConns(1)

	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		return nil, fmt.Errorf("failed to exec foreign_keys = ON: %w", err)
	}

	r := &Repository{db: db}

	if err := r.runMigrations(ctx, cfg.MigrationDir); err != nil {
		return nil, fmt.Errorf("failed to run migrations: %w", err)
	}

	return r, nil
}


func (r *Repository) runMigrations(ctx context.Context, dir string) error {
	_, err := r.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
        version    TEXT PRIMARY KEY,
        dirty      INTEGER NOT NULL DEFAULT 0,
        applied_at TEXT    NOT NULL DEFAULT (datetime('now'))
    )`)
	if err != nil {
		return fmt.Errorf("failed to create tracking-table: %w", err)
	}

	var dirtyVersion string
	err = r.db.QueryRowContext(ctx, "SELECT version FROM schema_migrations WHERE dirty = 1 LIMIT 1").Scan(&dirtyVersion)
	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("failed to check dirty migrations: %w", err)
	}
	if dirtyVersion != "" {
		return fmt.Errorf("migration %s is dirty - fix manually and set dirty = 0", dirtyVersion)
	}

	entries, err := os.ReadDir(dir)
    if err != nil {
        return fmt.Errorf("failed to read migrations dir: %w", err)
    }

	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".up.sql") {
			files = append(files, e.Name())
		}
	}
	sort.Strings(files)

	for _, file := range files {
		version := strings.TrimSuffix(file, ".up.sql")

		var exists bool
		err = r.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version = ?)", version).Scan(&exists)
		if err != nil {
			return fmt.Errorf("failed to check if migration existst in tracking-table: %w", err)
		}
		if exists {
			continue
		}

		_, err = r.db.ExecContext(ctx, "INSERT OR REPLACE INTO schema_migrations (version, dirty) VALUES (?, 1)", version)
		if err != nil {
			return fmt.Errorf("failed to insert dirty into tracking-table: %w", err)
		}

		sqlBytes, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return fmt.Errorf("failed to read %s: %w", file, err)
		}

		if _, err := r.db.ExecContext(ctx, string(sqlBytes)); err != nil {
			return fmt.Errorf("failed to migrate %s: %w", version, err)
		}

		_, err = r.db.ExecContext(ctx, "UPDATE schema_migrations SET dirty = 0 WHERE version = ?", version)
		if err != nil {
			return fmt.Errorf("failed to update dirty in tracking-table: %w", err)
		}
	}

	return nil
}