// The validation rules of the speed gate. They live apart from the entry
// script, so the tests can cover them without running the benchmark.

// parseRuns reads BENCH_RUNS and rejects anything that is not a positive integer.
export function parseRuns(value: string | undefined): number {
  const runs = Number(value ?? "3");
  if (!Number.isInteger(runs) || runs <= 0) {
    throw new Error("BENCH_RUNS must be a positive integer");
  }
  return runs;
}

// missingResults names each side that gave no benchmark result.
export function missingResults(
  head: Map<string, number>,
  base: Map<string, number>,
): string[] {
  const missing: string[] = [];
  if (head.size === 0) missing.push("the head benchmark gave no result");
  if (base.size === 0) missing.push("the merge-base benchmark gave no result");
  return missing;
}
