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
KIND_VERSION                  := v0.33.0
HELM_VERSION                  := v4.3.3
# Same version as the node image in dev/kind/cluster.yaml.
KUBECTL_VERSION               := v1.36.4
TILT_VERSION                  := v0.38.0
# The supply chain checks, see docs/supply-chain.md.
CRANE_VERSION                 := v0.22.1
GOVULNCHECK_VERSION           := v1.11.0
SYFT_VERSION                  := v1.58.0
GRYPE_VERSION                 := v0.124.0
# The secrets of the pilot, see deploy/pilot/. Keep SOPS equal to
# deploy/pilot/common/versions.env.
SOPS_VERSION                  := v3.13.3
AGE_VERSION                   := v1.4.0

# All worktrees use the .tools/ of the main checkout, so that a new one does not
# build every tool again. Without git, or with an older one, it is here.
GIT_COMMON_DIR := $(shell git rev-parse --path-format=absolute --git-common-dir 2>/dev/null)
TOOLS_DIR := $(if $(filter %/.git,$(GIT_COMMON_DIR)),$(patsubst %/.git,%,$(GIT_COMMON_DIR)),$(CURDIR))/.tools

BUF                   := $(TOOLS_DIR)/buf-$(BUF_VERSION)/buf
PROTOC_GEN_GO         := $(TOOLS_DIR)/protoc-gen-go-$(PROTOC_GEN_GO_VERSION)/protoc-gen-go
PROTOC_GEN_CONNECT_GO := $(TOOLS_DIR)/protoc-gen-connect-go-$(PROTOC_GEN_CONNECT_GO_VERSION)/protoc-gen-connect-go
SQLC                  := $(TOOLS_DIR)/sqlc-$(SQLC_VERSION)/sqlc
GOOSE                 := $(TOOLS_DIR)/goose-$(GOOSE_VERSION)/goose
GOLANGCI_LINT         := $(TOOLS_DIR)/golangci-lint-$(GOLANGCI_LINT_VERSION)/golangci-lint
GITLEAKS              := $(TOOLS_DIR)/gitleaks-$(GITLEAKS_VERSION)/gitleaks
KIND                  := $(TOOLS_DIR)/kind-$(KIND_VERSION)/kind
HELM                  := $(TOOLS_DIR)/helm-$(HELM_VERSION)/helm
KUBECTL               := $(TOOLS_DIR)/kubectl-$(KUBECTL_VERSION)/kubectl
TILT                  := $(TOOLS_DIR)/tilt-$(TILT_VERSION)/tilt
CRANE                 := $(TOOLS_DIR)/crane-$(CRANE_VERSION)/crane
GOVULNCHECK           := $(TOOLS_DIR)/govulncheck-$(GOVULNCHECK_VERSION)/govulncheck
SYFT                  := $(TOOLS_DIR)/syft-$(SYFT_VERSION)/syft
GRYPE                 := $(TOOLS_DIR)/grype-$(GRYPE_VERSION)/grype
SOPS                  := $(TOOLS_DIR)/sops-$(SOPS_VERSION)/sops
AGE_KEYGEN            := $(TOOLS_DIR)/age-$(AGE_VERSION)/age-keygen

$(BUF):                   TOOL_PKG := github.com/bufbuild/buf/cmd/buf@$(BUF_VERSION)
$(PROTOC_GEN_GO):         TOOL_PKG := google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VERSION)
$(PROTOC_GEN_CONNECT_GO): TOOL_PKG := connectrpc.com/connect/cmd/protoc-gen-connect-go@$(PROTOC_GEN_CONNECT_GO_VERSION)
$(SQLC):                  TOOL_PKG := github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)
$(GOOSE):                 TOOL_PKG := github.com/pressly/goose/v3/cmd/goose@$(GOOSE_VERSION)
$(GOLANGCI_LINT):         TOOL_PKG := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
$(GITLEAKS):              TOOL_PKG := github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION)
$(KIND):                  TOOL_PKG := sigs.k8s.io/kind@$(KIND_VERSION)
$(HELM):                  TOOL_PKG := helm.sh/helm/v4/cmd/helm@$(HELM_VERSION)
$(CRANE):                 TOOL_PKG := github.com/google/go-containerregistry/cmd/crane@$(CRANE_VERSION)
$(GOVULNCHECK):           TOOL_PKG := golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)
$(SYFT):                  TOOL_PKG := github.com/anchore/syft/cmd/syft@$(SYFT_VERSION)
$(GRYPE):                 TOOL_PKG := github.com/anchore/grype/cmd/grype@$(GRYPE_VERSION)
$(SOPS):                  TOOL_PKG := github.com/getsops/sops/v3/cmd/sops@$(SOPS_VERSION)
$(AGE_KEYGEN):            TOOL_PKG := filippo.io/age/cmd/age-keygen@$(AGE_VERSION)

