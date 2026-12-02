# Strict-check templates

## What the strict checks are

The strict checks are automatic checks of the code in each repo. One command, `make check`, runs all of them except the speed gate. `make bench-check` runs the speed gate on the developer machine. A failed check stops the merge of a change.

They check code quality, architecture rules, size and complexity, speed, dead code, test coverage, vulnerable dependencies, secrets and workflow safety. The Go template also lints SQL files. The backend skill has the other database checks, and the frontend skill has the UI checks.

## How you use them

- **In a repo that has them:** agents run `make check` before each merge. You do not need to do anything. To run them yourself, type `make check` in the repo.
- **In a new repo:** tell an agent "add the strict checks from the installed `strict-checks` skill, folder `templates/`". The agent copies the files of the repo's language and fixes the code until `make check` passes.
- **Each week:** a weekly learning automation, if your setup has one, reads the config notes of each repo and offers config improvements. You choose which to apply. This skill does not install that automation.

## The files

These files are the passing configs of two test drives, one Go repo and one TypeScript repo. Use them to add the strict checks to another active Go or TypeScript repo.

| Folder | Source repo | Source commit | Config notes |
| --- | --- | --- | --- |
| [`go/`](go/) | asabirov/whatsapp-skill (issue #11) | `374c5b3` | [go/NOTES.md](go/NOTES.md) |
| [`typescript/`](typescript/) | asabirov/lessly-web-app (issue #7) | `d1df0f6` | [typescript/NOTES.md](typescript/NOTES.md) |

## Aspects and files

| Aspect | Go | TypeScript |
| --- | --- | --- |
| Code quality | `.golangci.yml` (golangci-lint v2) | `eslint.config.mjs` (typescript-eslint strictTypeChecked), `tsconfig.json` |
| Architecture | `.go-arch-lint.yml` | `.dependency-cruiser.mjs` |
| Size and complexity | `.smells.json` (code-smells) | `.smells.json` (code-smells) |
| SQL lint | `make sql-check` (sqlfluff) | None. The backend skill has the database checks. |
| Speed | `scripts/bench-check.sh`, `scripts/benchcheck-lib.sh`, `scripts/bench-check-test.sh` (go bench + benchstat) | `bench/main.bench.ts`, `scripts/bench-check.ts`, `scripts/bench-gate.ts` (vitest bench) |
| Dead code | `make deadcode-check` (deadcode) | `knip.jsonc` |
| Coverage | `make coverage-check` (go-test-coverage) | `bunfig.toml` |
| Dependencies, secrets, workflows | osv-scanner, gitleaks, zizmor in the `Makefile` | the same |
| One command | `Makefile` target `check` | `Makefile` target `check` |
| CI | `.github/workflows/tests.yml`, when the repo policy permits CI checks | `.github/workflows/tests.yml`, when the repo policy permits CI checks |

## How to apply the templates to a repo

1. Copy the folder of the repo's language. Keep the pinned tool versions of the `Makefile`.

   For Go, copy `scripts/benchcheck-lib.sh` and `scripts/bench-check-test.sh` with `scripts/bench-check.sh`.

   Run `make bench-check-test` after you copy the files.
2. For TypeScript, add these pinned `devDependencies` to the target `package.json`.

   Do not copy a lockfile from this template.

   ```json
   {
     "devDependencies": {
       "@types/bun": "1.3.4",
       "@eslint-community/eslint-plugin-eslint-comments": "4.8.1",
       "@eslint/js": "10.0.1",
       "dependency-cruiser": "16.10.4",
       "eslint": "10.16.0",
       "knip": "6.49.0",
       "prettier": "3.10.1",
       "typescript": "5.9.3",
       "typescript-eslint": "8.74.0",
       "vitest": "5.1.2"
     }
   }
   ```

   After the lockfile exists, use `bun install --frozen-lockfile`.

   Use `bun install` only to update that target lockfile.
3. Write the repo's own architecture rules.

   Set the components in `.go-arch-lint.yml`, or the forbidden paths in `.dependency-cruiser.mjs`.

   Do not copy the components of the source repo.
4. For TypeScript, replace `bench/main.bench.ts` with a benchmark of the target repo's main path.

   The copied benchmark is an example from lessly-web-app.
5. Copy a workflow only when the repository policy permits CI checks.

   If the repository's policy keeps the checks out of CI, do not copy it.

   The workflows run `make check` only.

   Run `make bench-check` on the developer machine.
6. Set the `.smells.json` limits with the `strict-checks` skill.

   Keep each limit at its default. Do not raise a limit to the size of the largest current function. The first baseline records a cap for each existing hotspot, and the hotspot must not grow past it.
7. Fix the findings.

   Do not add a baseline file that hides old code.

   Do not weaken a rule to make a check pass.

   Each suppression gives a reason that stands alone.
8. For a database repo, use the backend skill for the database checks.

   The Go template lints each `*.sql` file with sqlfluff and the `sqlite` dialect. Set the dialect of the repo in the Go target.
9. Write the repo's own config notes on its issue.

   Give each too-strict or too-loose rule and its reason.

   A weekly learning automation, if your setup has one, reads them.

Each repo can turn on one aspect at a time, in its own PR.

## Known limits

- `make bench-check` runs on the developer machine, not in CI. Shared runners are noisier than the 10% gate.
- The coverage floor is a whole percent. Set it to the measured value, rounded down.
- A zizmor `--pedantic` run asks for a job `name`. If a branch rule requires a status check, the job name must equal the name of that check.
- An indirect dependency update for a security fix can need an owner approval at the merge gate of your setup.

## Source changes required by review

The templates equal their test-drive sources except for these review fixes. Copy these changes with the templates.

- The Go Makefile invokes the benchmark script with Bash. The copied script is not executable.
- The Go benchmark script keeps sub-benchmark rows, such as `BenchmarkLookup/small-8`.
- The TypeScript Makefile redacts gitleaks output.
- This README gives the TypeScript dependency pins, benchmark replacement, database check, and CI copy rules.
- The Go workflow does not run benchmarks. The README keeps benchmarks outside CI.
- The Go workflow names its job and sets concurrency, so it passes zizmor `--pedantic --no-ignores` like the TypeScript workflow.
- This README pins `@types/bun`, because its TypeScript config requires the Bun type library.
- Both Makefiles skip the workflow scan when the repo has no workflow files.
- Both Makefiles accept `OSV_SCANNER_ARGS`. Set it to `--offline --local-db-path <path>` for an offline scan with a prepared database.
- Both workflows install the `strict-checks` skill at the commit held by the `STRICT_CHECKS_COMMIT` env value, and check that `HEAD` equals it. The env value is a placeholder until v0.4.0 is released; set it to the commit that `git ls-remote https://github.com/asabirov/strict-checks-skill refs/tags/v0.4.0` prints. A tag can move, so the workflows pin the commit, not the tag. asabirov/design-standard PR #17 found this.
