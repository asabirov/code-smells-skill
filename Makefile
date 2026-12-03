# The scanner's own checks. The smoke test runs bin/smells with an empty cache on a copy
# of the fixture project, which proves the launcher builds the scanner and runs it.
export GOFLAGS := -mod=readonly

# Tool versions, pinned so every run uses the same tool.
GOLANGCI_LINT_VERSION := v2.15.0
GO_ARCH_LINT_VERSION := v1.19.3
# benchstat release, pinned so the speed gate always uses the same comparator.
BENCHSTAT_VERSION := v0.0.0-20261117185222-4febdb082b2c
# Tool versions for the safety gates, pinned the same way.
OSV_SCANNER_VERSION := v2.7.1
# Extra OSV Scanner flags. Keep this empty for normal online runs.
OSV_SCANNER_ARGS ?=
GITLEAKS_VERSION := v8.30.1
ZIZMOR_VERSION := 1.33.1
# Tool versions for the dead-code and coverage gates, pinned the same way.
DEADCODE_VERSION := v0.53.0
GO_TEST_COVERAGE_VERSION := v2.23.1
# The Go coverage floor is the measured total rounded down: 78.8% of statements.
COVERAGE_FLOOR := 78

check: arch lint go-lint smell-check test ts-arch ts-deadcode-check ts-coverage-check deadcode-check coverage-check smoke vuln-check secrets-check actions-check templates-bench-test templates-go-check

# The speed gate: run the scan benchmark on the merge base and HEAD and fail
# when it is more than 10% slower with p < 0.05. It is not part of check.
bench-check:
	BENCHSTAT_VERSION=$(BENCHSTAT_VERSION) ./scripts/bench-check.sh

arch:
	cd scanner && go run github.com/fe3dback/go-arch-lint@$(GO_ARCH_LINT_VERSION) check

# Size and complexity: this repository measures itself with its own scanner, from this
# checkout, against the limits in .smells.json. scanner/testdata holds scanner inputs
# and stays outside.
smell-check:
	"$(CURDIR)/bin/smells" check

# Install the TypeScript compiler and the dev tools that scanner/typescript/package.json
# pins, exactly as its bun.lock records them.
install-ts:
	cd scanner/typescript && bun install --frozen-lockfile --silent

# TypeScript code quality: types, the linter and the formatter. Each runs from
# scanner/typescript. scanner/testdata holds the scanner's own inputs, so it stays
# outside.
lint: install-ts
	cd scanner/typescript && ./node_modules/.bin/tsc --noEmit
	cd scanner/typescript && ./node_modules/.bin/eslint .
	cd scanner/typescript && ./node_modules/.bin/prettier --check .

# Go code quality: golangci-lint with scanner/.golangci.yml. Its gofumpt and gci
# formatters replace the old gofmt check: gofumpt is a strict superset of gofmt.
go-lint:
	cd scanner && go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION) run ./...

