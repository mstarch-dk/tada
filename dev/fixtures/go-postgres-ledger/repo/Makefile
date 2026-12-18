GO            ?= go
GOLANGCI_LINT ?= $(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0

.PHONY: build test lint

build:
	$(GO) build -o bin/ ./cmd/...

# Needs DATABASE_URL; see AGENTS.md.
test:
	$(GO) test ./...

lint:
	$(GOLANGCI_LINT) run ./...
