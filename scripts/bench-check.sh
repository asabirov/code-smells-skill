#!/usr/bin/env bash
# Compare the scan benchmark on the merge base and HEAD with benchstat.
# It fails when any benchmark is more than 10% slower with p < 0.05.
#
# The base is the merge base of HEAD and the target branch. The target branch
# defaults to origin/main; a caller can override it with BENCH_BASE_BRANCH. In
# CI the PR base ref (github.base_ref) is the target, so the comparison still
# works on integration branches that are deleted after they merge.
#
# Both sides must run the same benchmark definition. The base side runs with
# HEAD's benchmark files copied into its worktree, so a comment-only edit to a
# benchmark file cannot hide a slowdown. When those files do not compile on the
# base, the base runs its own benchmark files and the two sides are compared by
# benchmark name instead. A benchmark that exists only at HEAD is not compared
# and is printed as skipped; every other failure to compare fails the gate.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$root"

# The Go module lives in scanner/, not at the repository root, so the benchmark
# runs from there.
bench_dir="scanner"

if [ -n "${GITHUB_BASE_REF:-}" ]; then
	base_branch="origin/${GITHUB_BASE_REF}"
else
	base_branch="${BENCH_BASE_BRANCH:-origin/main}"
fi
benchstat_version="${BENCHSTAT_VERSION:-v0.0.0-20261117185222-4febdb082b2c}"

base="$(git merge-base HEAD "$base_branch")"
tmp="$(mktemp -d)"
trap 'git worktree remove --force "$tmp/base" >/dev/null 2>&1 || true; rm -rf "$tmp"' EXIT

# benchmark_files REF prints the paths of test files that define a benchmark.
benchmark_files() {
	git grep -l '^func Benchmark' "$1" -- '*_test.go' | sed 's/^[^:]*://' || true
}
# benchmark_names REF prints the names of benchmarks defined at REF.
benchmark_names() {
	git grep -h '^func Benchmark' "$1" -- '*_test.go' | sed -n 's/^func \(Benchmark[^(]*\)(.*/\1/p' | sort -u || true
}
# run_benchmarks DIR OUT runs every benchmark in DIR and writes the go test
# output to OUT. A non-zero exit means the run failed.
run_benchmarks() {
	local dir="$1" out="$2"
	(
		cd "$dir/$bench_dir" || exit 1
		go test -run='^$' -bench=. -benchtime=1s -count=10 ./...
	) >"$out" 2>&1
}

git worktree add --detach "$tmp/base" "$base" >/dev/null

head_files="$(benchmark_files HEAD)"
base_files="$(benchmark_files "$base")"

# Both sides run HEAD's benchmark definition. Copy HEAD's benchmark files into
# the base worktree and drop the benchmark files that no longer exist at HEAD.
for f in $base_files; do
	if ! printf '%s\n' "$head_files" | grep -qxF "$f"; then
		rm -f "$tmp/base/$f"
	fi
done
for f in $head_files; do
	mkdir -p "$tmp/base/$(dirname "$f")"
	git show "HEAD:$f" >"$tmp/base/$f"
done

# Compile the base with HEAD's benchmark files. When they do not compile, the
# base runs its own benchmark files and the two sides compare by name.
if (cd "$tmp/base/$bench_dir" && go test -run='^$' ./... >/dev/null 2>&1); then
	mode="same-definition"
else
	mode="by-name"
	git worktree remove --force "$tmp/base" >/dev/null 2>&1 || true
	git worktree add --detach "$tmp/base" "$base" >/dev/null
fi
echo "bench-check: comparison mode: $mode"

if ! run_benchmarks "$tmp/base" "$tmp/base.txt"; then
	echo "bench-check: the base benchmarks failed to run" >&2
	cat "$tmp/base.txt" >&2
	exit 1
fi
if ! run_benchmarks "$root" "$tmp/head.txt"; then
	echo "bench-check: the HEAD benchmarks failed to run" >&2
	cat "$tmp/head.txt" >&2
	exit 1
fi

head_names="$(benchmark_names HEAD)"
base_names="$(benchmark_names "$base")"

if [ "$mode" = "same-definition" ]; then
	compare_names="$head_names"
else
	compare_names="$(comm -12 <(printf '%s\n' "$head_names") <(printf '%s\n' "$base_names"))"
	head_only="$(comm -23 <(printf '%s\n' "$head_names") <(printf '%s\n' "$base_names"))"
	for name in $head_only; do
		echo "bench-check: skip $name (exists only at HEAD)"
	done
fi

if [ -z "$compare_names" ]; then
	if [ -z "$base_names" ]; then
		echo "bench-check: the merge base has no benchmarks, so there is nothing to compare"
	else
		echo "bench-check: no benchmark exists on both sides, so there is nothing to compare"
	fi
	exit 0
fi

pattern="^($(printf '%s' "$compare_names" | paste -sd'|' -))-"

# Keep only the comparable benchmark lines on each side.
for side in base head; do
	awk -v pat="$pattern" '
		/^Benchmark/ { if ($0 ~ pat) print; next }
		{ print }
	' "$tmp/$side.txt" >"$tmp/$side-cmp.txt"
done

# A comparable benchmark must have at least one row on each side. Without this
# check, benchstat silently drops a benchmark that ran on only one side.
for name in $compare_names; do
	if ! grep -q "^${name}-" "$tmp/base-cmp.txt"; then
		echo "bench-check: no base rows for $name" >&2
		exit 1
	fi
	if ! grep -q "^${name}-" "$tmp/head-cmp.txt"; then
		echo "bench-check: no HEAD rows for $name" >&2
		exit 1
	fi
done

if ! go run golang.org/x/perf/cmd/benchstat@"$benchstat_version" -format csv "$tmp/base-cmp.txt" "$tmp/head-cmp.txt" >"$tmp/benchstat.txt" 2>"$tmp/benchstat-err.txt"; then
	echo "bench-check: benchstat failed to compare the benchmarks" >&2
	cat "$tmp/benchstat-err.txt" >&2
	exit 1
fi

# The sec/op table is the speed. A row fails only when it is a benchmark, not
# the geomean summary, and its delta is a slowdown over 10% with p < 0.05.
awk -F',' '
  $2 == "sec/op" { in_time = 1; next }
  $2 ~ /B\/op|allocs\/op|MB\/s/ { in_time = 0; next }
  in_time && $1 != "" && $1 != "geomean" && $6 ~ /^\+[0-9]+(\.[0-9]+)?%/ {
    s = $6
    sub(/^\+/, "", s)
    sub(/%$/, "", s)
    if (s + 0 > 10) {
      p = $7
      if (p ~ /^p=[0-9]/) {
        pv = p
        sub(/^p=/, "", pv)
        sub(/[ \t].*$/, "", pv)
        if (pv + 0 < 0.05) { slow = 1; print "slow:", $1, $6, $7 > "/dev/stderr" }
      }
    }
  }
  END { exit slow ? 1 : 0 }
' "$tmp/benchstat.txt"
