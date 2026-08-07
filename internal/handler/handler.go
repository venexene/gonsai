package handler

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/venexene/gonsai/internal/config"
	"github.com/venexene/gonsai/internal/models"
)

type CommentRepository interface {
	Create(ctx context.Context, parentID *int64, author, body string) (*models.Comment, error)
	GetTree(ctx context.Context, rootID *int64) ([]models.Comment, error)
	Delete(ctx context.Context, id int64) error
	Search(ctx context.Context, query string, page, pageSize int) ([]models.Comment, error)
}

type Handler struct {
	repo   CommentRepository
	logger *slog.Logger
	cfg    *config.Config
}

func New(repo CommentRepository, logger *slog.Logger, cfg *config.Config) *Handler {
	return &Handler{
		repo:   repo,
		logger: logger,
		cfg:    cfg,
	}
}

func (h *Handler) LiveCheckHandle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	response := map[string]string{"status": "UP"}
	err := json.NewEncoder(w).Encode(response)
	if err != nil {
		h.logger.Error("failed to encode response", "error", err)
	}
}

func (h *Handler) CreateCommentHandle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ParentID *int64 `json:"parent_id"`
		Author   string `json:"author"`
		Body     string `json:"body"`
	}

	err := json.NewDecoder(r.Body).Decode(&req)
	if err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	if req.Author == "" || req.Body == "" {
		http.Error(w, "author and body are required", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	c, err := h.repo.Create(ctx, req.ParentID, req.Author, req.Body)
	if err != nil {
		h.logger.Error("failed to create comment", "error", err)
		http.Error(w, "failed to create comment", http.StatusInternalServerError)
		return
	}

	response := map[string]interface{}{
		"message":    "Comment created",
		"comment_id": c.ID,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	err = json.NewEncoder(w).Encode(response)
	if err != nil {
		h.logger.Error("failed to encode response", "error", err)
	}
}

func (h *Handler) GetTreeHandle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	parentStr := r.URL.Query().Get("parent")
	var rootID *int64
	if parentStr != "" {
		id, err := strconv.ParseInt(parentStr, 10, 64)
		if err != nil {
			http.Error(w, "invalid parent id", http.StatusBadRequest)
			return
		}
		rootID = &id
	}

	ctx := r.Context()
	tree, err := h.repo.GetTree(ctx, rootID)
	if err != nil {
		h.logger.Error("failed to get tree", "error", err)
		http.Error(w, "failed to get tree", http.StatusInternalServerError)
		return
	}

	response := map[string]interface{}{
		"root_id": rootID,
		"tree":    tree,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(response)
	if err != nil {
		h.logger.Error("failed to encode response", "error", err)
	}
}

func (h *Handler) DeleteHandle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	idStr := r.PathValue("id")
	if idStr == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}

	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}

	ctx := r.Context()
	if err := h.repo.Delete(ctx, id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			http.Error(w, "comment not found", http.StatusNotFound)
			return
		}
		h.logger.Error("failed to delete comment", "error", err)
		http.Error(w, "failed to delete comment", http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) SearchHandle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	query := r.URL.Query().Get("q")

	page := 1
	if p := r.URL.Query().Get("page"); p != "" {
		parsed, err := strconv.Atoi(p)
		if err != nil || parsed < 1 {
			http.Error(w, "invalid page", http.StatusBadRequest)
			return
		}
		page = parsed
	}

	pageSize := 20
	if ps := r.URL.Query().Get("pageSize"); ps != "" {
		parsed, err := strconv.Atoi(ps)
		if err != nil || parsed < 1 || parsed > 100 {
			http.Error(w, "invalid page size", http.StatusBadRequest)
			return
		}
		pageSize = parsed
	}

	ctx := r.Context()
	comments, err := h.repo.Search(ctx, query, page, pageSize)
	if err != nil {
		h.logger.Error("failed to get search comments", "error", err)
		http.Error(w, "Failed to search comments", http.StatusInternalServerError)
		return
	}

	response := map[string]interface{}{
		"query":    query,
		"comments": comments,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	err = json.NewEncoder(w).Encode(response)
	if err != nil {
		h.logger.Error("failed to encode response", "error", err)
	}
}
