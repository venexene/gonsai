package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/venexene/gonsai/internal/config"
	"github.com/venexene/gonsai/internal/models"
)

type mockRepo struct {
	createFn  func(ctx context.Context, parentID *int64, author, body string) (*models.Comment, error)
	getTreeFn func(ctx context.Context, rootID *int64) ([]models.Comment, error)
	deleteFn  func(ctx context.Context, id int64) error
	searchFn  func(ctx context.Context, query string, page, pageSize int) ([]models.Comment, error)
}

func (m *mockRepo) Create(ctx context.Context, parentID *int64, author, body string) (*models.Comment, error) {
	return m.createFn(ctx, parentID, author, body)
}

func (m *mockRepo) GetTree(ctx context.Context, rootID *int64) ([]models.Comment, error) {
	return m.getTreeFn(ctx, rootID)
}

func (m *mockRepo) Delete(ctx context.Context, id int64) error {
	return m.deleteFn(ctx, id)
}

func (m *mockRepo) Search(ctx context.Context, query string, page, pageSize int) ([]models.Comment, error) {
	return m.searchFn(ctx, query, page, pageSize)
}

func newTestHandler(repo CommentRepository) *Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(repo, logger, &config.Config{})
}

func TestLiveCheckHandle(t *testing.T) {
	h := newTestHandler(&mockRepo{})

	req := httptest.NewRequest(http.MethodGet, "/live", nil)
	w := httptest.NewRecorder()

	h.LiveCheckHandle(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("status: got %d, want %d", w.Code, http.StatusOK)
	}

	var resp map[string]string
	_ = json.NewDecoder(w.Body).Decode(&resp)
	if resp["status"] != "UP" {
		t.Errorf("status field: got %q, want %q", resp["status"], "UP")
	}
}

func TestCreateCommentHandle(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		body       string
		mockCreate func(ctx context.Context, parentID *int64, author, body string) (*models.Comment, error)
		wantStatus int
		wantID     int64
	}{
		{
			name:   "successful root comment",
			method: http.MethodPost,
			body:   `{"author":"Вася","body":"Привет!"}`,
			mockCreate: func(ctx context.Context, parentID *int64, author, body string) (*models.Comment, error) {
				return &models.Comment{ID: 1, Author: author, Body: body}, nil
			},
			wantStatus: http.StatusCreated,
			wantID:     1,
		},
		{
			name:   "reply to existing",
			method: http.MethodPost,
			body:   `{"parent_id":1,"author":"Петя","body":"Ответ"}`,
			mockCreate: func(ctx context.Context, parentID *int64, author, body string) (*models.Comment, error) {
				if parentID == nil || *parentID != 1 {
					t.Errorf("expected parent_id=1, got %v", parentID)
				}
				return &models.Comment{ID: 2, ParentID: parentID, Author: author, Body: body}, nil
			},
			wantStatus: http.StatusCreated,
			wantID:     2,
		},
		{
			name:       "wrong method",
			method:     http.MethodGet,
			body:       `{"author":"A","body":"B"}`,
			mockCreate: nil,
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "invalid json",
			method:     http.MethodPost,
			body:       `{bad`,
			mockCreate: nil,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "empty author",
			method:     http.MethodPost,
			body:       `{"author":"","body":"text"}`,
			mockCreate: nil,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "empty body",
			method:     http.MethodPost,
			body:       `{"author":"A","body":""}`,
			mockCreate: nil,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:   "repo error returns 500",
			method: http.MethodPost,
			body:   `{"author":"A","body":"text"}`,
			mockCreate: func(ctx context.Context, parentID *int64, author, body string) (*models.Comment, error) {
				return nil, errors.New("db down")
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepo{createFn: tt.mockCreate}
			h := newTestHandler(repo)

			req := httptest.NewRequest(tt.method, "/comments", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()

			h.CreateCommentHandle(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("status: got %d, want %d", w.Code, tt.wantStatus)
			}

			if tt.wantStatus == http.StatusCreated {
				var resp map[string]interface{}
				_ = json.NewDecoder(w.Body).Decode(&resp)
				if resp["comment_id"] == nil {
					t.Error("response should contain comment_id")
				}
			}
		})
	}
}

