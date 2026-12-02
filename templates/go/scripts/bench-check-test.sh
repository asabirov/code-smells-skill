#!/usr/bin/env bash
# Tests for the pure checks in scripts/bench-check.sh.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=scripts/benchcheck-lib.sh
. "$root/scripts/benchcheck-lib.sh"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

printf 'BenchmarkKeep\n' >"$tmp/head-names.txt"
printf 'BenchmarkKeep\nBenchmarkOld\n' >"$tmp/base-names.txt"
removed="$(benchcheck_removed_names "$tmp/head-names.txt" "$tmp/base-names.txt")"
if [ "$removed" != "BenchmarkOld" ]; then
	echo "FAIL: removed benchmark not detected, got '$removed'" >&2
	exit 1
fi

cat >"$tmp/base-sub-benchmarks.txt" <<'EOF'
BenchmarkLookup/small-8  1  100 ns/op
BenchmarkLookup/large-8  1  200 ns/op
EOF
cat >"$tmp/head-sub-benchmarks.txt" <<'EOF'
BenchmarkLookup/small-8  1  100 ns/op
EOF
base_names="$(benchcheck_benchmark_names "$tmp/base-sub-benchmarks.txt")"
head_names="$(benchcheck_benchmark_names "$tmp/head-sub-benchmarks.txt")"
removed="$(benchcheck_removed_names <(printf '%s\n' "$head_names") <(printf '%s\n' "$base_names"))"
if [ "$removed" != "BenchmarkLookup/large" ]; then
	echo "FAIL: removed sub-benchmark not detected, got '$removed'" >&2
	exit 1
fi

repo="$tmp/sub-benchmark-gate"
mkdir -p "$repo/scripts"
cp "$root/scripts/bench-check.sh" "$root/scripts/benchcheck-lib.sh" "$repo/scripts/"
cd "$repo"
git init -q
git config user.email bench-check@example.invalid
git config user.name bench-check
printf 'module example.com/benchcheck\n\ngo 1.24\n' >go.mod
cat >lookup_test.go <<'EOF'
package benchcheck

import "testing"

func BenchmarkLookup(b *testing.B) {
	b.Run("small", func(b *testing.B) {})
	b.Run("large", func(b *testing.B) {})
}
EOF
git add .
git commit -qm base
git branch base
cat >lookup_test.go <<'EOF'
package benchcheck

import "testing"

func BenchmarkLookup(b *testing.B) {
	b.Run("small", func(b *testing.B) {})
}
EOF
git add lookup_test.go
git commit -qm head
if BENCH_BASE_BRANCH=base bash ./scripts/bench-check.sh >"$tmp/gate.out" 2>"$tmp/gate.err"; then
	echo "FAIL: removed sub-benchmark passed the gate" >&2
	exit 1
fi
if ! grep -qxF 'bench-check: benchmark removed at HEAD: BenchmarkLookup/large' "$tmp/gate.err"; then
	echo "FAIL: removed sub-benchmark did not report its full name" >&2
	exit 1
fi
cd "$root"

cat >"$tmp/complete.csv" <<'EOF'
,base.txt,,head.txt,,,
,sec/op,CI,sec/op,CI,vs base,P
Keep-1,1e-06,∞,2e-06,∞,~,p=0.900 n=10
EOF
benchcheck_has_secop "BenchmarkKeep" "$tmp/complete.csv"

cat >"$tmp/sub-benchmark.csv" <<'EOF'
,base.txt,,head.txt,,,
,sec/op,CI,sec/op,CI,vs base,P
Keep/child-1,1e-06,∞,2e-06,∞,~,p=0.900 n=10
EOF
benchcheck_has_secop "BenchmarkKeep" "$tmp/sub-benchmark.csv"

cat >"$tmp/missing.csv" <<'EOF'
,base.txt,,head.txt,,,
,sec/op,CI,sec/op,CI,vs base,P
Other-1,1e-06,∞,2e-06,∞,~,p=0.900 n=10
EOF
if benchcheck_has_secop "BenchmarkKeep" "$tmp/missing.csv"; then
	echo "FAIL: missing sec/op row accepted" >&2
	exit 1
fi

cat >"$tmp/incomplete.csv" <<'EOF'
,base.txt,
,sec/op,CI
Keep-1,1e-06,∞
EOF
if benchcheck_has_secop "BenchmarkKeep" "$tmp/incomplete.csv"; then
	echo "FAIL: incomplete sec/op row accepted" >&2
	exit 1
fi

echo "bench-check tests passed"
