#!/usr/bin/env bash
# Prove that the Go template works on a real project. The script copies
# templates/go/ over a small Go module in a temporary folder and runs the
# template targets that need no network beyond the Go module cache.
#
# The template targets that are left out and why:
# - smell-check: needs the strict-checks skill installed, which make check
#   does not fetch (this repository runs bin/smells from its own checkout).
# - sql-check: needs sqlfluff through pipx, which make check does not fetch.
# - vuln-check: needs the OSV vulnerability database from the network.
# - actions-check: needs zizmor through pipx, which make check fetches only
#   when this repository has workflow files (it has none).
# - bench-check: the full speed gate; it is not part of check, and it is slow.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

proj="$tmp/project"
mkdir -p "$proj"
# gitleaks reads the git history, so the fixture is a git repository. It has
# no commit; gitleaks scans the working tree and reports zero commits.
git init -q "$proj"

cat >"$proj/go.mod" <<'EOF'
module example.com/templatecheck

go 1.24
EOF

cat >"$proj/main.go" <<'EOF'
// Package main is the fixture module for the Go template check.
package main

import "fmt"

func main() {
	fmt.Println(Add(1, 2))
	fmt.Println(Sign(-1))
}

// Add returns the sum of two integers.
func Add(a, b int) int {
	return a + b
}

// Sign returns -1, 0 or 1 for a negative, zero or positive n.
func Sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	default:
		return 0
	}
}
EOF

cat >"$proj/main_test.go" <<'EOF'
package main

import "testing"

func TestAdd(t *testing.T) {
	if got := Add(2, 3); got != 5 {
		t.Fatalf("Add(2, 3) = %d, want 5", got)
	}
}

func TestSign(t *testing.T) {
	for _, c := range []struct {
		in   int
		want int
	}{
		{-1, -1},
		{0, 0},
		{1, 1},
	} {
		if got := Sign(c.in); got != c.want {
			t.Fatalf("Sign(%d) = %d, want %d", c.in, got, c.want)
		}
	}
}
EOF

cp -R "$root/templates/go/." "$proj/"

cd "$proj"
make test test-race lint arch coverage-check deadcode-check secrets-check bench-check-test
