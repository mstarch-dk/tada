# Targets with a "## description" comment are listed by `make help`.

GO      ?= go
BIN_DIR := bin
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X main.version=$(VERSION)

# The role for migrations on the local database (dev/compose); override to target another one.
MIGRATE_DATABASE_URL ?= postgres://tada_migrator:tada-migrator@localhost:5432/tada?sslmode=disable

.DEFAULT_GOAL := help

include tools.mk

.PHONY: bugfix-test kill-test dev-snapshot help check check-plan check-times e2e-full doctor disk-clean disk-timer dev-up dev-obs-up dev-obs-smoke dev-down dev-reset dev-seed dev-seed-check dev-protected-paths dev-logs dev-sample dev-app-up dev-auth-up github-login-test app-up-locked dev-e2e dev-e2e-locked kind-up kind-down kind-stop kind-test kind-policies kind-sandbox-test kind-gvisor-test kind-snapshots kind-deps kind-deps-check kind-app kind-e2e kind-e2e-locked kind-dev kind-dev-down tools web-build web-test web-dev generate generate-check lint lint-proto helm-lint sbom scan scan-test updates supply-chain supply-chain-due secrets build test diagrams-check docs-site limits limits-check fixtures-check baseline-test mirror-test sandbox-test environment environment-test gates-test migrations-test gateway-test mcp-test auth-test runcontrol-test failures-test scoreboard-test backlog-test audit-test recorded-data-test overview-test artifacts-test release-check agentrun-test promotion-test definitions-test protection-test protection-check github-contract-test github-product-test credentials-test pilot-test pilot-tool backlog-map codeowners vet fmt tidy adr clean \
	migrate-up migrate-down migrate-status migrate-new

help: ## List the documented targets
	@grep -hE '^[a-zA-Z0-9_.-]+:.*## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*## "} {printf "  %-16s %s\n", $$1, $$2}'

doctor: ## Check that this machine can run the local stack
	@$(GO) run ./dev/doctor

disk-clean: ## Bring the build caches of Go and Docker under their limits and delete old images of tada; DRY=1 only shows what would go
	@DRY="$(DRY)" $(GO) run ./dev/disk clean

disk-timer: ## Do disk-clean every hour on this machine, with a systemd timer of your user; REMOVE=1 takes it away
	@REMOVE="$(REMOVE)" $(GO) run ./dev/disk timer

# dev-up starts the core profile; the other targets act on every profile, so
# they also cover optional services that were started by hand.
COMPOSE = docker compose -f dev/compose/compose.yaml

# All worktrees share one compose stack and one cluster. A target that changes
# them waits until no other worktree does.
COMPOSE_LOCK = dev/lock.sh compose
KIND_LOCK = dev/lock.sh kind
# For suites: a cluster that was stopped is stopped again after them.
KIND_AWAKE = dev/kind/awake.sh
# Only a few suites on throwaway containers run at the same time on this machine.
# The scripts dev/*/with-*.sh do this themselves.
SUITE_LOCK = dev/lock.sh suite

dev-up: ## Start the local stack and wait until it is healthy
	@dev/temporal-certs.sh
	@$(COMPOSE_LOCK) $(COMPOSE) --profile core up --detach --wait --wait-timeout 180
	@echo
	@echo 'Forgejo staging     http://localhost:3000'
	@echo 'Forgejo (GitHub)    http://localhost:3001'
	@echo 'Temporal UI         http://localhost:8233'
	@echo 'MinIO console       http://localhost:9001'

dev-obs-up: dev-up ## Start the local stack with telemetry: OTel Collector, Tempo, Prometheus, Loki, Grafana
	@$(COMPOSE_LOCK) $(COMPOSE) --profile obs up --detach --wait --wait-timeout 180
	@echo
	@echo 'Grafana             http://localhost:3002'
	@echo 'OTLP                localhost:4317 (gRPC), http://localhost:4318 (HTTP)'

dev-obs-smoke: ## Send a trace, a metric and a log line through the collector and find them in Grafana
	@dev/obs/smoke.sh

