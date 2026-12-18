# Targets with a "## description" comment are listed by `make help`.

GO      ?= go
BIN_DIR := bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

# Local development database (dev/compose); override to target another one.
DATABASE_URL ?= postgres://tada:tada@localhost:5432/tada?sslmode=disable

.DEFAULT_GOAL := help

include tools.mk

.PHONY: help doctor tools generate generate-check lint lint-proto secrets build test vet fmt tidy adr clean \
	migrate-up migrate-down migrate-status migrate-new

help: ## List the documented targets
	@grep -hE '^[a-zA-Z0-9_.-]+:.*## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*## "} {printf "  %-14s %s\n", $$1, $$2}'

doctor: ## Check that this machine can run the local stack
	@$(GO) run ./dev/doctor

tools: $(TOOLS) ## Install the pinned tools from tools.mk into .tools/

generate: $(BUF) $(PROTOC_GEN_GO) $(PROTOC_GEN_CONNECT_GO) $(SQLC) ## Regenerate internal/gen from proto/ and db/
	PATH="$(dir $(PROTOC_GEN_GO)):$(dir $(PROTOC_GEN_CONNECT_GO)):$$PATH" $(BUF) generate
	rm -rf internal/gen/db
	$(SQLC) generate

# git status also catches new files, which git diff does not show.
generate-check: generate ## Fail if internal/gen differs from what is committed
	@if [ -n "$$(git status --porcelain -- internal/gen)" ]; then \
		git status --short -- internal/gen; \
		git --no-pager diff HEAD -- internal/gen; \
		echo 'internal/gen is out of date: run "make generate" and commit the result' >&2; \
		exit 1; \
	fi

lint: $(GOLANGCI_LINT) ## Lint and check formatting of the Go code
	$(GOLANGCI_LINT) run ./...

secrets: $(GITLEAKS) ## Scan the git history for committed secrets
	$(GITLEAKS) git --redact --verbose --no-banner .

lint-proto: $(BUF) ## Lint the protobuf definitions
	$(BUF) lint

build: ## Build every binary in cmd/ into bin/
	@mkdir -p $(BIN_DIR)
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/ ./cmd/...

test: ## Run unit tests
	$(GO) test ./...

vet: ## Run go vet
	$(GO) vet ./...

fmt: ## Format Go code
	$(GO) fmt ./...

tidy: ## Tidy go.mod and go.sum
	$(GO) mod tidy

MIGRATE = GOOSE_DRIVER=postgres GOOSE_DBSTRING="$(DATABASE_URL)" GOOSE_MIGRATION_DIR=db/migrations $(GOOSE)

migrate-up: $(GOOSE) ## Apply all pending migrations to DATABASE_URL
	@$(MIGRATE) up

migrate-down: $(GOOSE) ## Roll back the latest migration on DATABASE_URL
	@$(MIGRATE) down

migrate-status: $(GOOSE) ## Show which migrations are applied to DATABASE_URL
	@$(MIGRATE) status

migrate-new: $(GOOSE) ## Create the next migration: make migrate-new NEW=add_runs
	@test -n "$(NEW)" || { echo 'usage: make migrate-new NEW=add_runs' >&2; exit 2; }
	@$(MIGRATE) -s create "$(NEW)" sql

adr: ## Create the next ADR: make adr NEW="title"
	@./dev/new-adr.sh "$$NEW"

clean: ## Remove build output
	rm -rf $(BIN_DIR)
