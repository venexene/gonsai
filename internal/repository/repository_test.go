package repository

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func setupTestDB(t *testing.T) *Repository {
	t.Helper()

	dbPath := filepath.Join(t.TempDir(), "test.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("failed to open test db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	db.SetMaxOpenConns(2)

	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatalf("foreign_keys pragma: %v", err)
	}

	migrationPath := filepath.Join("..", "..", "migrations", "001_init.up.sql")
	sqlBytes, err := os.ReadFile(migrationPath)
	if err != nil {
		t.Fatalf("read migration file: %v", err)
	}
	if _, err := db.Exec(string(sqlBytes)); err != nil {
		t.Fatalf("apply migration: %v", err)
	}

	return &Repository{db: db}
}

func TestCreate(t *testing.T) {
	ctx := context.Background()

	t.Run("root comment", func(t *testing.T) {
		repo := setupTestDB(t)
		c, err := repo.Create(ctx, nil, "Вася", "Привет!")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if c.ID != 1 {
			t.Errorf("ID: got %d, want 1", c.ID)
		}
		if c.Author != "Вася" {
			t.Errorf("Author: got %q, want %q", c.Author, "Вася")
		}
		if c.Body != "Привет!" {
			t.Errorf("Body: got %q, want %q", c.Body, "Привет!")
		}
		if c.ParentID != nil {
			t.Errorf("ParentID: got %v, want nil", c.ParentID)
		}
		if c.CreatedAt == "" {
			t.Error("CreatedAt should not be empty")
		}
	})

	t.Run("reply to existing", func(t *testing.T) {
		repo := setupTestDB(t)
		root, _ := repo.Create(ctx, nil, "A", "root")
		parentID := root.ID
		c, err := repo.Create(ctx, &parentID, "B", "reply")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if c.ParentID == nil || *c.ParentID != root.ID {
			t.Errorf("ParentID: got %v, want %d", c.ParentID, root.ID)
		}
	})

	t.Run("reply to non-existent", func(t *testing.T) {
		repo := setupTestDB(t)
		badID := int64(999)
		_, err := repo.Create(ctx, &badID, "A", "body")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})

	t.Run("empty author rejected by DB", func(t *testing.T) {
		repo := setupTestDB(t)
		_, err := repo.Create(ctx, nil, "", "body")
		if err == nil {
			t.Fatal("expected CHECK constraint error, got nil")
		}
	})

	t.Run("multiple roots", func(t *testing.T) {
		repo := setupTestDB(t)
		c1, _ := repo.Create(ctx, nil, "A", "first")
		c2, _ := repo.Create(ctx, nil, "B", "second")
		if c1.ID == c2.ID {
			t.Error("IDs should be different")
		}
	})
}