dev-down: ## Stop the local stack and keep its data
	@$(COMPOSE_LOCK) $(COMPOSE) --profile '*' down --remove-orphans

dev-reset: ## Stop the local stack and delete its data (asks first)
	@printf 'This deletes all data in the local stack: databases, Forgejo repositories and MinIO objects.\nContinue? [y/N] '; \
		read -r answer || answer=; \
		case "$$answer" in [yY]|[yY][eE][sS]) ;; *) echo 'Nothing deleted.'; exit 1;; esac
	@$(COMPOSE_LOCK) $(COMPOSE) --profile '*' down --volumes --remove-orphans

dev-seed: ## Give both Forgejos their users, tokens, repositories and webhooks
	@dev/seed/seed.sh

dev-seed-check: ## Check that both Forgejos are in the freshly seeded state
	@dev/seed/check.sh

dev-protected-paths: ## Show that an agent's token cannot change a protected path, on the seeded Forgejos
	@dev/seed/protected-paths-test.sh

dev-logs: ## Follow the logs of the local stack, or one service: make dev-logs SERVICE=temporal
	@$(COMPOSE) --profile '*' logs --follow --tail 100 $(SERVICE)

dev-sample: ## Run the sample service in compose with hot reload, until Ctrl-C
	@$(COMPOSE) --profile sample up --build sample

dev-app-up: ## Start tada's own services too, with hot reload; seeds and migrates first
	@$(COMPOSE_LOCK) $(MAKE) --no-print-directory app-up-locked

app-up-locked: dev-up web-build
	@$(MAKE) --no-print-directory dev-seed migrate-up
	@dev/seed/repositories.sh
	@dev/run-token-keys.sh
	@$(COMPOSE) --env-file dev/.env.forgejo --profile core --profile app up --build --detach --wait --wait-timeout 600

check: ## Before a push: the quick checks, then the slow ones that this branch requires; WITH="a,b" or WITH=all adds recommended ones
	$(if $(STEP)$(QUICK),$(error STEP and QUICK run a part of pilot-test, which must not count as passed: unset them for make check))
	@$(MAKE) --no-print-directory test generate-check lint helm-lint supply-chain-due secrets limits-check
	@if git diff --name-only -z --diff-filter=d "$$(git merge-base origin/main HEAD)" -- '*.md' | xargs -0 -r grep -l '^```mermaid' | grep -q .; then \
		$(MAKE) --no-print-directory diagrams-check; fi
	@WITH="$(WITH)" GO="$(GO)" $(GO) run ./dev/affected run

check-plan: ## Show which slow checks this branch requires or recommends, and why
	@WITH="$(WITH)" GO="$(GO)" $(GO) run ./dev/affected plan

check-times: ## Show how long the checks took, by Backlog task, by check and by test; TASK=21.7 or SINCE=2026-12-20 for a part
	@TASK="$(TASK)" SINCE="$(SINCE)" $(GO) run ./dev/checktimes report

e2e-full: ## Run both end-to-end suites completely and record it, for the daily reminder of make check
	@GO="$(GO)" $(GO) run ./dev/affected full

# TESTS=no or PROTECTED_PATHS=no leaves out that part of a suite, for make check.
dev-e2e: ## Run the end-to-end test against compose; starts what is not running
	@$(COMPOSE_LOCK) $(MAKE) --no-print-directory dev-e2e-locked

dev-auth-up: ## Start Dex with fixed users, to log in as with GitHub; see docs/dev-setup.md
	@$(COMPOSE_LOCK) $(COMPOSE) --profile auth up --detach --wait dex

dev-e2e-locked: app-up-locked dev-auth-up
	$(if $(filter no,$(TESTS)),,@$(COMPOSE) --profile obs up --detach --wait --wait-timeout 180)
	$(if $(filter no,$(TESTS)),,@$(MAKE) --no-print-directory dev-snapshot)
	$(if $(filter no,$(TESTS)),,@dev/e2e/run.sh)
	$(if $(filter no,$(PROTECTED_PATHS)),,@dev/seed/protected-paths-test.sh)

KIND_ENV = KIND="$(KIND)" HELM="$(HELM)" KUBECTL="$(KUBECTL)"

