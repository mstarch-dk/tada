package main

import (
	"path"
	"slices"
	"strings"
)

// A check is a slow test with the files that can change its result. Change
// this list when a check reads other files, or when there is a new check; the
// unit tests find what is missing.
//
// A file in paths makes the check required: make check runs it. A file in
// broad only recommends it, and Claude decides from the meaning and risk of the
// change. Broad are shared files that most changes touch without changing what
// the check tests, such as go.mod or the Dockerfile of the services. A pinned
// file is required in broad too.
type check struct {
	name string
	run  []string // the arguments of make

	// packages and everything of tada that they import, without tests.
	packages []string
	// paths are files, directories with a slash at the end, or patterns for
	// path.Match. Tests in them count too, and Markdown only with its full name.
	paths []string
	// broad are files as in paths that only recommend the check. The Makefile
	// here stands for its lines outside every target: a changed target counts
	// for the checks whose target reaches it.
	broad []string
	// makes are targets of the Makefile that the scripts of the check start.
	makes []string
	// image: a changed line with the digest of an image counts too, when it
	// contains this.
	image string
	// also is a variant to run by hand, because it needs more than Docker.
	also string
	// e2e: runs also for a file that no rule knows.
	e2e bool
	// byHand: never required, only recommended, whatever changed.
	byHand bool
}

