# make reads this file before the Makefile. It sends the checks through
# dev/checktimes, which runs them with the Makefile and records how long they
# took, for `make check-times`. Everything else goes straight to the Makefile.
# A check that another one starts comes through here again, so it has a record
# of its own. CI records nothing.

# Without it, Go compiles every package again for each worktree, because the
# folder counts in the key of its cache.
export GOFLAGS := $(strip $(filter-out -trimpath,$(GOFLAGS)) -trimpath)

TIMED := check e2e-full \
	test generate-check lint helm-lint supply-chain-due limits-check secrets diagrams-check \
	web-test gateway-test mcp-test auth-test runcontrol-test failures-test planning-test scoreboard-test backlog-test migrations-test audit-test recorded-data-test overview-test \
	artifacts-test fixtures-check dev-e2e kind-e2e promotion-test definitions-test protection-test mirror-test scan \
	credentials-test sandbox-test kind-sandbox-test kind-gvisor-test agentrun-test bugfix-test kill-test gates-test \
	pilot-test environment-test baseline-test scan-test kind-test kind-policies release-check

MEASURED := $(if $(CI),,$(filter $(TIMED),$(MAKECMDGOALS)))

ifeq ($(MEASURED),)
include Makefile
else
GO ?= go

.NOTPARALLEL:
.PHONY: $(MAKECMDGOALS)

$(MEASURED):
	@$(GO) run ./dev/checktimes run $@

$(filter-out $(MEASURED),$(MAKECMDGOALS)):
	@$(MAKE) --no-print-directory -f Makefile $@
endif