kind-up: $(KIND) $(HELM) $(KUBECTL) ## Create the local Kubernetes cluster with Cilium and an image registry
	@$(KIND_ENV) $(KIND_LOCK) dev/kind/up.sh

kind-down: $(KIND) ## Delete the cluster and its registry
	@$(KIND_ENV) $(KIND_LOCK) dev/kind/down.sh

kind-stop: $(KIND) ## Stop the cluster and keep its data; the targets that need it start it again
	@$(KIND_ENV) $(KIND_LOCK) dev/kind/stop.sh

kind-snapshots: $(KIND) $(KUBECTL) ## Start the job that publishes the snapshots of environments in the cluster now, and wait for it
	@$(KIND_ENV) $(KIND_LOCK) dev/kind/snapshots.sh

kind-policies: $(KIND) $(KUBECTL) ## Check what a sandbox and each service can reach in the cluster, and that the nodes encrypt it
	@$(KIND_ENV) $(KIND_LOCK) $(KIND_AWAKE) sh -c 'dev/kind/policies-test.sh && dev/kind/encryption-test.sh'

kind-test: $(KIND) $(KUBECTL) ## Check that the cluster enforces an egress NetworkPolicy
	@$(KIND_ENV) $(KIND_AWAKE) dev/kind/netpol-test.sh

kind-sandbox-test: $(KIND) $(HELM) $(KUBECTL) ## Test the Kubernetes sandboxes in the cluster, in throwaway namespaces
	@$(KIND_ENV) GO="$(GO)" $(KIND_AWAKE) dev/kind/sandbox-test.sh $(if $(RUN),-run "$(RUN)")

kind-gvisor-test: $(KIND) $(HELM) $(KUBECTL) $(GOOSE) ## The same, and a run of OpenHands, under gVisor in a cluster of its own that is deleted afterwards; needs gVisor in /opt/gvisor
	@$(KIND_ENV) GO="$(GO)" GOOSE="$(GOOSE)" dev/kind/gvisor.sh $(if $(RUN),-run "$(RUN)")

kind-deps: $(KIND) $(HELM) $(KUBECTL) ## Install the backing services in the cluster and wait until they are ready
	@$(KIND_ENV) $(KIND_LOCK) dev/kind/deps.sh

kind-deps-check: $(KIND) $(KUBECTL) ## Check that a pod can use every backing service in the cluster
	@$(KIND_ENV) $(KIND_AWAKE) dev/kind/deps-check.sh

kind-app: $(KIND) $(HELM) $(KUBECTL) $(GOOSE) ## Build tada's own services and install them in the cluster; updates the backing services, seeds and migrates first
	@$(KIND_ENV) GOOSE="$(GOOSE)" $(KIND_LOCK) dev/kind/app.sh

kind-e2e: $(KIND) $(KUBECTL) ## Run the end-to-end test against the cluster
	@$(KIND_ENV) $(KIND_LOCK) $(KIND_AWAKE) $(MAKE) --no-print-directory kind-e2e-locked

kind-e2e-locked: kind-app
	$(if $(filter no,$(TESTS)),,@$(KIND_ENV) dev/kind/policies-test.sh)
	$(if $(filter no,$(TESTS)),,@$(KIND_ENV) dev/kind/encryption-test.sh)
	@$(KIND_ENV) TESTS="$(TESTS)" PROTECTED_PATHS="$(PROTECTED_PATHS)" dev/kind/e2e.sh

kind-dev: $(KIND) $(KUBECTL) $(TILT) ## Run the services in the cluster and update them after every edit, until Ctrl-C
	@$(KIND_ENV) TILT="$(TILT)" dev/kind/dev.sh up

kind-dev-down: $(KIND) $(KUBECTL) $(TILT) ## Delete what kind-dev deployed
	@$(KIND_ENV) TILT="$(TILT)" dev/kind/dev.sh down

tools: $(TOOLS) ## Install the pinned tools from tools.mk

# The packages of web/, exactly as in its lock file. Nobody needs Node: npm runs
# in the pinned image, see web/README.md.
WEB_PACKAGES := web/node_modules/.package-lock.json

