GOLANGCI_LINT_VERSION := v2.14.0
RUFF_VERSION := 0.17.6
# Python tools live in the project venv (python3 -m venv .venv), see py-tools.
RUFF := .venv/bin/ruff
# Database from docker-compose.yml, published on port 5433.
LOCAL_DB := postgres://spots:spots@localhost:5433/photospots?sslmode=disable

.DEFAULT_GOAL := help

# Targets are grouped by the "##@" headings below. Backend targets start with
# go-, frontend targets with web-, Python (tagger) targets with py-; the first
# group runs them all.

.PHONY: help
help: ## Show this help
	@awk 'BEGIN { FS = ":.*## " } \
		/^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } \
		/^[a-zA-Z_-]+:.*## / { printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

##@ Everything: backend, frontend and Python together

.PHONY: fmt
fmt: go-fmt web-fmt py-fmt ## Format all code

.PHONY: fmt-check
fmt-check: go-fmt-check web-fmt-check py-fmt-check ## Fail if any code isn't formatted, changing nothing

.PHONY: build
build: web-build go-build ## Build the frontend, then bin/photospots with it embedded

.PHONY: lint
lint: go-lint web-lint ## Lint the backend and the frontend

.PHONY: test
test: go-test ## Run the tests (only the backend has any)

.PHONY: check
check: lint test ## Lint and test, e.g. before committing

.PHONY: ci
ci: ## Run what GitHub Actions runs (.github/workflows/ci.yml), one step after another
	$(MAKE) go-lint
	$(MAKE) py-fmt-check
	$(MAKE) db
	$(MAKE) go-test-integration
	cd web && npm ci && npm run fmt:check && npm run lint && npm run build
	docker compose build app

.PHONY: clean
clean: ## Remove build output: bin/ and the built frontend
	rm -rf bin internal/api/web/dist

##@ Backend: Go (cmd/, internal/)

.PHONY: go-build
go-build: ## Build bin/photospots, embedding the last web-build if there is one
	go build -o bin/photospots ./cmd/photospots

.PHONY: go-serve
go-serve: build ## Build everything, then serve API and app on :8080 against the compose database
	DATABASE_URL=$(LOCAL_DB) bin/photospots serve

.PHONY: go-test
go-test: ## Run unit tests (integration tests skip)
	go test ./...

.PHONY: go-test-integration
go-test-integration: ## Run all tests against the compose database (make db first)
	TEST_DATABASE_URL=$(LOCAL_DB) go test -count=1 ./...

.PHONY: go-lint
go-lint: ## Run golangci-lint
	golangci-lint run ./...

.PHONY: go-fmt
go-fmt: ## Format Go code (gofmt + goimports)
	golangci-lint fmt ./...

.PHONY: go-fmt-check
go-fmt-check: ## Show unformatted Go code as a diff, and fail if there is any
	golangci-lint fmt --diff ./...

.PHONY: go-tidy
go-tidy: ## Tidy go.mod and go.sum
	go mod tidy

.PHONY: go-tools
go-tools: ## Install golangci-lint at the pinned version
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

##@ Frontend: React (web/)

.PHONY: web-install
web-install: ## Install frontend dependencies
	cd web && npm install

.PHONY: web-dev
web-dev: ## Run the dev server on :5173 with hot reload (needs go-serve or `make up` for /api)
	cd web && npm run dev

.PHONY: web-build
web-build: ## Type-check and build into internal/api/web/dist, for go-build to embed
	cd web && npm run build

.PHONY: web-fmt
web-fmt: ## Format the frontend (oxfmt, config in web/.oxfmtrc.json)
	cd web && npm run fmt

.PHONY: web-fmt-check
web-fmt-check: ## List unformatted frontend files, and fail if there are any
	cd web && npm run fmt:check

.PHONY: web-lint
web-lint: ## Lint the frontend (oxlint)
	cd web && npm run lint

##@ Python: tagger/ and tools/

.PHONY: py-tools
py-tools: ## Create .venv if needed and install ruff at the pinned version
	test -d .venv || python3 -m venv .venv
	.venv/bin/pip install -q ruff==$(RUFF_VERSION)

.PHONY: py-fmt
py-fmt: ## Format Python (ruff, config in ruff.toml)
	$(RUFF) format tagger tools

.PHONY: py-fmt-check
py-fmt-check: ## Show unformatted Python as a diff, and fail if there is any
	$(RUFF) format --diff tagger tools

##@ Docker: services and the data pipeline

.PHONY: up
up: ## Start the database and the app (Docker build of backend + frontend) on :8080
	docker compose up -d --build

.PHONY: db
db: ## Start only the database, on :5433
	docker compose up -d --wait db

.PHONY: down
down: ## Stop everything (data is kept)
	docker compose down

.PHONY: ingest
ingest: ## 1. Import Wikimedia Commons photos
	docker compose run --rm app ingest-commons

.PHONY: ingest-flickr
ingest-flickr: ## 1. Import Flickr photos (needs FLICKR_API_KEY in .env)
	docker compose run --rm app ingest-flickr

.PHONY: tag
tag: ## 2. Run the CLIP tagger on pending photos
	docker compose run --rm --build tagger

.PHONY: cluster
cluster: ## 3. Rebuild spots (and their genre shares) from tagged photos
	docker compose run --rm app cluster

.PHONY: refresh
refresh: tag cluster ## 2 + 3: tag new photos, then rebuild spots
