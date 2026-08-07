// Package app wires dependencies, starts the HTTP server, and handles graceful shutdown.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/venexene/gonsai/internal/config"
	"github.com/venexene/gonsai/internal/handler"
	"github.com/venexene/gonsai/internal/repository"
)

// Dependencies holds all application-wide components for dependency injection.
type Dependencies struct {
	Config     *config.Config
	Logger     *slog.Logger
	Repository *repository.Repository
	Server     *http.Server
	Router	   *http.ServeMux
}

// Run initializes dependencies, starts the HTTP server, and blocks until a shutdown signal is received.
func Run() error {
	dep := &Dependencies{}
	var err error

	dep.Config, err = config.Load(".env")
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	var logHandler slog.Handler
	if dep.Config.LogFormat == config.LogFormatJSON {
		logHandler = slog.NewJSONHandler(os.Stdout, nil)
	} else {
		logHandler = slog.NewTextHandler(os.Stdout, nil)
	}
	dep.Logger = slog.New(logHandler)
	dep.Logger.Info("loaded config")
	dep.Logger.Info("created logger")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	dep.Repository, err = repository.New(ctx, dep.Config)
	if err != nil {
		dep.Logger.Error("failed to connect database", "error", err)
		return fmt.Errorf("failed to connect database: %w", err)
	}
	dep.Logger.Info("created repository")

	dep.Router = createRouter(dep)

	dep.Server = &http.Server{
		Addr:         ":" + dep.Config.HTTPPort,
		Handler:      dep.Router,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  120 * time.Second,
	}
	dep.Logger.Info("created server")

	errCh := make(chan error, 1)
	go func() {
		if err := dep.Server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()
	dep.Logger.Info("started HTTP server on port", "port", dep.Config.HTTPPort)

	select {
	case <-ctx.Done():
		dep.Logger.Info("shutting down server...")

		ctxShutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := dep.Server.Shutdown(ctxShutdown); err != nil {
			dep.Logger.Error("failed to shutdown server", "error", err)
			return fmt.Errorf("failed to shutdown server: %w", err)
		}
		dep.Logger.Info("shutdown server")
	case err := <-errCh:
		dep.Logger.Error("HTTP server error", "error", err)
		return fmt.Errorf("HTTP server error: %w", err)
	}

	return nil
}

func createRouter(dep *Dependencies) *http.ServeMux {
	router := http.NewServeMux()

	handler := handler.New(dep.Repository, dep.Logger, dep.Config)

	router.HandleFunc("/live", handler.LiveCheckHandle)

	router.HandleFunc("POST /comments", handler.CreateCommentHandle)

	router.HandleFunc("GET /comments", handler.GetTreeHandle)

	router.HandleFunc("DELETE /comments/{id}", handler.DeleteHandle)

	router.HandleFunc("GET /comments/search", handler.SearchHandle)

	return router
}