func TestGetTree(t *testing.T) {
	ctx := context.Background()

	t.Run("empty db", func(t *testing.T) {
		repo := setupTestDB(t)
		tree, err := repo.GetTree(ctx, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(tree) != 0 {
			t.Errorf("expected empty, got %d comments", len(tree))
		}
	})

	t.Run("roots only", func(t *testing.T) {
		repo := setupTestDB(t)
		_, _ = repo.Create(ctx, nil, "A", "root1")
		_, _ = repo.Create(ctx, nil, "B", "root2")

		tree, err := repo.GetTree(ctx, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(tree) != 2 {
			t.Fatalf("expected 2 roots, got %d", len(tree))
		}
		for _, c := range tree {
			if c.Level != 0 {
				t.Errorf("root comment %d has level %d, want 0", c.ID, c.Level)
			}
		}
	})

	t.Run("tree with replies", func(t *testing.T) {
		repo := setupTestDB(t)
		r1, _ := repo.Create(ctx, nil, "A", "root")
		_, _ = repo.Create(ctx, nil, "B", "root")

		pid := r1.ID
		_, _ = repo.Create(ctx, &pid, "C", "reply to r1")

		tree, err := repo.GetTree(ctx, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(tree) != 3 {
			t.Fatalf("expected 3 (2 roots + 1 reply), got %d", len(tree))
		}
	})

	t.Run("specific subtree", func(t *testing.T) {
		repo := setupTestDB(t)
		r1, _ := repo.Create(ctx, nil, "A", "root1")
		_, _ = repo.Create(ctx, nil, "B", "root2")
		pid := r1.ID
		reply, _ := repo.Create(ctx, &pid, "C", "reply")
		replyID := reply.ID

		tree, err := repo.GetTree(ctx, &replyID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(tree) != 1 {
			t.Fatalf("expected 1 (the reply itself), got %d", len(tree))
		}
		if tree[0].ID != replyID {
			t.Errorf("wrong comment: got ID=%d", tree[0].ID)
		}
	})

	t.Run("deep nesting", func(t *testing.T) {
		repo := setupTestDB(t)
		r, _ := repo.Create(ctx, nil, "L0", "root")

		pid1 := r.ID
		l1, _ := repo.Create(ctx, &pid1, "L1", "level1")

		pid2 := l1.ID
		l2, _ := repo.Create(ctx, &pid2, "L2", "level2")

		tree, err := repo.GetTree(ctx, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(tree) != 3 {
			t.Fatalf("expected 3, got %d", len(tree))
		}
		levels := map[int64]int{}
		for _, c := range tree {
			levels[c.ID] = c.Level
		}
		if levels[r.ID] != 0 {
			t.Errorf("root level: got %d, want 0", levels[r.ID])
		}
		if levels[l1.ID] != 1 {
			t.Errorf("level1: got %d, want 1", levels[l1.ID])
		}
		if levels[l2.ID] != 2 {
			t.Errorf("level2: got %d, want 2", levels[l2.ID])
		}
	})

	t.Run("non-existent subtree", func(t *testing.T) {
		repo := setupTestDB(t)
		badID := int64(999)
		tree, err := repo.GetTree(ctx, &badID)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(tree) != 0 {
			t.Errorf("expected empty, got %d", len(tree))
		}
	})
}

func TestDelete(t *testing.T) {
	ctx := context.Background()

	t.Run("delete existing comment", func(t *testing.T) {
		repo := setupTestDB(t)
		c, _ := repo.Create(ctx, nil, "A", "body")
		if err := repo.Delete(ctx, c.ID); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("delete non-existent", func(t *testing.T) {
		repo := setupTestDB(t)
		err := repo.Delete(ctx, 999)
		if err != sql.ErrNoRows {
			t.Errorf("expected sql.ErrNoRows, got %v", err)
		}
	})

	t.Run("cascade delete removes replies", func(t *testing.T) {
		repo := setupTestDB(t)
		r, _ := repo.Create(ctx, nil, "A", "root")
		pid := r.ID
		_, _ = repo.Create(ctx, &pid, "B", "reply")

		if err := repo.Delete(ctx, r.ID); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		tree, err := repo.GetTree(ctx, nil)
		if err != nil {
			t.Fatalf("get tree: %v", err)
		}
		if len(tree) != 0 {
			t.Errorf("expected 0 after cascade delete, got %d", len(tree))
		}
	})

	t.Run("delete only one subtree", func(t *testing.T) {
		repo := setupTestDB(t)
		r1, _ := repo.Create(ctx, nil, "A", "root1")
		pid1 := r1.ID
		_, _ = repo.Create(ctx, &pid1, "B", "reply1")

		r2, _ := repo.Create(ctx, nil, "C", "root2")
		pid2 := r2.ID
		_, _ = repo.Create(ctx, &pid2, "D", "reply2")

		_ = repo.Delete(ctx, r1.ID)

		tree, err := repo.GetTree(ctx, nil)
		if err != nil {
			t.Fatalf("get tree: %v", err)
		}
		if len(tree) != 2 {
			t.Errorf("expected 2 after partial delete, got %d", len(tree))
		}
	})
}

func TestSearch(t *testing.T) {
	ctx := context.Background()

	t.Run("finds matching comment", func(t *testing.T) {
		repo := setupTestDB(t)
		_, _ = repo.Create(ctx, nil, "A", "сегодня прекрасная погода")

		results, err := repo.Search(ctx, "погода", 1, 20)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].Snippet == "" {
			t.Error("snippet should not be empty")
		}
	})

	t.Run("no matches", func(t *testing.T) {
		repo := setupTestDB(t)
		_, _ = repo.Create(ctx, nil, "A", "hello")

		results, err := repo.Search(ctx, "zzzzznonexistent", 1, 20)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 0 {
			t.Errorf("expected 0 results, got %d", len(results))
		}
	})

	t.Run("respects page size", func(t *testing.T) {
		repo := setupTestDB(t)
		for i := 0; i < 5; i++ {
			_, _ = repo.Create(ctx, nil, "A", "общий текст для поиска")
		}

		results, err := repo.Search(ctx, "текст", 1, 3)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 3 {
			t.Errorf("page 1: expected 3, got %d", len(results))
		}

		results, err = repo.Search(ctx, "текст", 2, 3)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 2 {
			t.Errorf("page 2: expected 2 remaining, got %d", len(results))
		}
	})

	t.Run("breadcrumb for nested comment", func(t *testing.T) {
		repo := setupTestDB(t)
		root, _ := repo.Create(ctx, nil, "Admin", "Анонс")
		pid := root.ID
		reply, _ := repo.Create(ctx, &pid, "User", "прекрасная погода сегодня")

		results, err := repo.Search(ctx, "погода", 1, 20)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(results) != 1 {
			t.Fatalf("expected 1 result, got %d", len(results))
		}
		if results[0].ID != reply.ID {
			t.Errorf("wrong comment found: ID=%d", results[0].ID)
		}
		if len(results[0].Parents) != 1 {
			t.Errorf("expected 1 parent, got %d", len(results[0].Parents))
		}
		if results[0].Parents[0].ID != root.ID {
			t.Errorf("parent ID: got %d, want %d", results[0].Parents[0].ID, root.ID)
		}
	})
}