func TestGetTreeHandle(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		mockTree   func(ctx context.Context, rootID *int64) ([]models.Comment, error)
		wantStatus int
	}{
		{
			name:  "all roots",
			query: "",
			mockTree: func(ctx context.Context, rootID *int64) ([]models.Comment, error) {
				if rootID != nil {
					t.Error("expected rootID=nil for all roots")
				}
				return []models.Comment{{ID: 1, Author: "A", Body: "root"}}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:  "specific subtree",
			query: "?parent=42",
			mockTree: func(ctx context.Context, rootID *int64) ([]models.Comment, error) {
				if rootID == nil || *rootID != 42 {
					t.Errorf("expected rootID=42, got %v", rootID)
				}
				return []models.Comment{{ID: 42, Author: "A", Body: "comment"}}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "invalid parent id",
			query:      "?parent=abc",
			mockTree:   nil,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "wrong method",
			query:      "",
			mockTree:   nil,
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:  "repo error returns 500",
			query: "",
			mockTree: func(ctx context.Context, rootID *int64) ([]models.Comment, error) {
				return nil, errors.New("db down")
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepo{getTreeFn: tt.mockTree}
			h := newTestHandler(repo)

			method := http.MethodGet
			if tt.wantStatus == http.StatusMethodNotAllowed {
				method = http.MethodPost
			}

			req := httptest.NewRequest(method, "/comments"+tt.query, nil)
			w := httptest.NewRecorder()

			h.GetTreeHandle(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("status: got %d, want %d (query=%q)", w.Code, tt.wantStatus, tt.query)
			}
		})
	}
}

func TestDeleteHandle(t *testing.T) {
	tests := []struct {
		name       string
		url        string
		method     string
		mockDelete func(ctx context.Context, id int64) error
		wantStatus int
	}{
		{
			name:   "successful delete",
			url:    "/comments/42",
			method: http.MethodDelete,
			mockDelete: func(ctx context.Context, id int64) error {
				if id != 42 {
					t.Errorf("expected id=42, got %d", id)
				}
				return nil
			},
			wantStatus: http.StatusNoContent,
		},
		{
			name:   "not found",
			url:    "/comments/999",
			method: http.MethodDelete,
			mockDelete: func(ctx context.Context, id int64) error {
				return sql.ErrNoRows
			},
			wantStatus: http.StatusNotFound,
		},
		{
			name:   "invalid id",
			url:    "/comments/abc",
			method: http.MethodDelete,
			mockDelete: func(ctx context.Context, id int64) error {
				return nil
			},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "missing id",
			url:        "/comments/",
			method:     http.MethodDelete,
			mockDelete: nil,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "wrong method",
			url:        "/comments/42",
			method:     http.MethodGet,
			mockDelete: nil,
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:   "repo error returns 500",
			url:    "/comments/42",
			method: http.MethodDelete,
			mockDelete: func(ctx context.Context, id int64) error {
				return errors.New("db down")
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepo{deleteFn: tt.mockDelete}
			h := newTestHandler(repo)

			req := httptest.NewRequest(tt.method, tt.url, nil)
			req.SetPathValue("id", extractID(tt.url))
			w := httptest.NewRecorder()

			h.DeleteHandle(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("status: got %d, want %d (url=%q)", w.Code, tt.wantStatus, tt.url)
			}
		})
	}
}

func TestSearchHandle(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		mockSearch func(ctx context.Context, query string, page, pageSize int) ([]models.Comment, error)
		wantStatus int
	}{
		{
			name:  "successful search",
			query: "?q=погода",
			mockSearch: func(ctx context.Context, query string, page, pageSize int) ([]models.Comment, error) {
				if query != "погода" {
					t.Errorf("query: got %q, want %q", query, "погода")
				}
				return []models.Comment{{ID: 1, Author: "A", Body: "погода", Snippet: "<mark>погода</mark>"}}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:  "with pagination params",
			query: "?q=test&page=2&pageSize=10",
			mockSearch: func(ctx context.Context, query string, page, pageSize int) ([]models.Comment, error) {
				if page != 2 {
					t.Errorf("page: got %d, want 2", page)
				}
				if pageSize != 10 {
					t.Errorf("pageSize: got %d, want 10", pageSize)
				}
				return []models.Comment{}, nil
			},
			wantStatus: http.StatusOK,
		},
		{
			name:       "invalid page",
			query:      "?q=test&page=abc",
			mockSearch: nil,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid page size",
			query:      "?q=test&pageSize=999",
			mockSearch: nil,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "wrong method",
			query:      "?q=test",
			mockSearch: nil,
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:  "repo error returns 500",
			query: "?q=test",
			mockSearch: func(ctx context.Context, query string, page, pageSize int) ([]models.Comment, error) {
				return nil, errors.New("fts broken")
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepo{searchFn: tt.mockSearch}
			h := newTestHandler(repo)

			method := http.MethodGet
			if tt.wantStatus == http.StatusMethodNotAllowed {
				method = http.MethodPost
			}

			req := httptest.NewRequest(method, "/comments/search"+tt.query, nil)
			w := httptest.NewRecorder()

			h.SearchHandle(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("status: got %d, want %d", w.Code, tt.wantStatus)
			}
		})
	}
}

func TestSearchHandle_JSONContentType(t *testing.T) {
	repo := &mockRepo{
		searchFn: func(ctx context.Context, query string, page, pageSize int) ([]models.Comment, error) {
			return []models.Comment{{ID: 1, Author: "A", Body: "text"}}, nil
		},
	}
	h := newTestHandler(repo)

	req := httptest.NewRequest(http.MethodGet, "/comments/search?q=text", nil)
	w := httptest.NewRecorder()

	h.SearchHandle(w, req)

	ct := w.Header().Get("Content-Type")
	if !strings.Contains(ct, "application/json") {
		t.Errorf("Content-Type: got %q, want application/json", ct)
	}
}

func extractID(url string) string {
	parts := strings.Split(strings.TrimRight(url, "/"), "/")
	if len(parts) > 0 {
		return parts[len(parts)-1]
	}
	return ""
}