generate: $(BUF) $(PROTOC_GEN_GO) $(PROTOC_GEN_CONNECT_GO) $(SQLC) $(GOOSE) $(WEB_PACKAGES) ## Regenerate internal/gen, web/src/gen and the schema diagram from proto/ and db/
	PATH="$(dir $(PROTOC_GEN_GO)):$(dir $(PROTOC_GEN_CONNECT_GO)):$$PATH" $(BUF) generate
	PATH="$(dir $(PROTOC_GEN_GO)):$(dir $(PROTOC_GEN_CONNECT_GO)):$$PATH" $(BUF) generate --template buf.gen.agentgateway.yaml
	rm -rf internal/gen/db
	$(SQLC) generate
	dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) run ./dev/schema'

GENERATED := internal/gen web/src/gen docs/architecture/schema.md

# git status also catches new files, which git diff does not show.
generate-check: generate ## Fail if a generated file differs from what is committed
	@if [ -n "$$(git status --porcelain -- $(GENERATED))" ]; then \
		git status --short -- $(GENERATED); \
		git --no-pager diff HEAD -- $(GENERATED); \
		echo 'generated files are out of date: run "make generate" and commit the result' >&2; \
		exit 1; \
	fi

lint: $(GOLANGCI_LINT) ## Lint and check formatting of the Go code
	$(GOLANGCI_LINT) run ./...

secrets: $(GITLEAKS) ## Scan the git history for committed secrets
	$(GITLEAKS) git --redact --verbose --no-banner .

lint-proto: $(BUF) ## Lint the protobuf definitions
	$(BUF) lint

helm-lint: $(HELM) ## Lint the Helm charts with the values of every environment
	@HELM="$(HELM)" deploy/helm/lint.sh

# What these do, when to run them and who acts: docs/supply-chain.md
SUPPLY_CHAIN = CRANE="$(CRANE)" GOVULNCHECK="$(GOVULNCHECK)" SYFT="$(SYFT)" GRYPE="$(GRYPE)" $(GO)

sbom: $(SYFT) ## Write an SBOM for each image that runs on the pilot to sbom/
	@$(SUPPLY_CHAIN) run ./dev/supplychain sbom

scan: $(GOVULNCHECK) $(SYFT) $(GRYPE) ## Look for known vulnerabilities in the modules and the images of the pilot
	@$(SUPPLY_CHAIN) run ./dev/supplychain scan

scan-test: $(GOVULNCHECK) $(SYFT) $(GRYPE) ## Show that the scan finds a seeded vulnerable dependency
	@$(SUPPLY_CHAIN) test -tags scan -count=1 -v -run TestSeeded ./dev/supplychain

updates: $(CRANE) ## Propose newer images, modules, tools and actions; APPLY=1 writes the small ones
	@$(SUPPLY_CHAIN) run ./dev/supplychain updates $(if $(APPLY),apply)

supply-chain: $(CRANE) $(GOVULNCHECK) $(SYFT) $(GRYPE) ## The weekly round: scan, propose updates and record the date
	@$(SUPPLY_CHAIN) run ./dev/supplychain round

supply-chain-due: ## Fail if the last weekly round was more than 14 days ago
	@$(GO) run ./dev/supplychain due

$(WEB_PACKAGES): web/package-lock.json web/package.json web/.npmrc
	web/node.sh npm ci
	@touch $@

web-build: $(WEB_PACKAGES) ## Build the pages of web/ into web/dist, for api on this machine
	web/node.sh npm run build

web-test: $(WEB_PACKAGES) ## Check the types of web/ and run its tests, also with hostile text of an agent
	web/node.sh npm test

web-dev: $(WEB_PACKAGES) ## Show the pages of web/ on http://localhost:5173 with every edit, with the api of the local stack, until Ctrl-C
	@NETWORK=host web/node.sh npx vite --host 127.0.0.1

build: ## Build every binary in cmd/ into bin/
	@mkdir -p $(BIN_DIR)
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN_DIR)/ ./cmd/...

test: ## Run unit tests
	$(GO) test ./...