GO_TOOLS := $(BUF) $(PROTOC_GEN_GO) $(PROTOC_GEN_CONNECT_GO) $(SQLC) $(GOOSE) \
	$(GOLANGCI_LINT) $(GITLEAKS) $(KIND) $(HELM) $(CRANE) $(GOVULNCHECK) $(SYFT) $(GRYPE) $(SOPS) $(AGE_KEYGEN)
TOOLS := $(GO_TOOLS) $(KUBECTL) $(TILT)

$(GO_TOOLS):
	@echo "installing $(TOOL_PKG)"
	@GOBIN="$(@D)" $(GO) install $(TOOL_PKG)

# kubectl cannot be built with `go install`, so the release binary is downloaded
# and compared with the checksum published next to it (<url>.sha256).
KUBECTL_SHA256_linux_amd64  := 8b8f088da2dab964f853b38464033b1be15ede2839eca751482357c45abdd05a
KUBECTL_SHA256_linux_arm64  := 0ecf44450ee6063bf19dd166a103ee6df4a9034455c2abce626e6eea657d73fb
KUBECTL_SHA256_darwin_amd64 := 71a3aa7c2ee2c974d9fbb462cba0c5c04a4df2e8d85eee94714fd819ea3c4e63
KUBECTL_SHA256_darwin_arm64 := c9e4f713d6fee0043a3d835cca13077cda2bc0973840eb9779360df0b5bdfc69

$(KUBECTL):
	@echo "installing kubectl $(KUBECTL_VERSION)"
	@mkdir -p "$(@D)"
	@set -e; os=$$($(GO) env GOHOSTOS); arch=$$($(GO) env GOHOSTARCH); \
		case "$${os}_$${arch}" in \
			linux_amd64) want=$(KUBECTL_SHA256_linux_amd64);; \
			linux_arm64) want=$(KUBECTL_SHA256_linux_arm64);; \
			darwin_amd64) want=$(KUBECTL_SHA256_darwin_amd64);; \
			darwin_arm64) want=$(KUBECTL_SHA256_darwin_arm64);; \
			*) echo "no kubectl checksum for $$os/$$arch in tools.mk" >&2; exit 1;; \
		esac; \
		curl --silent --show-error --fail --location --output "$@.part" \
			"https://dl.k8s.io/release/$(KUBECTL_VERSION)/bin/$$os/$$arch/kubectl"; \
		got=$$(openssl dgst -sha256 -r "$@.part" | cut -d ' ' -f 1); \
		[ "$$got" = "$$want" ] || { rm -f "$@.part"; echo "kubectl: checksum is $$got, want $$want" >&2; exit 1; }; \
		chmod +x "$@.part"; mv "$@.part" "$@"

# Tilt cannot be built with `go install` either, because its go.mod has replace
# directives. The checksums come from checksums.txt of the release.
TILT_SHA256_linux_amd64  := 678bb3fbe9fe4ce6a62f67fd7c560cdc661b324a72e82cfd57e2e9b20ff03261
TILT_SHA256_linux_arm64  := 73d77eb5f1a3e7677006c2e624c0373585840d306c4c0f84d5d054c174306952
TILT_SHA256_darwin_amd64 := e27349c32b302988245bf3ab75682566cd1cd51eaa6b2dd507220040e30be1ca
TILT_SHA256_darwin_arm64 := 593af4077e82f6bebdce0a4ab2aef6b809f1c4103993b6b0bd561b013be6b7e3

$(TILT):
	@echo "installing tilt $(TILT_VERSION)"
	@mkdir -p "$(@D)"
	@set -e; os=$$($(GO) env GOHOSTOS); arch=$$($(GO) env GOHOSTARCH); \
		case "$${os}_$${arch}" in \
			linux_amd64) name=linux.x86_64; want=$(TILT_SHA256_linux_amd64);; \
			linux_arm64) name=linux.arm64; want=$(TILT_SHA256_linux_arm64);; \
			darwin_amd64) name=mac.x86_64; want=$(TILT_SHA256_darwin_amd64);; \
			darwin_arm64) name=mac.arm64; want=$(TILT_SHA256_darwin_arm64);; \
			*) echo "no tilt checksum for $$os/$$arch in tools.mk" >&2; exit 1;; \
		esac; \
		curl --silent --show-error --fail --location --output "$@.tar.gz" \
			"https://github.com/tilt-dev/tilt/releases/download/$(TILT_VERSION)/tilt.$(TILT_VERSION:v%=%).$$name.tar.gz"; \
		got=$$(openssl dgst -sha256 -r "$@.tar.gz" | cut -d ' ' -f 1); \
		[ "$$got" = "$$want" ] || { echo "tilt: checksum is $$got, want $$want" >&2; exit 1; }; \
		tar -xzmf "$@.tar.gz" -C "$(@D)" tilt
