// Package repository implements the data access layer for comments.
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
	"github.com/venexene/gonsai/internal/models"
	_ "modernc.org/sqlite"
)

type Repository struct {
	db *sql.DB
}

// New opens a SQLite database, enables foreign keys, runs migrations, and returns a ready-to-use Repository.
func New(ctx context.Context, cfg *config.Config) (*Repository, error) {
	db, err := sql.Open("sqlite", cfg.DBDSN)
	if err != nil {
		return nil, fmt.Errorf("failed to open sql connnection: %w", err)
	}

	db.SetMaxOpenConns(2)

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
	_, err := r.db.ExecContext(ctx, `
	CREATE TABLE IF NOT EXISTS schema_migrations (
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

func rowsClose(rows *sql.Rows) {
    _ = rows.Close()
}

// Create inserts a new comment.
func (r *Repository) Create(ctx context.Context, parentID *int64, author, body string) (*models.Comment, error) {
	if parentID != nil {
		var exists bool
		err := r.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM comments WHERE id = ?)", parentID).Scan(&exists)
		if err != nil {
			return nil, fmt.Errorf("failed to check if parent exists: %w", err)
		}
		if !exists {
			return nil, fmt.Errorf("failed to find parent: %d", *parentID)
		}
	}

	var c models.Comment

	err := r.db.QueryRowContext(ctx, `INSERT INTO comments (parent_id, author, body)
		VALUES (?, ?, ?)
		RETURNING id, parent_id, author, body, created_at, updated_at;
	`, parentID, author, body).Scan(&c.ID, &c.ParentID, &c.Author, &c.Body, &c.CreatedAt, &c.UpdatedAt)

	if err != nil {
		return nil, fmt.Errorf("failed to insert comment: %w", err)
	}

	return &c, nil
}

// GetTree returns a flat list of comments representing a comment tree.
func (r *Repository) GetTree(ctx context.Context, rootID *int64) ([]models.Comment, error) {
	var rows *sql.Rows
	var err error

	if rootID != nil {
		rows, err = r.db.QueryContext(ctx, `
		WITH RECURSIVE subtree AS (
			SELECT id, parent_id, author, body, created_at, updated_at, 0 AS level
			FROM comments
			WHERE id = ?
			UNION ALL
			SELECT c.id, c.parent_id, c.author, c.body, c.created_at, c.updated_at, s.level + 1
			FROM comments c
			JOIN subtree s ON c.parent_id = s.id
		)
		SELECT * FROM subtree
		ORDER BY created_at ASC;
		`, rootID)

	} else {
		rows, err = r.db.QueryContext(ctx, `
		WITH RECURSIVE subtree AS (
			SELECT id, parent_id, author, body, created_at, updated_at, 0 AS level
			FROM comments
			WHERE parent_id IS NULL
			UNION ALL
			SELECT c.id, c.parent_id, c.author, c.body, c.created_at, c.updated_at, s.level + 1
			FROM comments c
			JOIN subtree s ON c.parent_id = s.id
		)
		SELECT * FROM subtree
		ORDER BY created_at ASC;
		`)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get comments tree: %w", err)
	}

	tree := []models.Comment{}

	defer rowsClose(rows)
	for rows.Next() {
		var c models.Comment
		err := rows.Scan(&c.ID, &c.ParentID, &c.Author, &c.Body, &c.CreatedAt, &c.UpdatedAt, &c.Level)
		if err != nil {
			return nil, fmt.Errorf("failed to scan comment: %w", err)
		}
		tree = append(tree, c)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate comments: %w", err)
	}

	return tree, nil
}

// Delete removes a comment and all its descendants.
func (r *Repository) Delete(ctx context.Context, id int64) error {
	result, err := r.db.ExecContext(ctx, "DELETE FROM comments WHERE id = ?;", id)
	if err != nil {
		return fmt.Errorf("failed to delete comment %d: %w", id, err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check affected rows: %w", err)
	}
	if rows == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// Search performs a full-text search using FTS5 and returns matching comments with highlighted snippets.
func (r *Repository) Search(ctx context.Context, query string, page, pageSize int) ([]models.Comment, error) {
	offset := (page - 1) * pageSize
	rows, err := r.db.QueryContext(ctx, `
	SELECT c.id, c.parent_id, c.author, c.body, c.created_at, c.updated_at,
		snippet(comments_fts, 0, '<mark>', '</mark>', '...', 32) AS snippet
	FROM comments c
	JOIN comments_fts fts ON c.id = fts.rowid
	WHERE comments_fts MATCH ?
	ORDER BY rank
	LIMIT ? OFFSET ?;
	`, query, pageSize, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to find comments: %w", err)
	}

	comments := []models.Comment{}

	defer rowsClose(rows)
	for rows.Next() {
		var c models.Comment
		err := rows.Scan(&c.ID, &c.ParentID, &c.Author, &c.Body, &c.CreatedAt, &c.UpdatedAt, &c.Snippet)
		if err != nil {
			return nil, fmt.Errorf("failed to scan comment: %w", err)
		}
		c.Parents, err = r.getBreadcrumb(ctx, c.ID)
		if err != nil {
			return nil, fmt.Errorf("failed to get breadcrumb: %w", err)
		}
		comments = append(comments, c)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate comments: %w", err)
	}

	return comments, nil
}

func (r *Repository) getBreadcrumb(ctx context.Context, id int64) ([]models.Comment, error) {
	rows, err := r.db.QueryContext(ctx, `
	WITH RECURSIVE parents AS (
		SELECT id, parent_id, author, body FROM comments WHERE id = ?
		UNION ALL
		SELECT c.id, c.parent_id, c.author, c.body
		FROM comments c
		JOIN parents p ON c.id = p.parent_id
	)
	SELECT * FROM parents WHERE id != ?;
    `, id, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get breadcrumb of comment %d: %w", id, err)
	}

	comments := []models.Comment{}

	defer rowsClose(rows)
	for rows.Next() {
		var c models.Comment
		err := rows.Scan(&c.ID, &c.ParentID, &c.Author, &c.Body)
		if err != nil {
			return nil, fmt.Errorf("failed to scan comment: %w", err)
		}
		comments = append(comments, c)
	}
	if err = rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate comments: %w", err)
	}

	return comments, nil
}