backlog-map: ## Draw the backlog and the progress of the plan as an SVG in dist/; needs Docker
	@$(GO) run ./dev/backlogmap

docs-site: ## Write the documentation as a site into dist/docs, to open from disk; the first time needs Docker for the diagrams
	@$(GO) run ./dev/docs

limits: ## Write docs/limits/README.md, the map of all limits, from limits.yaml, and check it against the code
	@$(GO) run ./dev/limits write

limits-check: ## Name what looks like a limit in the code and is not in docs/limits/limits.yaml; only a remark
	@$(GO) run ./dev/limits check

diagrams-check: ## Render the Mermaid diagrams in docs/; OUT=directory keeps the images
	@dev/diagrams-check.sh "$(OUT)"

fixtures-check: $(GOLANGCI_LINT) ## Check that the fixture repositories behave as documented
	@GOLANGCI_LINT="$(GOLANGCI_LINT)" dev/fixtures/verify.sh

baseline-test: ## Test the isolation of the baseline runner, with a fake model
	$(SUITE_LOCK) $(GO) test -tags baseline -count=1 -v ./dev/baseline

mirror-test: ## Test the package mirror with throwaway containers; needs the internet
	@$(SUITE_LOCK) dev/mirror/test.sh

sandbox-test: ## Test the Docker sandboxes with throwaway containers; SSH=1 uses another daemon over SSH
	@$(SUITE_LOCK) dev/sandbox/test.sh $(if $(SSH),--ssh)

environment: $(GITLEAKS) ## Build the environment of a repository and write its report: make environment NAME=go-stockroom
	@test -n "$(NAME)" || { echo 'usage: make environment NAME=go-stockroom' >&2; exit 2; }
	dev/environment/with-mirror.sh sh -c '$(GO) run ./cmd/env-builder report -fixtures "$$FIXTURES" -gitleaks "$(GITLEAKS)" -out "docs/readiness/$(NAME).md" "$(NAME)"'

environment-test: $(GITLEAKS) $(GOOSE) ## Test snapshots, read-only caches and readiness reports on the fixtures, and an agent in a snapshot
	GITLEAKS="$(GITLEAKS)" dev/environment/with-mirror.sh $(GO) test -tags environment -count=1 -timeout 30m -v ./internal/environment
	dev/environment/with-mirror.sh dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags agentrun -count=1 -v -timeout 20m -run "^TestEnvironment$$" ./dev/agentrun'

gates-test: $(GOOSE) ## Test the gates on the fixtures, also with changes that try to cheat, in two parts at once
	$(if $(RUN),,$(GO) run ./dev/parts 2 $@ gates "" ./internal/gates) \
		dev/environment/with-mirror.sh dev/environment/with-minio.sh dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags gates -count=1 -timeout 45m -v -run "$${TEST_RUN-$(RUN)}" ./internal/gates'

migrations-test: $(GOOSE) ## Test the migrations, up and down, on a throwaway Postgres
	GOOSE="$(GOOSE)" dev/schema/with-postgres.sh $(GO) test -tags migrations -count=1 -v ./dev/schema

credentials-test: $(GOOSE) ## Test that the credentials of a run end with it, on a throwaway Forgejo
	dev/staging/with-forgejos.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags credentials -count=1 -v ./internal/runcreds'

bugfix-test: $(GOOSE) ## Lead runs to their end with fake agents in sandboxes, on a throwaway stack; in three parts at once; RUN=TestStart for one test; without kill-test
	$(if $(RUN),,$(GO) run ./dev/parts 3 $@ bugfix,devauth "^TestKill" ./cmd/orchestrator-worker) \
		dev/bugfix/with-stack.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags bugfix,devauth -count=1 -v -timeout 60m -run "$${TEST_RUN-$(RUN)}" -skip "^TestKill" ./cmd/orchestrator-worker'

kill-test: $(GOOSE) ## By hand, after a change of how a run recovers: kill the worker during and after each step; RUN=TestKill/Commit for one step
	dev/bugfix/with-stack.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags bugfix,devauth -count=1 -v -timeout 60m -run "$(or $(RUN),^TestKill)" ./cmd/orchestrator-worker'