# node_modules under scanner/typescript is generated and may hold Go sources,
# so go vet and go test skip it, matching the go-arch-lint exclude. The single
# `go test` run adds -race and -coverprofile: coverage-check reads that profile,
# so the tests, the race check and the coverage cost one run, not three.
test: install-ts
	cd scanner && go vet $$(go list ./... | grep -v '/node_modules/')
	@log=$$(mktemp) && trap 'rm -f "$$log"' EXIT; \
	pkgs=$$(cd scanner && go list ./... | grep -v '/node_modules/'); \
	status=0; (cd scanner && go test -v -count=1 -timeout 2m -race -coverprofile=cover.out $$pkgs) >"$$log" 2>&1 || status=$$?; \
	cat "$$log"; \
	awk '/^func Test/ { name=$$2; sub(/\(.*/, "", name); file[name]=FILENAME } \
		$$1 == "---" && $$2 ~ /^(PASS|FAIL|SKIP):$$/ { \
			seconds=$$4; gsub(/[()s]/, "", seconds); \
			print "Tests", seconds, $$3; \
			if ($$3 !~ /\// && $$3 in file) total[file[$$3]]+=seconds; \
		} \
		END { for (path in total) print "Files", total[path], path }' scanner/*_test.go "$$log" | \
	LC_ALL=C sort -k1,1 -k2,2nr -k3,3 | \
	awk '$$1 != section { section=$$1; print "Slowest 10 " tolower(section) " (seconds):" } \
		++count[$$1] <= 10 { printf "  %.2f %s\n", $$2, $$3 }' || echo 'Timing report unavailable'; \
	exit $$status

# TypeScript architecture: the import graph has no cycles, no orphans except the
# entries, and ts-scan.ts imports only typescript and node built-ins.
ts-arch: install-ts
	cd scanner/typescript && ./node_modules/.bin/dependency-cruiser .

# TypeScript dead code: knip names in knip.jsonc the entries that only the Go
# scanner and the Makefile run, which knip cannot see.
ts-deadcode-check: install-ts
	cd scanner/typescript && ./node_modules/.bin/knip

# TypeScript coverage: bun test with the per-file floor in bunfig.toml.
ts-coverage-check: install-ts
	cd scanner/typescript && bun test --coverage

# Go dead code: deadcode reports unreachable functions and exits 0 even when it
# prints them, so the wrapper fails the target on any output. It scans the same
# package list as test, so the generated node_modules sources stay outside.
deadcode-check:
	@cd scanner && out="$$(go run golang.org/x/tools/cmd/deadcode@$(DEADCODE_VERSION) $$(go list ./... | grep -v '/node_modules/'))"; \
	status=$$?; \
	if [ $$status -ne 0 ]; then exit $$status; fi; \
	if [ -n "$$out" ]; then echo "deadcode found unreachable code:" >&2; echo "$$out" >&2; exit 1; fi

# Go coverage: reads the profile that the single test run above wrote, and fails
# when the total drops below the measured floor.
coverage-check: test
	cd scanner && go run github.com/vladopajic/go-test-coverage/v2@$(GO_TEST_COVERAGE_VERSION) --profile=cover.out --threshold-total=$(COVERAGE_FLOOR)
	rm -f scanner/cover.out

# Known vulnerabilities: osv-scanner reads the Go module (scanner/go.mod, with
# its companion scanner/go.sum) and the TypeScript lockfile (scanner/typescript/
# bun.lock). Both live in subdirectories, not at the root, so --recursive finds
# them.
vuln-check:
	go run github.com/google/osv-scanner/v2/cmd/osv-scanner@$(OSV_SCANNER_VERSION) scan $(OSV_SCANNER_ARGS) --recursive .

# gitleaks scans the git history and the working tree. The `git` command scans
# every commit; the `dir` command scans files that are not in any commit. Both
# use --redact so a finding never prints the matched value to the log.
secrets-check:
	go run github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION) git --log-opts="--all" --redact .
	go run github.com/zricethezav/gitleaks/v8@$(GITLEAKS_VERSION) dir --redact .

# GitHub Actions: zizmor finds template injection and unpinned actions. The
# pedantic mode reports the low-confidence findings, and no-ignores stops a
# suppression from hiding them. It reads this repository's workflows and the
# workflow templates in templates/, because those templates are copied into
# other repositories and must stay safe.
actions-check:
	@command -v pipx >/dev/null 2>&1 || { echo "pipx is not installed, so the workflow check cannot run. Install pipx first." >&2; exit 1; }; \
	files="$$(find .github/workflows templates/*/.github/workflows -type f \( -name '*.yml' -o -name '*.yaml' \) 2>/dev/null)"; \
	if [ -z "$$files" ]; then \
		echo "actions-check: no workflow files"; \
	else \
		pipx run --spec "zizmor==$(ZIZMOR_VERSION)" zizmor --pedantic --no-ignores $$files; \
	fi

smoke:
	@dir=$$(mktemp -d) && trap 'rm -rf "$$dir"' EXIT && cp -R scanner/testdata/mixed/. "$$dir/project" && \
	export XDG_CACHE_HOME="$$dir/cache" && cd "$$dir/project" && git init -q && "$(CURDIR)/bin/smells" baseline && \
	got=$$(find "$$dir/cache/code-smells" -maxdepth 4 -type d -name node_modules | while read -r nm; do ls -A "$$nm"; done | grep -v '^\.bin$$' | sort) && \
	test "$$got" = "typescript" || { echo "the user install holds [$$got], want only typescript" >&2; exit 1; } && \
	mv .smells.candidate.json .smells.json && git add -A && \
	git -c user.name=smoke -c user.email=smoke@users.noreply.github.com commit -qm fixture && \
	git update-ref refs/remotes/origin/main HEAD && git symbolic-ref refs/remotes/origin/HEAD refs/remotes/origin/main && \
	"$(CURDIR)/bin/smells" check

# The Go template's speed-gate self-test. It proves that the copied bench-check.sh,
# benchcheck-lib.sh and bench-check-test.sh work, and it warms benchstat into the Go
# module cache for templates-go-check.
templates-bench-test:
	bash templates/go/scripts/bench-check-test.sh

# The Go template on a real project: copy templates/go/ over a small fixture module
# and run the template targets that need no network beyond the Go module cache.
# scripts/template-go-check.sh names the targets it leaves out and why.
templates-go-check:
	bash scripts/template-go-check.sh

.PHONY: check arch lint go-lint smell-check install-ts bench-check test ts-arch ts-deadcode-check ts-coverage-check deadcode-check coverage-check smoke vuln-check secrets-check actions-check templates-bench-test templates-go-check
