SHELL := /bin/sh

.DEFAULT_GOAL := help

.PHONY: help install deps-check dev dev-backend dev-frontend build build-backend build-frontend \
	test test-backend test-frontend test-race lint lint-backend lint-frontend typecheck \
	format fix tidy check database-compact

help: ## Show available development commands.
	@awk 'BEGIN { FS = ":.*## " } /^[a-zA-Z0-9_-]+:.*## / { printf "  %-16s %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

install: ## Install Go modules and Bun packages.
	go mod download
	bun install --frozen-lockfile

deps-check: ## Check the Bun lockfile for compatible duplicates.
	bun run deps:check

dev: build-frontend ## Run the backend and frontend development servers.
	@$(MAKE) --no-print-directory -j2 dev-backend dev-frontend

dev-backend: ## Run the Go API server on port 7346.
	go run ./cmd/seigo

dev-frontend: ## Run Vite on port 5173 with API proxying.
	bun run dev

build: build-frontend build-backend ## Build the embedded production application.

build-backend: ## Build the seigo binary.
	go build -o seigo ./cmd/seigo

build-frontend: ## Type-check and build the frontend assets.
	bun run build

test: test-backend test-frontend ## Run all test suites.

test-backend: ## Run the Go test suite.
	go test ./...

test-frontend: ## Run the frontend test suite.
	bun run test

test-race: ## Run the Go test suite with the race detector.
	go test -race ./...

lint: lint-backend lint-frontend ## Run backend and frontend lint checks.

lint-backend: ## Run Go static analysis.
	go vet ./...

lint-frontend: ## Run ESLint.
	bun run lint

typecheck: ## Run the TypeScript compiler without emitting files.
	bun run typecheck

format: ## Format Go source files.
	gofumpt -w .

fix: ## Apply Go modernization fixes.
	go fix ./...

tidy: ## Tidy Go module dependencies.
	go mod tidy -v

check: deps-check lint test build ## Run the complete local verification gate.

database-compact: ## Compact the configured SQLite database while seigo is stopped.
	go run ./cmd/seigo database compact
