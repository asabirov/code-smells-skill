## Config notes for the templates (asabirov/personal#258)

Coordinator run `run_32e0c356477b`. These notes cover integration PR #20, aspect PRs #12 to #19 and fix PRs #21 and #22.

### Config files

| File | Tool and version | What it holds |
| --- | --- | --- |
| `Makefile` | all | Pinned version of every tool, the `check`, `bench-check` and `bench-check-test` targets, and `COVERAGE_FLOOR := 59` (measured 59.0%, 332/563 statements) |
| `.golangci.yml` | golangci-lint v2.15.0 | `default: none` plus depguard, errcheck, errorlint, exhaustive, gocritic, gosec, govet (`enable-all`), nolintlint, revive and staticcheck. Formatters: gofumpt and gci |
| `.go-arch-lint.yml` | go-arch-lint v1.19.3 | The layers and the allowed links |
| `.smells.json` | strict-checks v0.4.0 | Budgets: complexity 15, function 80 lines, file 500 lines, fan-out 8, no cycles, no duplicates. No per-function caps |
| `scripts/bench-check.sh`, `scripts/benchcheck-lib.sh`, `scripts/bench-check-test.sh` | benchstat `v0.0.0-20261117185222-4febdb082b2c` | Compares the merge base with HEAD. It rejects a removed benchmark and an incomplete sec/op comparison. Copy all three scripts and run `make bench-check-test`. |
| `logger_benchmark_test.go` | Go testing | `BenchmarkLogFileAppend` (write) and `BenchmarkLogFileMergeAppend` (read, scan and dedupe) |
| `.github/workflows/tests.yml` | CI | Runs `make check` and `make bench-check`. Actions pinned by SHA, least `permissions:`, `skills@1.9.1` |
| `.github/workflows/release.yml` | CI | Actions pinned by SHA, `persist-credentials: false`, `gh release create` in place of `softprops/action-gh-release` |
| `AGENTS.md` | none | Names `make check`, `make bench-check`, the coverage floor and the `pipx` requirement |
| Other pins | Makefile | sqlfluff 4.5.0, deadcode v0.53.0, go-test-coverage v2.23.1, osv-scanner v2.7.1, gitleaks v8.30.1, zizmor 1.33.1 |

### Rules that were too strict

- **govet `fieldalignment`** (`enable-all`). It forces a reorder of struct fields for memory size. A small struct change can move many lines. For a small daemon, this gives little value. Keep it in the template, but expect reorders.
- **Speed gate on a 2 µs benchmark.** `-benchtime=10x` gave false 35% slowdowns on unchanged code. It needed `-benchtime=1s`, so the CI job takes about 12 minutes. Keep the 10% threshold. Use `-benchtime=1s` in the template.
- **code-smells budgets on old code.** Four old functions had a complexity of 17 to 24. The first PR capped them at their current values, but a cap is a baseline that hides old code. #19 refactored them to 15 or less instead. In a larger repository, plan this refactor before the smells PR.

### Rules that were too loose

- **errcheck `check-blank: false`.** A full discard `_ = f()` is allowed. Consider `check-blank: true` in the template, with `//nolint:errcheck // <reason>` for a deliberate discard.
- **revive, gocritic and staticcheck use their default rule sets.** The template can enable more revive rules and the gocritic `diagnostic` and `performance` tags.
- **deadcode exits 0 when it finds unreachable code.** The Makefile target must fail when the output is not empty (fixed in #21). Copy that wrapper into the template.
- **benchstat `geomean` row.** A parser that reads every `+N%` row fails on the summary row. Skip `geomean` and check p for each benchmark (fixed in #21).
- **Benchmark dates.** A fixed date in a benchmark goes out of a retention window, and the benchmark then measures nothing. Use dates relative to `time.Now()`, and fail the setup when it creates fewer lines than expected (fixed in #21).
- **Speed gate skipped a changed benchmark file.** The first `bench-check.sh` compared only benchmarks whose test file did not change. Then a comment-only edit hid a slowdown. #22 runs the base with HEAD's benchmark files, and fails on any comparison that it cannot make. Only a benchmark that exists only at HEAD is skipped. Copy this design into the template.
- **sqlfluff passes on zero files.** This repository has no own SQL, because whatsmeow's `sqlstore` owns the schema. The check lints nothing today.
- **gitleaks default rules only.** It needed `--redact` so that a finding does not print a secret to the CI log (fixed in #21).
- **The strict-checks installer was not pinned.** `npx skills` ran without a version, and the Makefile did not check the installed release. #21 pins `skills@1.9.1` and checks the release against `STRICT_CHECKS_VERSION`.
- **Coverage floor is a whole percent.** The tool takes an integer, so the floor is 59 for a measured 59.0%.
- **One suppression reason says only "see above"** (`media.go:42`, `//nolint:staticcheck`). nolintlint accepts it. The template can ask for a reason that stands alone.