promotion-test: $(GOOSE) ## Test the way from the branch of a run to the product, on throwaway Forgejos; RUN=TestStops for one test
	STACK_SERVICES=minio dev/staging/with-forgejos.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags promotion,devauth -count=1 -v -timeout 20m -run "$(RUN)" ./internal/promotion'

definitions-test: $(GOOSE) ## Test that only a signed and merged version of the definitions gets into Postgres, on a throwaway Forgejo
	dev/staging/with-forgejos.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags definitions -count=1 -v ./internal/platformconfig'

protection-test: ## Test that a changed rule on staging is noticed and can be set again, on a throwaway Forgejo
	dev/staging/with-forgejos.sh $(GO) test -tags protection -count=1 -v -run '^Test(Forgejo|Definitions)$$' ./internal/protection

protection-check: ## Compare the rules on GitHub with the list of protected paths, with your GitHub login
	@GITHUB_TOKEN=$$(gh auth token) $(GO) run ./cmd/protection check

github-contract-test: ## By hand: show on a test repository at GitHub that tada's app can promote and nothing else (docs/runbooks/github-app.md)
	$(GO) test -tags githubcontract -count=1 -v -timeout 15m -run TestGitHubContract ./internal/promotion

github-product-test: ## By hand, after a change of the app or the rules: show on a product that tada's app cannot merge, push to main or add a workflow; PRODUCT=market-radar
	$(GO) test -tags githubcontract -count=1 -v -timeout 5m -run TestGitHubProduct ./internal/promotion

dev-snapshot: ## Build the environments of the fixtures for sandboxes on this machine, with the agent in them; NAMES="..." for others
	@dev/environment/snapshot.sh $(or $(NAMES),go-stockroom)

eval: ## Measure a reviewer on a suite of patches with known faults, on the running stack: make eval ARGS="run -reviewer gates evals/stockroom"
	@$(COMPOSE_LOCK) dev/evals/run.sh $(ARGS)

gateway-test: $(GOOSE) ## Test model-gateway with a throwaway Postgres and stand-ins for the providers
	dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags postgres -count=1 -race ./internal/modelgateway'

mcp-test: $(GOOSE) ## Test who can use which tool, and hostile MCP servers, with the real agentgateway and a throwaway Postgres
	dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags mcp -count=1 -race $(if $(RUN),-run "$(RUN)") ./internal/mcpgateway'

auth-test: $(GOOSE) ## Test sessions, roles, the tokens of assistants and the rules on approvals, on a throwaway Postgres
	dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags postgres,devauth -count=1 -race $(if $(RUN),-run "$(RUN)") ./internal/auth'

runcontrol-test: $(GOOSE) ## Test the limits, stops and pauses of runs, with many workers at the same time, on a throwaway Postgres
	dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags postgres -count=1 -race ./internal/runcontrol'

failures-test: $(GOOSE) ## Test the classes of failed runs: the rules, the question to a model, the word of a person and the counts, on a throwaway Postgres
	dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags postgres -count=1 -race $(if $(RUN),-run "$(RUN)") ./internal/failures && $(GO) test -tags postgres -count=1 -race -run "$(or $(RUN),^TestFailures)" ./cmd/tada'

planning-test: $(GOOSE) ## Test the questions to a model for acceptance criteria: who may ask, what it costs, and that nothing in the backlog changes, on a throwaway Postgres
	dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags postgres -count=1 -race $(if $(RUN),-run "$(RUN)") ./internal/planning'

scoreboard-test: $(GOOSE) ## Test which work counts for which model, and the command that shows it, on made-up runs in a throwaway Postgres
	dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags postgres -count=1 -race $(if $(RUN),-run "$(RUN)") ./internal/scoreboard && $(GO) test -tags postgres -count=1 -race -run "$(or $(RUN),^TestScoreboard)" ./cmd/tada'

