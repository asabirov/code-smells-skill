#!/usr/bin/env bash
# Pure checks for scripts/bench-check.sh.

# benchcheck_removed_names HEAD_FILE BASE_FILE prints names that exist at the
# base but not at HEAD. Both files must be sorted.
benchcheck_removed_names() {
	comm -13 "$1" "$2"
}

# benchcheck_benchmark_names FILE prints full benchmark names from Go output.
# It removes only the CPU suffix that Go adds to each result row.
benchcheck_benchmark_names() {
	awk '
		$1 ~ /^Benchmark/ {
			name = $1
			sub(/-[0-9]+$/, "", name)
			print name
		}
	' "$1" | sort -u
}

# benchcheck_has_secop NAME CSV exits 0 when CSV has a complete sec/op row for
# NAME. benchstat drops the leading "Benchmark" from benchmark names.
benchcheck_has_secop() {
	local name="$1" csv="$2"
	awk -F',' -v n="$name" '
		BEGIN { sub(/^Benchmark/, "", n) }
		$2 == "sec/op" { in_time = 1; next }
		$2 ~ /B\/op|allocs\/op|MB\/s/ { in_time = 0; next }
		in_time && ($1 == n || index($1, n "-") == 1 || index($1, n "/") == 1) && $6 != "" && $7 != "" { found = 1; exit }
		END { exit found ? 0 : 1 }
	' "$csv"
}
