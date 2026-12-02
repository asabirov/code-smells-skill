---
name: strict-checks
description: Add, run and tune the strict checks of a Go or TypeScript repository. One `make check` runs the linters, architecture rules, size and complexity limits (the smell check), dead code, coverage, vulnerable dependencies, secrets and workflow safety, and `make bench-check` guards speed. Use when asked to add strict checks to a repository, run or fix `make check` or a smell check, set or lower smell limits, tune a rule that is too strict or too loose, review a pull request for code growth, or survey an unfamiliar repository. Not for the rules of back-end or front-end code. The backend skill has the database checks, and the frontend skill has the UI checks.
metadata:
  version: "0.4.0"
---

# Strict checks

The strict checks are automatic checks of a repository's code. `make check` runs all of them except the speed gate, which `make bench-check` runs. A failed check stops the merge. The skill folder holds the files:

- `templates/` has the passing configs for Go and TypeScript. `templates/README.md` lists the file of each check and the steps to apply them.
- `bin/smells` is the shared scanner of the smell check. [references/smell-check.md](references/smell-check.md) gives its commands, its rules and `.smells.json`.

| Check | What fails it |
| --- | --- |
| Linters | A lint or type error, or a suppression with no reason. |
| Architecture rules | An import that the repository's own rules forbid. |
| Size and complexity (smell check) | A function, file or package that grew past its limit or its cap. |
| Speed (`make bench-check`, not part of `make check`) | A benchmark more than 10% slower than the merge base. The Go gate also needs p < 0.05. |
| Dead code | Code that nothing reaches. |
| Coverage | Test coverage below the floor that the repository records. |
| Vulnerable dependencies | A dependency with a known vulnerability. |
| Secrets | A secret in the files or the git history. |
| Workflow safety | An unsafe GitHub workflow. |

## Add the checks

If the repository has no `make check`, do not add the checks on your own. Ask the owner whether to add them, through the channel that the session uses for owner decisions, such as a decision round. Say which checks apply to the repository and that old code must be fixed until they pass. Wait for the yes.

After the yes, follow `templates/README.md`. These rules apply:

- Copy the folder of the repository's language. Keep the pinned tool versions.
- Write the repository's own architecture rules. Do not copy the rules of another repository.
- Fix the findings. Do not add a baseline that hides old code, and do not weaken a rule to make a check pass. The smell check is the one exception: it records a cap for each existing hotspot.
- One check at a time, each in its own pull request, is permitted.

## Run the checks

- Run `make check` before you finish a change. Run `make bench-check` when you change a hot path.
- When a check fails, fix the code. Each suppression needs a reason that stands alone.
- If a tool is missing or a pin differs, install the pinned version. Do not skip the check.

## Tune the checks

- Tighten a limit when the code permits it: lower a smell cap after a refactor, and raise the coverage floor to the measured value, rounded down.
- A rule that is too strict or too loose is a finding. Record the rule, an example and the reason where the repository keeps its config notes. Loosen the rule only after the owner's yes, in its own change, with the reason next to the rule.
- Update a pinned tool version in its own change, and run `make check` on it.
