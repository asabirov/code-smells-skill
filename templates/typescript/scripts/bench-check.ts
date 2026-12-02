// The speed gate. It runs the main-path benchmark on the merge base and on
// the head, on this machine, in one session, so machine noise hits both sides
// alike. It fails when the head is more than 10% slower than the base.
//
// Noise: each side runs BENCH_RUNS times and the gate compares the lowest
// mean latency of each benchmark. Noise only makes a run slower, never faster,
// so the lowest run is the one least affected by it. The 10% bar sits far
// above the run-to-run spread that vitest reports for one run.
import { execFileSync } from "node:child_process";
import {
  cpSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { missingResults, parseRuns } from "./bench-gate.ts";

interface TaskResult {
  name: string;
  latency: { mean: number };
}
interface JsonReport {
  testResults: {
    assertionResults: { benchmarks: { tasks: TaskResult[] }[] }[];
  }[];
}

const root = process.cwd();
const threshold = 10;

function run(command: string, args: string[], cwd = root): void {
  execFileSync(command, args, { cwd, stdio: ["ignore", "ignore", "inherit"] });
}

function read(cwd: string, args: string[]): string {
  const command = args[0];
  if (command === undefined) throw new Error("read needs a command");
  return execFileSync(command, args.slice(1), { cwd, encoding: "utf8" });
}

// reportMeans returns the lowest mean latency, in milliseconds, per benchmark.
function reportMeans(path: string): Map<string, number> {
  const report = JSON.parse(readFileSync(path, "utf8")) as JsonReport;
  const means = new Map<string, number>();
  for (const suite of report.testResults) {
    for (const assertion of suite.assertionResults) {
      for (const benchmark of assertion.benchmarks) {
        for (const task of benchmark.tasks) {
          const known = means.get(task.name);
          if (known === undefined || task.latency.mean < known)
            means.set(task.name, task.latency.mean);
        }
      }
    }
  }
  return means;
}

// measure runs the benchmark in dir and keeps the lowest mean per benchmark.
function measure(
  runs: number,
  dir: string,
  reportPath: string,
): Map<string, number> {
  const lowest = new Map<string, number>();
  for (let i = 0; i < runs; i++) {
    run(
      join(root, "node_modules", ".bin", "vitest"),
      ["bench", "--reporter", "json", "--outputFile", reportPath, "--no-color"],
      dir,
    );
    for (const [name, mean] of reportMeans(reportPath)) {
      const known = lowest.get(name);
      if (known === undefined || mean < known) lowest.set(name, mean);
    }
  }
  return lowest;
}

function main(): void {
  let runs: number;
  try {
    runs = parseRuns(process.env["BENCH_RUNS"]);
  } catch (error) {
    console.error(`bench-check: ${(error as Error).message}`);
    process.exit(1);
  }

  const base = read(root, ["git", "merge-base", "HEAD", "origin/main"]).trim();
  if (base === "") {
    console.error(
      "bench-check: no merge base with origin/main; run: git fetch origin",
    );
    process.exit(1);
  }

  const work = mkdtempSync(join(tmpdir(), "bench-check-"));
  const baseDir = join(work, "base");
  let added = false;
  let failed = false;
  try {
    run("git", ["worktree", "add", "--detach", baseDir, base]);
    added = true;
    // The benchmark lives on the head, so it runs on both sides with the same
    // harness; the code under it is the base's.
    cpSync(join(root, "bench"), join(baseDir, "bench"), { recursive: true });
    symlinkSync(
      join(root, "node_modules"),
      join(baseDir, "node_modules"),
      "dir",
    );

    const head = measure(runs, root, join(work, "head-report.json"));
    const baseMeans = measure(runs, baseDir, join(work, "base-report.json"));

    for (const message of missingResults(head, baseMeans)) {
      console.error(`bench-check: ${message}`);
      failed = true;
    }

    console.log(
      "benchmark                              base ms   head ms   change",
    );
    for (const [name, headMean] of [...head].sort()) {
      const baseMean = baseMeans.get(name);
      if (baseMean === undefined) {
        console.error(`bench-check: ${name} has no result on the merge base`);
        failed = true;
        continue;
      }
      const change = ((headMean - baseMean) / baseMean) * 100;
      console.log(
        `${name.padEnd(40)} ${baseMean.toFixed(3).padStart(8)} ${headMean
          .toFixed(3)
          .padStart(8)} ${change >= 0 ? "+" : ""}${change.toFixed(1)}%`,
      );
      if (change > threshold) {
        console.error(
          `bench-check: ${name} is ${change.toFixed(1)}% slower than the merge base; the limit is ${String(threshold)}%`,
        );
        failed = true;
      }
    }
  } finally {
    if (added) run("git", ["worktree", "remove", "--force", baseDir]);
    rmSync(work, { recursive: true, force: true });
  }
  if (failed) process.exit(1);
}

if (import.meta.main) main();
