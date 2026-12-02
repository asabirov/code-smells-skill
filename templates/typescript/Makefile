# The strict checks of this repository. The configs here become the templates
# for the other repositories, so keep the targets plain and portable.

# Tool versions, pinned so every run uses the same tool.
OSV_SCANNER_VERSION := v2.7.1
# Extra OSV Scanner flags. Keep this empty for normal online runs.
OSV_SCANNER_ARGS ?=
GITLEAKS_VERSION := v8.30.1
ZIZMOR_VERSION := 1.33.1

# strict-checks release, pinned so a new skill version cannot re-measure differently.
STRICT_CHECKS_VERSION := v0.4.0

# The strict-checks scanner (bin/smells) lives in the skill, not in this repo. Find it
# the way the skill's own README does; a provisioning script may override SMELLS_SKILL.
SMELLS_SKILL ?= $(firstword $(wildcard $(CURDIR)/.agents/skills/strict-checks $(CURDIR)/.claude/skills/strict-checks $(HOME)/.agents/skills/strict-checks $(HOME)/.claude/skills/strict-checks))

.PHONY: check bench-check lint arch smell-check smell-report smell-baseline deadcode-check coverage-check vuln-check secrets-check actions-check

check: lint arch smell-check deadcode-check coverage-check vuln-check secrets-check actions-check

# Code quality: types, the linter and the formatter.
lint:
	./node_modules/.bin/tsc --noEmit
	./node_modules/.bin/eslint .
	./node_modules/.bin/prettier --check .

# Architecture: the import graph has no cycles, no orphans and no layer breaks.
arch:
	./node_modules/.bin/dependency-cruiser .

smell-check smell-report smell-baseline:
	@test -x "$(SMELLS_SKILL)/bin/smells" || { echo "The strict-checks skill is not installed, so the smell check cannot run. Install it with: npx skills add -g https://github.com/asabirov/strict-checks-skill/tree/$(STRICT_CHECKS_VERSION)" >&2; exit 1; }
	"$(SMELLS_SKILL)/bin/smells" $(subst smell-,,$@)

# Dead code: no file or export is unused.
deadcode-check:
	./node_modules/.bin/knip

# Coverage: the per-file floor in bunfig.toml stops coverage going down.
coverage-check:
	bun test --coverage

# Known vulnerabilities: osv-scanner reads the bun lockfile.
vuln-check:
	@command -v go >/dev/null 2>&1 || { echo "Go is not installed, so the vulnerability check cannot run. Install Go first." >&2; exit 1; }
	go run github.com/google/osv-scanner/v2/cmd/osv-scanner@$(OSV_SCANNER_VERSION) scan $(OSV_SCANNER_ARGS) .

# gitleaks scans the git history and the working tree. The `git` command
# scans every commit; the `dir` command scans the files that are not in any
# commit, such as a fresh file in a working tree.
secrets-check:
	@command -v go >/dev/null 2>&1 || { echo "Go is not installed, so the secret check cannot run. Install Go first." >&2; exit 1; }
	go run github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION) git --redact --log-opts="--all" .
	go run github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION) dir --redact .

# GitHub Actions: zizmor finds template injection and unpinned actions. The
# pedantic mode reports the low-confidence findings, and no-ignores stops a
# suppression from hiding them.
actions-check:
	@if [ ! -d .github/workflows ]; then \
		echo "actions-check: no workflow files in .github/workflows"; \
	else \
		files="$$(find .github/workflows -type f \( -name '*.yml' -o -name '*.yaml' \))" || exit $$?; \
		if [ -z "$$files" ]; then \
			echo "actions-check: no workflow files in .github/workflows"; \
		else \
			command -v pipx >/dev/null 2>&1 || { echo "pipx is not installed, so the workflow check cannot run. Install pipx first." >&2; exit 1; }; \
			pipx run --spec "zizmor==$(ZIZMOR_VERSION)" zizmor --pedantic --no-ignores $$files; \
		fi; \
	fi

# The speed gate: run the main-path benchmark on the merge base and on the
# head, and fail when the head is more than 10% slower. It runs on this
# machine, not in CI, because a shared runner's noise would swamp the signal.
bench-check:
	bun scripts/bench-check.ts
