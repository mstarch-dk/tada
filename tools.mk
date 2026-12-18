# Pinned development tools. `make tools` builds each one from source with
# `go install <package>@<version>`, which the Go checksum database verifies.
# The version is part of the install path, so changing a pin here is enough to
# make the next `make` run install and use the new version.
#
# Keep PROTOC_GEN_GO and PROTOC_GEN_CONNECT_GO equal to the versions of
# google.golang.org/protobuf and connectrpc.com/connect in go.mod.

BUF_VERSION                   := v1.76.0
PROTOC_GEN_GO_VERSION         := v1.36.12
PROTOC_GEN_CONNECT_GO_VERSION := v1.21.1
SQLC_VERSION                  := v1.31.1
GOOSE_VERSION                 := v3.30.2
GOLANGCI_LINT_VERSION         := v2.16.0
GITLEAKS_VERSION              := v8.30.1

TOOLS_DIR := $(CURDIR)/.tools

BUF                   := $(TOOLS_DIR)/buf-$(BUF_VERSION)/buf
PROTOC_GEN_GO         := $(TOOLS_DIR)/protoc-gen-go-$(PROTOC_GEN_GO_VERSION)/protoc-gen-go
PROTOC_GEN_CONNECT_GO := $(TOOLS_DIR)/protoc-gen-connect-go-$(PROTOC_GEN_CONNECT_GO_VERSION)/protoc-gen-connect-go
SQLC                  := $(TOOLS_DIR)/sqlc-$(SQLC_VERSION)/sqlc
GOOSE                 := $(TOOLS_DIR)/goose-$(GOOSE_VERSION)/goose
GOLANGCI_LINT         := $(TOOLS_DIR)/golangci-lint-$(GOLANGCI_LINT_VERSION)/golangci-lint
GITLEAKS              := $(TOOLS_DIR)/gitleaks-$(GITLEAKS_VERSION)/gitleaks

$(BUF):                   TOOL_PKG := github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)
$(PROTOC_GEN_GO):         TOOL_PKG := google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)
$(PROTOC_GEN_CONNECT_GO): TOOL_PKG := connectrpc.com/connect/cmd/protoc-gen-connect-go@$(PROTOC_GEN_CONNECT_GO_VERSION)
$(SQLC):                  TOOL_PKG := github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)
$(GOOSE):                 TOOL_PKG := github.com/pressly/goose/v3/cmd/goose@$(GOOSE_VERSION)
$(GOLANGCI_LINT):         TOOL_PKG := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
$(GITLEAKS):              TOOL_PKG := github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)

TOOLS := $(BUF) $(PROTOC_GEN_GO) $(PROTOC_GEN_CONNECT_GO) $(SQLC) $(GOOSE) \
	$(GOLANGCI_LINT) $(GITLEAKS)

$(TOOLS):
	@echo "installing $(TOOL_PKG)"
	@GOBIN="$(@D)" $(GO) install $(TOOL_PKG)
