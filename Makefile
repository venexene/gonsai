.PHONY: up down test lint build run clean clean-db

APP_NAME = server
DB_FILE  = gonsai.db

##@ Build & Run

up: build run

down:
	@echo "Stopping..."
	@pkill -f "$(APP_NAME)" 2>/dev/null || true

build:
	CGO_ENABLED=0 go build -ldflags="-s -w" -o $(APP_NAME) ./cmd/server/

run: build
	./$(APP_NAME)

##@ Development

test:
	go test -race -count=1 ./internal/...

test-verbose:
	go test -race -v -count=1 ./internal/...

lint:
	golangci-lint run ./...

##@ Docker

docker-build:
	docker build -t gonsai .

docker-run: docker-build
	docker run --rm -p 8080:8080 -v $$(pwd)/$(DB_FILE):/gonsai.db gonsai

##@ Cleanup

clean:
	rm -f $(APP_NAME)

clean-db:
	rm -f $(DB_FILE)