// The order is that of running: the quickest first.
//
// The throwaway suites name only what they are about, not what they happen to
// use, such as internal/gen/db. The end-to-end tests and the unit tests cover
// that.
var checks = []check{
	{
		// The types against the client from proto/, which is in web/ too.
		name: "web-test", run: []string{"web-test"},
		paths: []string{"web/"},
	},
	{
		name: "gateway-test", run: []string{"gateway-test"},
		paths: []string{"internal/modelgateway/", "internal/redact/", "db/queries/model_calls.sql", "db/queries/planning.sql", "db/migrations/*_planning_calls.sql"},
	},
	{
		name: "mcp-test", run: []string{"mcp-test"}, image: "agentgateway/agentgateway:",
		paths: []string{
			"internal/mcpgateway/", "deploy/agentgateway/", "dev/fakes/mcp/", "proto/agentgateway/", "db/queries/tools.sql", "db/migrations/*_tool_calls.sql",
			// TestBacklog: the tools with which agents read and write.
			"internal/backlogtools/", "internal/backlog/agent.go", "internal/backlog/note.go", "internal/backlog/propose.go", "internal/backlog/plan.go", "internal/backlog/rework*.go",
			"db/queries/backlog_agents.sql", "db/queries/plans.sql", "db/migrations/*_backlog_for_agents.sql", "db/migrations/*_closing_notes.sql", "db/migrations/*_notes_passed_on.sql", "db/migrations/*_rework_plans.sql",
			"internal/runtoken/", "internal/redact/", "internal/untrusted/",
		},
	},
	{
		name: "auth-test", run: []string{"auth-test"},
		paths: []string{"internal/auth/", "db/queries/auth.sql", "db/migrations/*_sessions.sql", "db/migrations/*_assistant_tokens*.sql"},
	},
	{
		name: "runcontrol-test", run: []string{"runcontrol-test"},
		paths: []string{"internal/runcontrol/", "db/queries/run_controls.sql", "db/queries/unattended.sql", "db/queries/row.sql", "db/migrations/*_unattended_work.sql", "db/migrations/*_without_approval.sql", "db/migrations/*_hard_minimum_of_a_product.sql", "db/migrations/*_modes.sql", "db/migrations/*_prepared_row.sql"},
	},
	{
		name: "failures-test", run: []string{"failures-test"},
		paths: []string{"internal/failures/", "db/queries/failures.sql", "db/migrations/*_failure_classes.sql", "cmd/tada/failure*.go", "internal/runcontrol/runcontrol.go"},
	},
	{
		name: "planning-test", run: []string{"planning-test"},
		paths: []string{"internal/planning/", "internal/askmodel/", "db/queries/planning.sql", "db/migrations/*_planning_calls.sql", "internal/runcontrol/runcontrol.go"},
	},
	{
		name: "scoreboard-test", run: []string{"scoreboard-test"},
		// The views of the classes, and what the reasons of a withdrawal are.
		paths: []string{"internal/scoreboard/", "db/queries/scoreboard.sql", "cmd/tada/scoreboard*.go", "db/migrations/*_failure_classes.sql", "db/migrations/*_take_a_run_over.sql", "internal/promotion/keeper.go"},
	},
	{
		// Its triggers and view are in the migration. It also runs the commands and
		// every line of the instructions.
		name: "backlog-test", run: []string{"backlog-test"},
		paths: []string{
			"internal/backlog/", "internal/backlogimport/", "cmd/tada/import*.go", "cmd/tada/item*.go", "cmd/tada/rework*.go", "cmd/tada/show*.go", "cmd/tada/agent-instructions.md",
			// The tools of assistants, and that they are refused the rest.
			"cmd/tada/mcp*.go", "cmd/tada/assistant.go", "cmd/tada/session.go", "internal/auth/assistants.go",
			"db/queries/backlog.sql", "db/queries/backlog_import.sql", "db/queries/item_pulls.sql", "db/queries/item_work.sql", "db/migrations/*_backlog.sql", "db/migrations/*_item_pulls.sql",
			"db/queries/backlog_agents.sql", "db/migrations/*_backlog_for_agents.sql", "db/migrations/*_closing_notes.sql", "db/migrations/*_notes_passed_on.sql",
			// Plans, their rounds, and how a run of them starts and ends.
			"db/queries/plans.sql", "db/migrations/*_rework_plans.sql", "internal/pipeline/planner*.go",
			// The release, and the start of what is released.
			"db/queries/release.sql", "db/queries/release_check.sql", "db/migrations/*_release_backlog.sql", "db/migrations/*_check_before_release.sql", "internal/pipeline/released*.go", "internal/pipeline/models*.go", "internal/pipeline/steer*.go", "internal/pipeline/pause*.go", "internal/pipeline/takeover*.go", "db/queries/run_waits.sql", "cmd/tada/takeover*.go", "db/queries/role_models.sql", "db/migrations/*_role_models.sql", "cmd/tada/models*.go", "internal/repositories/", "db/queries/repositories.sql", "cmd/tada/repositories*.go", "internal/runcontrol/", "db/queries/run_controls.sql",
			// Which items agents get where tada works without an approval.
			"db/queries/unattended.sql", "db/migrations/*_unattended_work.sql", "db/migrations/*_without_approval.sql", "db/migrations/*_hard_minimum_of_a_product.sql", "db/migrations/*_modes.sql",
		},
	},
	{
		name: "migrations-test", run: []string{"migrations-test"},
		paths: []string{
			"db/migrations/", "dev/schema/migrations_test.go", "dev/schema/rights_test.go", "dev/schema/with-postgres.sh", "dev/schema/database-urls.sh",
			// Each service has exactly the rights that its queries need.
			"db/queries/", "dev/schema/roles_test.go", "dev/schema/reach_test.go", "dev/schema/roles.env",
			"deploy/helm/tada-deps/charts/postgres/files/roles.sh", "dev/compose/init/postgres.sql",
		},
	},
	{
		name: "audit-test", run: []string{"audit-test"},
		paths: []string{
			"internal/auditlog/", "db/queries/audit.sql", "db/migrations/*_database_roles.sql", "dev/environment/with-minio.sh",
			"deploy/helm/tada-deps/charts/minio/files/buckets.sh",
		},
	},
	{
		name: "recorded-data-test", run: []string{"recorded-data-test"},
		paths: []string{
			"internal/recordeddata/", "db/queries/recorded_data.sql", "db/migrations/*_recorded_data.sql", "dev/environment/with-minio.sh",
			"deploy/helm/tada-deps/charts/minio/files/buckets.sh",
		},
	},
	{
		name: "overview-test", run: []string{"overview-test"},
		paths: []string{
			"internal/overview/", "db/queries/overview.sql", "dev/environment/with-minio.sh",
			"deploy/helm/tada-deps/charts/minio/files/buckets.sh",
		},
	},
	{
		name: "artifacts-test", run: []string{"artifacts-test"},
		// The tokens decide which run may read.
		paths: []string{
			"internal/artifact/", "db/queries/artifacts.sql", "db/migrations/*_typed_artifacts.sql", "internal/runtoken/", "internal/runcreds/runcreds.go",
			"dev/environment/with-minio.sh", "deploy/helm/tada-deps/charts/minio/files/buckets.sh",
		},
	},
	{
		name: "fixtures-check", run: []string{"fixtures-check"},
		paths: []string{"dev/fixtures/"},
	},
	{
		// TestLogin logs people in through Dex, wherever its image is pinned.
		name: "dev-e2e", run: []string{"dev-e2e", "PROTECTED_PATHS=no"}, e2e: true, image: "dexidp/dex:",
		packages: services,
		paths: []string{
			"dev/e2e/", "dev/compose/", "dev/live/", "dev/seed/", "dev/fakes/model/", "dev/fakes/agent/listens.json", "dev/fakes/mcp/", "deploy/agentgateway/",
			"dev/run-token-keys.sh", "dev/temporal-certs.sh", "dev/lock.sh", "dev/fixtures/build.sh", "dev/fixtures/go-stockroom/",
			"internal/sandbox/sandboxtest/", "cmd/tada/", "internal/evals/", "internal/review/", "dev/evals/", "evals/", "definitions/agents/reviewer.yaml", "definitions/prompts/reviewer.yaml",
			// TestPlan: the only runs of the planner and the reworker with OpenHands.
			"internal/backlog/plan.go", "internal/backlog/rework*.go", "definitions/agents/planner.yaml", "definitions/prompts/planner.yaml", "definitions/pipelines/planner.yaml",
			"definitions/agents/reworker.yaml", "definitions/prompts/reworker.yaml", "definitions/pipelines/rework.yaml",
			"dev/fixtures/seeded-defects/", "definitions/protected-paths/common.txt", "deploy/release-check.sh",
		},
		broad: []string{
			"Makefile", "go.mod", "go.sum", "db/migrations/",
			"deploy/Dockerfile", "deploy/Dockerfile.dockerignore", "deploy/temporal-certs.sh", "deploy/package-mirror/",
			// Compose uses these files of the chart.
			"deploy/helm/tada-deps/charts/temporal/files/", "deploy/helm/tada-deps/charts/minio/files/",
			"deploy/helm/tada-deps/charts/postgres/files/roles.sh",
			"dev/schema/database-urls.sh",
			// How the pages are built and found. What they show, web-test tests.
			"web/package-lock.json", "web/vite.config.ts", "web/index.html", "web/node.sh",
		},
	},
	{
		name: "protected paths on compose", run: []string{"dev-e2e", "TESTS=no"}, e2e: true,
		paths: append([]string{"dev/compose/compose.yaml"}, protectedPaths...),
	},
	{
		name: "kind-e2e", run: []string{"kind-e2e", "PROTECTED_PATHS=no"}, e2e: true,
		// Only what is about Kubernetes. The pilot runs on compose, so the owner
		// decided on 2026-12-28 that the cluster need not work all the time: what
		// else can break it only recommends the test, and make e2e-full at the end
		// of an epic finds the rest.
		paths: []string{
			"deploy/helm/", "dev/kind/", "deploy/pilot/test/sniff.py", "dev/e2e/snapshots_test.go",
			"internal/sandbox/kubernetes/", "cmd/sandbox-launcher/", "cmd/orchestrator-worker/provider.go",
			// env-builder publishes the snapshots there, from the toolchains and the agent.
			"internal/environment/registry.go", "internal/environment/publish.go", "internal/environment/source.go", "internal/environment/snapshot.go", "cmd/env-builder/",
		},
		broad: []string{
			// How the services start, are configured, and reach each other.
			"cmd/api/", "cmd/audit-copier/", "cmd/integrations/", "cmd/model-gateway/", "cmd/orchestrator-worker/",
			"deploy/agentgateway/", "deploy/release-check.sh", "deploy/temporal-certs.sh",
			"dev/seed/", "dev/run-token-keys.sh", "dev/fakes/mcp/", "dev/environment/",
			"dev/e2e/run.sh", "dev/e2e/flow_test.go", "dev/e2e/sandbox_test.go", "dev/e2e/tools_test.go",
			"Makefile", "deploy/Dockerfile", "deploy/Dockerfile.dockerignore", "deploy/package-mirror/", "db/migrations/",
			"dev/temporal-certs.sh", "dev/schema/database-urls.sh", "internal/temporalclient/", "images/",
		},
	},
	{
		name: "protected paths on kind", run: []string{"kind-e2e", "TESTS=no"}, e2e: true,
		paths: append([]string{"deploy/helm/tada-deps/charts/forgejo/", "deploy/helm/values-kind.yaml"}, protectedPaths...),
	},
	{
		name: "promotion-test", run: []string{"promotion-test"}, image: "forgejo/forgejo:",
		paths: append([]string{
			"internal/promotion/", "internal/producthost/", "internal/backlog/pull.go", "internal/backlog/note.go", "internal/gitclone/", "internal/auth/approval.go", "db/queries/promotion.sql", "db/queries/outcome.sql", "db/queries/item_pulls.sql", "db/queries/pull_followup.sql", "db/queries/run_controls.sql", "db/queries/unattended.sql", "db/queries/row.sql", "db/migrations/*_prepared_row.sql", "db/migrations/*_pull_follow_up.sql",
			"db/migrations/*_without_approval.sql", "db/migrations/*_hard_minimum_of_a_product.sql", "db/migrations/*_modes.sql", "db/migrations/*_promotion.sql", "db/migrations/*_outcomes.sql", "db/migrations/*_item_pulls.sql", "db/migrations/*_closing_notes.sql", "db/migrations/*_notes_passed_on.sql", "db/migrations/*_changes_side_by_side.sql", "db/migrations/*_what_a_change_had_to_show.sql", "docs/runbooks/changes-side-by-side.md", "dev/staging/", "deploy/helm/tada-deps/charts/minio/files/buckets.sh",
		}, protectedPaths...),
	},
	{
		name: "protection-test", run: []string{"protection-test"}, image: "forgejo/forgejo:",
		paths: []string{"internal/protection/", "definitions/protected-paths/", "dev/staging/", "dev/seed/"},
	},
	{
		name: "definitions-test", run: []string{"definitions-test"}, image: "forgejo/forgejo:",
		paths: []string{
			"internal/platformconfig/", "internal/pipeline/definitions.go", "internal/gitclone/", "cmd/tada/definitions.go", "db/queries/definitions.sql", "db/migrations/*_definition_versions.sql",
			"dev/staging/", "dev/seed/",
		},
	},
	{
		name: "mirror-test", run: []string{"mirror-test"},
		paths: []string{"deploy/package-mirror/", "dev/mirror/"},
	},
	{
		name: "scan", run: []string{"scan"}, image: "@sha256:",
		paths: []string{"go.mod", "go.sum", "tools.mk", "web/package-lock.json", "deploy/pilot-images.txt", "deploy/accepted-vulnerabilities.txt", "dev/supplychain/scan.go"},
	},
	{
		name: "credentials-test", run: []string{"credentials-test"}, image: "forgejo/forgejo:",
		paths: []string{
			"internal/runcreds/", "internal/runtoken/", "db/queries/run_credentials.sql", "dev/staging/", "dev/seed/",
			"definitions/protected-paths/common.txt", "docs/runbooks/change-run-token-key.md",
		},
	},
	{
		name: "sandbox-test", run: []string{"sandbox-test"},
		also:  "with SANDBOX_RUNTIME=runsc, and with SANDBOX_PROXY=1",
		paths: []string{"internal/sandbox/sandbox.go", "internal/sandbox/sandboxtest/", "internal/sandbox/docker/", "internal/forwarder/", "internal/dockerproxy/", "cmd/forwarder/", "dev/sandbox/"},
	},
	{
		name: "kind-sandbox-test", run: []string{"kind-sandbox-test"},
		paths: []string{
			"internal/sandbox/sandbox.go", "internal/sandbox/sandboxtest/", "internal/sandbox/kubernetes/", "cmd/sandbox-launcher/",
			"deploy/helm/tada-sandboxes/", "dev/kind/sandbox-test.sh", "dev/kind/sandbox-test.yaml", "dev/kind/cluster.yaml", "dev/kind/cilium-values.yaml", "dev/kind/up.sh",
		},
	},
	{
		// A cluster of its own, with gVisor from /opt/gvisor; see dev/kind/gvisor.sh.
		name: "kind-gvisor-test", run: []string{"kind-gvisor-test"},
		paths: []string{
			"internal/sandbox/sandbox.go", "internal/sandbox/sandboxtest/", "internal/sandbox/kubernetes/", "cmd/sandbox-launcher/",
			"deploy/helm/tada-sandboxes/", "dev/kind/gvisor.sh", "dev/kind/gvisor-cluster.yaml", "dev/kind/sandbox-test.sh", "dev/kind/sandbox-test.yaml",
			"dev/kind/cilium-values.yaml", "dev/kind/lib.sh", "dev/baseline/images/stockroom.Dockerfile",
		},
	},
	{
		// The contract test of the OpenHands adapter, wherever its image is pinned.
		name: "agentrun-test", run: []string{"agentrun-test"}, image: "openhands/agent-server:",
		also: "with SANDBOX_RUNTIME=runsc",
		paths: []string{
			"dev/agentrun/", "images/agent/", "cmd/agent-runner/", "internal/agentrun/", "internal/agentrunner/", "internal/executor/",
			"internal/sandbox/docker/docker.go", "internal/modelgateway/", "internal/redact/", "db/queries/agent_runs.sql",
		},
	},
	{
		name: "bugfix-test", run: []string{"bugfix-test"},
		// TestMaliciousBacklog, TestMaliciousSpecification and TestMaliciousRework: an
		// agent that obeys the backlog, a hostile text or a hostile request. TestMaliciousWork: two that obey
		// everything in the general pipeline. TestReleased: one that asks.
		// Their scripts read what agentgateway passes on.
		paths: slices.Concat(bugfixFlow, []string{"deploy/agentgateway/", "internal/backlogtools/", "internal/backlog/agent.go", "internal/backlog/ask.go", "internal/backlog/note.go", "internal/backlog/propose.go", "internal/backlog/plan.go", "internal/backlog/rework*.go", "db/queries/plans.sql", "db/migrations/*_rework_plans.sql"}),
	},
	{
		name: "gates-test", run: []string{"gates-test"},
		paths: []string{
			"internal/gates/", "internal/language/", "definitions/gates/", "definitions/quarantine/", "definitions/refused-files/", "definitions/licences/", "definitions/package-age/", "definitions/environments/", "definitions/protected-paths/common.txt",
			"definitions/protected-paths/protectedpaths.go", "db/queries/gates.sql", "dev/fixtures/", "dev/environment/",
			"internal/environment/", "internal/sandbox/docker/docker.go",
		},
		broad: []string{"images/", "deploy/helm/tada-deps/charts/minio/files/buckets.sh"},
	},
	{
		name: "pilot-test", run: []string{"pilot-test"},
		// What its compose file shares with the local stack, the image that it
		// deploys, and how the worker reaches Docker on another server.
		paths: []string{"deploy/release-check.sh", "cmd/orchestrator-worker/provider.go", "deploy/pilot/", "deploy/agentgateway/"},
		makes: []string{"pilot-tool"},
		broad: []string{
			"deploy/Dockerfile", "deploy/package-mirror/", "deploy/temporal-certs.sh", "deploy/helm/tada-deps/charts/postgres/files/",
			"deploy/helm/tada-deps/charts/temporal/files/", "deploy/helm/tada-deps/charts/minio/files/",
		},
	},
	{
		name: "environment-test", run: []string{"environment-test"},
		paths: []string{
			"internal/environment/", "internal/language/", "cmd/env-builder/", "definitions/environments/", "images/", "dev/environment/",
			"dev/agentrun/environment_test.go", "internal/sandbox/docker/docker.go",
		},
		broad: []string{"deploy/package-mirror/"},
	},
	{
		// The owner decided on 2026-12-22 that this is too slow for each branch,
		// and accepts that a broken recovery can reach main: TASK-24.
		name: "kill-test", run: []string{"kill-test"}, byHand: true,
		paths: bugfixFlow,
	},
}

