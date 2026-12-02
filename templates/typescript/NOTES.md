## Config notes: TypeScript test drive

This comment lists each config file and each rule that the agents found too strict or too loose, with the reason. asabirov/personal#258 uses it for the templates of the other repos. Sources: the `Config notes` sections of PRs #8 to #12, the fix PR #14, and the review records on #13.

### Config files

| File | Aspect | Too strict | Too loose |
| --- | --- | --- | --- |
| `tsconfig.json` | 1 | none | none. The 6 flags forced typed wire events in place of casts (#8). |
| `eslint.config.mjs` | 1 | none | `@eslint-community/eslint-comments/require-description` alone. It accepted `/* eslint-disable -- reason */`, which turns off every rule. Add `no-unlimited-disable` and `disable-enable-pair` (#14). |
| `.prettierignore` | 1 | none | none |
| `.dependency-cruiser.mjs` | 2 | none | none. The orphan rule must exempt the entry files that nothing imports (`src/main.tsx`, `fake-core/serve.ts`, `test/`) (#9). |
| `.smells.json` | 3 | none | Per-function caps at the current size (153 to 248 lines) hid old code. The template must start with the default limits and no caps. Split the long functions instead (#14). |
| `bench/main.bench.ts`, `scripts/bench-check.ts` | 4 | none | `BENCH_RUNS=0` or an empty result passed without a measurement. The script must reject both (#14). |
| `knip.jsonc` | 5 | knip cannot read the `Makefile`, so it reports `prettier` and `scripts/bench-check.ts` as unused. Name them in `knip.jsonc` with the reason (#12). | none |
| `bunfig.toml` | 5 | none | none. The coverage threshold is 0.83, the current per-file value (#12). |
| `Makefile` (gitleaks) | 5 | none | `gitleaks detect` scans commit patches only. Use one `gitleaks git` scan and one `gitleaks dir` scan (#14). |
| `Makefile` (zizmor) | 5 | none | zizmor in its default mode suppressed 2 results (`concurrency-limits`, `anonymous-definition`). Use `--pedantic --no-ignores` (#14). |
| `Makefile` (osv-scanner) | 5 | none | none |
| `.github/workflows/tests.yml` | all | none | A step passed `GITHUB_TOKEN` in a `git fetch` URL after `bun install`, where an install script can read it. `fetch-depth: 0` already fetches `origin/main`, so no step needs the token. A private repo keeps `contents: read` for checkout (#14). |

### Notes for the templates

- `make bench-check` runs on the developer machine, not in CI. Shared runners are noisier than the 10% gate. It compares the lowest mean latency of each side.
- vitest 5 gives `bench` as a test-context fixture, not as a top-level export.
- osv-scanner v2.7.1 needs Go 1.27.3 or later. CI uses Go 1.27.4.
- `go run ...@version` for osv-scanner and gitleaks compiles on each CI run and is slow. A pinned release binary with a checksum is faster.
- zizmor `--pedantic` asks for a job `name`. If a branch rule requires a status check, the job name must equal that check name. Here it stays `tests`. While the job had the name "Run the checks", GitHub refused PR #13 (#15).
- Pinned versions: ESLint 10.16.0, typescript-eslint 8.74.0, eslint-plugin-eslint-comments 4.8.1, Prettier 3.10.1, vitest 5.1.2, knip 6.49.0, osv-scanner v2.7.1, gitleaks v8.30.1, zizmor 1.33.1, strict-checks v0.4.0.

