GOLANGCI_LINT_VERSION := v2.14.0
# Database from docker-compose.yml, published on port 5433.
LOCAL_DB := postgres://spots:spots@localhost:5433/photospots?sslmode=disable

.DEFAULT_GOAL := help

.PHONY: help
help: ## Show this help
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

## --- Go ---

.PHONY: build
build: web-build ## Build the frontend, then bin/photospots (which embeds it)
	go build -o bin/photospots ./cmd/photospots

.PHONY: serve
serve: build ## Run the web server against the compose database
	DATABASE_URL=$(LOCAL_DB) bin/photospots serve

.PHONY: test
test: ## Run unit tests (integration tests skip)
	go test ./...

.PHONY: test-integration
test-integration: ## Run all tests against the compose database (make db first)
	TEST_DATABASE_URL=$(LOCAL_DB) go test -count=1 ./...

.PHONY: lint
lint: ## Run golangci-lint
	golangci-lint run ./...

.PHONY: fmt
fmt: ## Format code (gofmt + goimports)
	golangci-lint fmt ./...

.PHONY: tidy
tidy: ## Tidy go.mod and go.sum
	go mod tidy

.PHONY: check
check: lint test ## Lint and test, e.g. before committing

.PHONY: ci
ci: ## Run what GitHub Actions runs (.github/workflows/ci.yml), one step after another
	$(MAKE) lint
	$(MAKE) db
	$(MAKE) test-integration
	cd web && npm ci && npm run lint && npm run build
	docker compose build app

.PHONY: tools
tools: ## Install golangci-lint at the pinned version
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

.PHONY: clean
clean: ## Remove build output
	rm -rf bin

## --- Frontend (web/) ---

.PHONY: web-install
web-install: ## Install frontend dependencies
	cd web && npm install

.PHONY: web-dev
web-dev: ## Run the React dev server on :5173 (needs the Go server on :8080)
	cd web && npm run dev

.PHONY: web-build
web-build: ## Type-check and build the frontend into internal/api/web/dist
	cd web && npm run build

.PHONY: web-lint
web-lint: ## Lint the frontend
	cd web && npm run lint

## --- Docker ---

.PHONY: up
up: ## Start database and web server
	docker compose up -d --build

.PHONY: db
db: ## Start only the database
	docker compose up -d --wait db

.PHONY: down
down: ## Stop everything (data is kept)
	docker compose down

.PHONY: ingest
ingest: ## Import Wikimedia Commons photos
	docker compose run --rm app ingest-commons

.PHONY: ingest-flickr
ingest-flickr: ## Import Flickr photos (needs FLICKR_API_KEY in .env)
	docker compose run --rm app ingest-flickr

.PHONY: tag
tag: ## Run the CLIP tagger on pending photos
	docker compose run --rm tagger

.PHONY: cluster
cluster: ## Rebuild spots
	docker compose run --rm app cluster

.PHONY: refresh
refresh: tag cluster ## Tag new photos, then rebuild spots
