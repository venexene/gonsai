# Gonsai

[![Go Version](https://img.shields.io/badge/Go-1.25-00ADD8?logo=go)](https://go.dev/)
[![CI](https://github.com/venexene/gonsai/actions/workflows/ci.yml/badge.svg)](https://github.com/venexene/gonsai/actions)
[![Docker](https://img.shields.io/badge/Docker-ready-2496ED?logo=docker)](https://www.docker.com/)
[![License](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

Tree-structured comment service with full-text search. SQLite persistence, recursive CTE queries, FTS5 search with snippet highlighting, REST API, and a vanilla JS web UI. Built with Go stdlib - zero framework dependencies.

## Tech Stack

**Go** · **net/http** · **SQLite** · **FTS5** · **vanilla HTML/CSS/JS** · **Docker** · **GitHub Actions**

## Architecture

```mermaid
flowchart TB
    Browser[Browser / API Client] -->|HTTP| Router[net/http ServeMux]
    Router -->|POST /comments| Create[Create Handler]
    Router -->|GET /comments| Tree[Tree Handler]
    Router -->|DELETE /comments/{id}| Delete[Delete Handler]
    Router -->|GET /comments/search| Search[Search Handler]
    Create -->|INSERT + parent check| DB[(SQLite)]
    Tree -->|recursive CTE| DB
    Delete -->|CASCADE delete| DB
    Search -->|FTS5 MATCH + snippet| DB
    Search -->|breadcrumb CTE| DB
    DB -->|FTS5 triggers| FTS[FTS5 Index]
```

## Quick start

```bash
cp .env.example .env
make up
```

Open `http://localhost:8080` — web UI with comment tree, search, and inline replies.

Or with Docker:

```bash
make docker-run
```

## API

### Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/comments` | Create a comment |
| `GET` | `/comments` | Get all root comments with their subtrees |
| `GET` | `/comments?parent={id}` | Get a specific subtree |
| `DELETE` | `/comments/{id}` | Delete a comment and all its replies |
| `GET` | `/comments/search?q={query}` | Full-text search with snippet highlighting |

### FTS5 search syntax

| Query | Finds |
|-------|-------|
| `hello` | Comments containing "hello" |
| `"exact phrase"` | Exact phrase match |
| `prefix*` | Prefix search |
| `cats NOT dogs` | "cats" but not "dogs" |ы

## Configuration

All settings in `.env`. Copy `.env.example` and adjust as needed.

| Variable | Default | Purpose |
|----------|---------|---------|
| `HTTP_PORT` | `8080` | Listen port |
| `LOG_FORMAT` | `text` | Logging format: `text` or `json` |
| `DB_DSN` | `gonsai.db` | SQLite database file path |
| `MIGRATION_DIR` | `migrations` | Path to migration files |

The application starts with no required environment variables - all settings have sensible defaults.

## Structure

```
cmd/
  server/
    main.go               entry point, calls app.Run()
internal/
  app/                    dependency injection, router setup, graceful shutdown
  config/                 .env loader with validation and defaults
  handler/                HTTP handlers with consumer-side repository interface
  models/                 shared data types
  repository/             SQLite CRUD, recursive CTE, FTS5 search, custom migrations
migrations/               SQL migration files
web/                      vanilla HTML + CSS + JS frontend
```

### Key design decisions

- **No router framework** - Go 1.22+ `net/http` patterns with method routing
- **No ORM** - raw SQL with `database/sql`, recursive CTE for tree queries
- **Custom migration engine** - file-based migrations with dirty-state tracking, no external migration library
- **FTS5 with content delegation** - full-text index without duplicating text in the database
- **Graceful shutdown** - signal handling with configurable timeout

## Testing

```bash
make test                         # unit + integration tests with race detector
make test-verbose                 # verbose output
make lint                         # golangci-lint
```

| Layer | Type | Details |
|-------|------|---------|
| **Repository** | Integration | In-memory SQLite with real FTS5, recursive CTE, cascade deletes |
| **Handlers** | Unit + mocks | `httptest` + mock `CommentRepository`, table-driven |
| **Config** | Unit | `os.Setenv` with defaults and validation |

52 test cases total across 3 packages.

## Development

```bash
make up            # build and start the server
make down          # stop the server
make run           # build and run
make test          # run tests with race detection
make test-verbose  # run tests with verbose output
make lint          # run golangci-lint
make build         # build binary
make clean         # remove binary
make clean-db      # remove database file
make docker-build  # build Docker image
make docker-run    # build and run in Docker
```
