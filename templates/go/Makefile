# Tool versions, pinned so every run uses the same tool.
GOLANGCI_LINT_VERSION := v2.15.0
GO_ARCH_LINT_VERSION := v1.19.3
# strict-checks release, pinned so a new skill version cannot re-measure differently.
STRICT_CHECKS_VERSION := v0.4.0
# sqlfluff release, pinned so a new release cannot change the rules.
SQLFLUFF_VERSION := 4.5.0
# benchstat release, pinned so the speed gate always uses the same comparator.
BENCHSTAT_VERSION := v0.0.0-20261117185222-4febdb082b2c
# Tool versions for the safety gates, pinned the same way.
DEADCODE_VERSION := v0.53.0
GO_TEST_COVERAGE_VERSION := v2.23.1
OSV_SCANNER_VERSION := v2.7.1
# Extra OSV Scanner flags. Keep this empty for normal online runs.
OSV_SCANNER_ARGS ?=
GITLEAKS_VERSION := v8.30.1
ZIZMOR_VERSION := 1.33.1
# Coverage floor, measured on this code: 59.0% (332/563 statements). The tool
# takes a whole percent, so the floor is the whole percent this code meets.
COVERAGE_FLOOR := 59

# The strict-checks scanner (bin/smells) lives in the skill, not in this repo. Find it
# the way the skill's own README does; a provisioning script may override SMELLS_SKILL.
SMELLS_SKILL ?= $(firstword $(wildcard $(CURDIR)/.agents/skills/strict-checks $(CURDIR)/.claude/skills/strict-checks $(HOME)/.agents/skills/strict-checks $(HOME)/.claude/skills/strict-checks))

.PHONY: check bench-check lint arch smell-check sql-check coverage-check deadcode-check vuln-check secrets-check actions-check test test-race
.PHONY: bench-check-test

check: lint arch smell-check sql-check coverage-check deadcode-check vuln-check secrets-check actions-check test test-race

# Run the speed gate regression test during the template's normal check.
check: bench-check-test

lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...

arch:
	go run github.com/fe3dback/go-arch-lint@$(GO_ARCH_LINT_VERSION) check

smell-check:
	@test -x "$(SMELLS_SKILL)/bin/smells" || { echo "The strict-checks skill is not installed, so the smell check cannot run. Install it with: npx skills add -g https://github.com/asabirov/strict-checks-skill/tree/$(STRICT_CHECKS_VERSION)" >&2; exit 1; }
	@installed="$$(sed -n 's/^[[:space:]]*version: "\(.*\)"/\1/p' "$(SMELLS_SKILL)/SKILL.md" | head -n1)"; \
	if [ "v$$installed" != "$(STRICT_CHECKS_VERSION)" ]; then \
		echo "The installed strict-checks skill is v$$installed, but this repo pins $(STRICT_CHECKS_VERSION). Install the pinned release with: npx skills add -g https://github.com/asabirov/strict-checks-skill/tree/$(STRICT_CHECKS_VERSION)" >&2; exit 1; \
	fi
	"$(SMELLS_SKILL)/bin/smells" check

# This repo owns no SQL files; whatsmeow's sqlstore owns the schema. The check
# lints any *.sql that appears, and passes on zero files so a new SQL file is
# checked the moment it is added.
sql-check:
	@files="$$(find . -type f -name '*.sql' -not -path './.git/*')"; \
	if [ -z "$$files" ]; then \
		echo "sql-check: no *.sql files in this repository"; \
	else \
		pipx run --spec "sqlfluff==$(SQLFLUFF_VERSION)" sqlfluff lint --dialect sqlite $$files; \
	fi

coverage-check:
	go test -count=1 -coverprofile=cover.out ./...
	go run github.com/vladopajic/go-test-coverage/v2@$(GO_TEST_COVERAGE_VERSION) --profile=cover.out --threshold-total=$(COVERAGE_FLOOR)
	rm -f cover.out

deadcode-check:
	@out="$$(go run golang.org/x/tools/cmd/deadcode@$(DEADCODE_VERSION) ./...)"; \
	status=$$?; \
	if [ $$status -ne 0 ]; then exit $$status; fi; \
	if [ -n "$$out" ]; then echo "deadcode found unreachable code:" >&2; echo "$$out" >&2; exit 1; fi

vuln-check:
	go run github.com/google/osv-scanner/v2/cmd/osv-scanner@$(OSV_SCANNER_VERSION) scan $(OSV_SCANNER_ARGS) .

secrets-check:
	go run github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION) detect --redact --source .

actions-check:
	@if [ ! -d .github/workflows ]; then \
		echo "actions-check: no workflow files in .github/workflows"; \
	else \
		files="$$(find .github/workflows -type f \( -name '*.yml' -o -name '*.yaml' \))" || exit $$?; \
		if [ -z "$$files" ]; then \
			echo "actions-check: no workflow files in .github/workflows"; \
		else \
			pipx run --spec "zizmor==$(ZIZMOR_VERSION)" zizmor $$files; \
		fi; \
	fi

test:
	go test -count=1 ./...

test-race:
	go test -count=1 -race ./...

# The speed gate: run the store benchmarks on the merge base and HEAD and fail
# when any is more than 10% slower with p < 0.05.
bench-check:
	BENCHSTAT_VERSION=$(BENCHSTAT_VERSION) bash ./scripts/bench-check.sh

# Tests scripts/benchcheck-lib.sh, which bench-check.sh uses for its gate.
bench-check-test:
	bash ./scripts/bench-check-test.sh