backlog-test: $(GOOSE) ## Test the rules, the API and the commands of the shared backlog, with callers at the same time, the import from Backlog.md, and the start of released items, on a throwaway Postgres
	dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags postgres -count=1 -race $(if $(RUN),-run "$(RUN)") ./internal/backlog ./internal/backlogimport ./cmd/tada && $(GO) test -tags postgres -count=1 -race -run "$(or $(RUN),^TestModels|^TestReleased|^TestWaiting|^TestPlannerRun|^TestReworkRun|^TestStartMode|^TestSteer)" ./internal/pipeline'

audit-test: $(GOOSE) ## Test the copy of the audit log and that nobody can change it, on a throwaway Postgres and MinIO
	dev/environment/with-minio.sh dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags auditlog -count=1 -race ./internal/auditlog'

recorded-data-test: $(GOOSE) ## Test who may read transcripts and that expired data is deleted, on a throwaway Postgres and MinIO
	dev/environment/with-minio.sh dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags recordeddata,devauth -count=1 -race ./internal/recordeddata'

overview-test: $(GOOSE) ## Test the lists of work items and runs, and the evidence of gates, on a throwaway Postgres and object storage
	dev/environment/with-minio.sh dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags overview -count=1 -race ./internal/overview'

artifacts-test: $(GOOSE) ## Test that a step reads only its own inputs, and that artifacts never change, on a throwaway Postgres and MinIO
	dev/environment/with-minio.sh dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags artifacts -count=1 -race ./internal/artifact'

# It waits for a person, so it does not take a place from the test suites.
github-login-test: $(GOOSE) ## Log in with your GitHub account, on a throwaway database; see dev/auth/README.md
	@TADA_LOCKS=suite dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && dev/auth/github-login.sh'

release-check: ## Build the image as for a release and check that it has no development login; IMAGE=name checks another
	@image="$(IMAGE)"; deploy/release-check.sh "$${image:-$$(docker build --quiet --file deploy/Dockerfile .)}"

agentrun-test: $(GOOSE) ## Test an agent run in the modes fake, record and replay, without internet; needs about 3 GB of images
	$(SUITE_LOCK) dev/schema/with-postgres.sh sh -c '$(MAKE) --no-print-directory migrate-up && $(GO) test -tags agentrun -count=1 -v -timeout 20m $(if $(RUN),-run "$(RUN)") ./dev/agentrun'

pilot-test: $(SOPS) $(AGE_KEYGEN) ## Rehearse the set-up of the pilot's two servers in containers; STEP=a,b runs steps again on the servers of a run that failed; QUICK=1 checks only Terraform and alerts
	@deploy/pilot/test/run.sh "$(or $(STEP),$(if $(QUICK),quick))"

# For deploy/pilot/pilot: make pilot-tool TOOL=SOPS prints where the tool is.
pilot-tool: $($(TOOL))
	@echo $($(TOOL))

codeowners: ## Write .github/CODEOWNERS from definitions/protected-paths
	$(GO) test ./definitions/protected-paths -run TestCodeowners -update

vet: ## Run go vet
	$(GO) vet ./...

fmt: ## Format Go code
	$(GO) fmt ./...

tidy: ## Tidy go.mod and go.sum
	$(GO) mod tidy

MIGRATE = GOOSE_DRIVER=postgres GOOSE_DBSTRING="$(MIGRATE_DATABASE_URL)" GOOSE_MIGRATION_DIR=db/migrations $(GOOSE)

migrate-up: $(GOOSE) ## Apply all pending migrations to MIGRATE_DATABASE_URL
	@$(MIGRATE) up

migrate-down: $(GOOSE) ## Roll back the latest migration on MIGRATE_DATABASE_URL
	@$(MIGRATE) down

migrate-status: $(GOOSE) ## Show which migrations are applied to MIGRATE_DATABASE_URL
	@$(MIGRATE) status

migrate-new: $(GOOSE) ## Create the next migration: make migrate-new NEW=add_runs
	@test -n "$(NEW)" || { echo 'usage: make migrate-new NEW=add_runs' >&2; exit 2; }
	@$(MIGRATE) -s create "$(NEW)" sql

adr: ## Create the next ADR: make adr NEW="title"
	@./dev/new-adr.sh "$$NEW"

clean: ## Remove build output
	rm -rf $(BIN_DIR)
