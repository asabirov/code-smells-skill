# Rules for anything working in this repo

## Run the tests of what you changed

```bash
make check
```

Run this locally before you open a pull request. GitHub does not run it.

The whole-suite budget is 90 seconds, including the smoke test and its fresh build, confirmed on an otherwise idle Mac at 26.34 seconds on 2026-10-14 (asabirov/code-smells-skill#5).
Each full run lists up to ten slowest tests and files. This report never changes the test result.
File times sum top-level test durations, including their subtests once. They exclude build time and smoke-test time.

This runs the architecture checks (`make arch`, go-arch-lint on the Go code, and
`make ts-arch`, dependency-cruiser on `scanner/typescript`), the code quality
checks (`make lint`: tsc, ESLint and Prettier on `scanner/typescript`; `make
go-lint`: golangci-lint with `scanner/.golangci.yml`), the size and complexity
check (`make smell-check`, this repository's own `bin/smells check` against the
root `.smells.json`), the dead-code checks (`make deadcode-check` with
`golang.org/x/tools/cmd/deadcode`, and `make ts-deadcode-check` with knip), the
coverage checks (`make coverage-check` with go-test-coverage on the one `go
test` run's profile, and `make ts-coverage-check` with `bun test --coverage`
against the per-file floor in `scanner/typescript/bunfig.toml`), the scanner's
tests (`make test`, one `go test -race -coverprofile` run that feeds
`coverage-check`, which needs Go and Bun), a smoke test of `bin/smells` on a
copy of the fixture project (`make smoke`), the dependency check (`make
vuln-check`, osv-scanner), the secret check (`make secrets-check`, gitleaks)
and the workflow check (`make actions-check`, zizmor). The two template checks
run last: `make templates-bench-test` runs the Go template's speed-gate
self-test, and `make templates-go-check` copies `templates/go/` over a small Go
fixture and runs the template targets that need no network beyond the Go module
cache.

`templates/` holds the Go and TypeScript strict-check templates. They are files
to copy into other repositories, not code of this repository, so the smell
check, the linters, the dead-code checks and the coverage checks exclude them
(`.smells.json` excludes `templates/`; the other checks run inside `scanner/`).
The secret check and the workflow check still read them: gitleaks scans the
whole tree, and `actions-check` runs zizmor on `templates/*/.github/workflows`
too.

`make bench-check` is the speed gate and is not part of `make check`. It runs
the scan benchmark on the merge base and on HEAD and fails on a slowdown over
10% at p < 0.05. Run it when you change the scanner's hot path.

## Test the function, not the process

One test per entry point proves the command line is wired. Every other
assertion calls the function directly.

An assertion taken through a subprocess costs about three orders of magnitude
more than the same assertion taken through a function call, and it proves
nothing the one wiring test has not already proved.

## Every suite has a per-test budget

A suite without one degrades where nobody is looking, and the first sign of it
is a timeout on a busy machine. Raising the budget to get a green run treats
the symptom and loses the signal.

## A test earns its place by failing first

Write the code, then the test, in the same change. Test-first is not the rule
here; watching the test fail before trusting it is.

The exception is a bug somebody reported. Write that test first and show it
failing, because that is the only thing proving the fix addresses what they hit
rather than something beside it.

## Prove by running, not by reading

A test asserting that a file contains the right string passes whether or not
the thing that string names actually works.

## The README is the spec

It says what this does today, and it opens by naming the choice this design
makes, the alternatives it turned down, and the fact that decided between them.
A change is finished when that file matches what shipped.