// bugfixFlow are the worker and the bug-fix flow.
var bugfixFlow = []string{
	"internal/pipeline/", "internal/platformconfig/", "internal/interpreter/", "definitions/pipelines/", "internal/gitclone/", "cmd/orchestrator-worker/", "dev/bugfix/", "dev/fakes/agent/",
	"cmd/tada/takeover.go", // TestTakeover calls the client
	"internal/runcontrol/", "db/queries/runs.sql", "db/queries/run_waits.sql", "db/queries/run_controls.sql", "db/queries/row.sql", "db/migrations/*_prepared_row.sql", "db/queries/pull_followup.sql", "db/migrations/*_pull_follow_up.sql",
}

// services are the programs in the image of the services, which the local
// stack runs; env-builder runs in a cluster.
var services = []string{"cmd/api", "cmd/audit-copier", "cmd/backlog-tools", "cmd/docker-proxy", "cmd/env-builder", "cmd/forwarder", "cmd/integrations", "cmd/mcp-gateway", "cmd/model-gateway", "cmd/orchestrator-worker", "cmd/protection", "cmd/sandbox-launcher"}

// protectedPaths decide whether an agent can change a protected path.
var protectedPaths = []string{
	"definitions/protected-paths/common.txt", "dev/seed/", "dev/fixtures/build.sh", "dev/fixtures/go-stockroom/",
}

