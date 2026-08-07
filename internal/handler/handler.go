package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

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
	repo CommentRepository
	logger *slog.Logger
	cfg *config.Config
}

func New(repo CommentRepository, logger *slog.Logger, cfg *config.Config) *Handler {
	return &Handler{
		repo: repo,
		logger: logger,
		cfg: cfg,
	}
}

func (h *Handler) LiveCheckHandle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)

	response := map[string]string{"status": "UP"}
	json.NewEncoder(w).Encode(response)
}