// pinned are the security boundaries: network policies, sandbox isolation,
// credentials, protected paths, approvals, tools, and the check of a release. A check
// that names one of them in broad is required for it too.
var pinned = append([]string{
	"deploy/helm/tada-deps/templates/network-policies.yaml", "deploy/helm/tada-sandboxes/", "internal/sandbox/",
	"internal/runcreds/", "internal/runtoken/", "internal/artifact/", "dev/run-token-keys.sh", "db/migrations/*_database_roles.sql",
	"internal/auth/approval.go", "internal/auth/assistants.go", "internal/platformconfig/", "deploy/release-check.sh",
	"internal/mcpgateway/", "deploy/agentgateway/", "internal/backlogtools/", "internal/backlog/agent.go", "internal/backlog/rework*.go", "db/migrations/*_backlog_for_agents.sql",
}, protectedPaths...)

// quick are the files that need no slow check: the quick checks cover them, or
// nothing that runs uses them.
var quick = []string{
	"docs/", "backlog/", "plans/", "*.md",
	".github/", ".claude/", ".editorconfig", ".gitignore", ".gitleaksignore", ".golangci.yml",
	"proto/", "db/queries/", "buf.yaml", "buf.gen.yaml", "buf.gen.agentgateway.yaml", "sqlc.yaml", // what they generate counts, not they
	"definitions/definitions.go", "definitions/schemas/", "definitions/agents/", "definitions/guides/", "definitions/prompts/", "internal/definition/",
	"definitions/protected-paths/", "definitions/products/", "dev/affected/", "GNUmakefile", "dev/checktimes/", "dev/parts/", "dev/backlogmap/", "dev/docs/", "dev/disk/", "dev/doctor/", "dev/limits/", "dev/supplychain/", "dev/schema/", "internal/gen/", "internal/hello/testdata/",
	// By hand, and described where they are.
	"dev/auth/", "dev/baseline/", "dev/sample/", "dev/obs/", "dev/inspect-agent.sh", "dev/bind-tools.sh", "dev/new-adr.sh", "dev/diagrams-check.sh", "Tiltfile",
}

// notSelected are the slow targets that `make check` never starts, with the
// reason.
var notSelected = map[string]string{
	"baseline-test":        "the baseline of phase 0.5 is finished",
	"github-login-test":    "needs a person with a GitHub account",
	"github-contract-test": "needs a test repository and an app at GitHub",
	"github-product-test":  "opens a pull request on a real product",
	"protection-check":     "needs the owner's login at GitHub",
	"scan-test":            "shows that the scanner works, after a change of the scanner itself",
	"kind-test":            "shows that the cluster enforces policies; kind-policies in kind-e2e does too",
	"dev-e2e-locked":       "part of dev-e2e",
	"kind-e2e-locked":      "part of kind-e2e",
	"dev-seed-check":       "fails after an end-to-end test by design",
	"kind-deps-check":      "kind-e2e uses the same services",
	"release-check":        "part of dev-e2e",
	"generate-check":       "a quick check",
	"limits-check":         "a quick check, and only a remark",
	"diagrams-check":       "started by make check when a document changed",
	"dev-protected-paths":  "part of dev-e2e",
	"kind-policies":        "part of kind-e2e",
	"dev-obs-smoke":        "telemetry is not used by a service yet",
	"e2e-full":             "only the owner starts it",
}

// matches tells whether one of the patterns names the file.
func matches(patterns []string, file string) bool {
	return slices.ContainsFunc(patterns, func(pattern string) bool {
		if strings.HasSuffix(pattern, "/") {
			return strings.HasPrefix(file, pattern)
		}
		name := file
		if strings.HasPrefix(pattern, "*") { // in every directory
			name = path.Base(file)
		}
		ok, _ := path.Match(pattern, name)
		return ok
	})
}
