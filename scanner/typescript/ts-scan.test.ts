// Direct tests of ts-scan.ts functions. The scanner's Go tests exercise the whole
// process; these reach the measuring code directly, so a wrong count fails with a
// precise assertion instead of a full-scan diff.
import { describe, expect, test } from "bun:test";
import { mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import ts from "typescript";
import {
  complexity,
  duplicates,
  measure,
  physicalLines,
  resolveImport,
  tokens,
  type Token,
} from "./ts-scan";

const source = (code: string): ts.SourceFile =>
  ts.createSourceFile("t.ts", code, ts.ScriptTarget.Latest, true);

function firstFunction(code: string): ts.Node {
  const s = source(code);
  let found: ts.Node | undefined;
  const visit = (n: ts.Node) => {
    if (found) return;
    if (ts.isFunctionLike(n)) {
      found = n;
      return;
    }
    ts.forEachChild(n, visit);
  };
  visit(s);
  if (!found) throw new Error("no function in snippet");
  return found;
}

function complexityOf(code: string): number {
  return complexity(firstFunction(code));
}

describe("physicalLines", () => {
  test("counts lines without the trailing newline", () => {
    expect(physicalLines("a\nb\n")).toBe(2);
    expect(physicalLines("a\nb")).toBe(2);
    expect(physicalLines("a")).toBe(1);
    expect(physicalLines("")).toBe(1);
  });
});

describe("complexity", () => {
  test("starts at one for a plain function", () => {
    expect(complexityOf("function f() { return 1; }")).toBe(1);
  });

  test("counts each branch", () => {
    expect(
      complexityOf("function f() { if (a) { return 1; } return 2; }"),
    ).toBe(2);
    expect(
      complexityOf(
        "function f() { for (;;) {} while (a) {} do {} while (a); }",
      ),
    ).toBe(4);
    expect(complexityOf("function f() { return a ? b : c; }")).toBe(2);
  });

  test("counts logical operators", () => {
    expect(complexityOf("function f() { return a && b || c ?? d; }")).toBe(4);
  });

  test("ignores branches in nested functions", () => {
    expect(
      complexityOf("function f() { function g() { if (a) {} } return 1; }"),
    ).toBe(1);
  });
});

describe("tokens", () => {
  test("emits leaves for code", () => {
    expect(tokens(source("const x = 1;")).length).toBeGreaterThan(0);
  });

  test("skips doc comments and empty input", () => {
    expect(tokens(source("/** doc */"))).toEqual([]);
    expect(tokens(source("// line comment"))).toEqual([]);
  });
});

describe("resolveImport", () => {
  test("resolves relative specifiers the scanner knows", () => {
    expect(resolveImport("src/a.ts", "./b", new Set(["src/b.ts"]))).toBe(
      "src/b.ts",
    );
    expect(resolveImport("src/a.ts", "./b", new Set(["src/b/index.ts"]))).toBe(
      "src/b/index.ts",
    );
  });

  test("returns undefined for unknown or non-relative specifiers", () => {
    expect(resolveImport("src/a.ts", "./b", new Set([]))).toBeUndefined();
    expect(
      resolveImport("src/a.ts", "typescript", new Set([])),
    ).toBeUndefined();
  });
});

describe("duplicates", () => {
  const run = (
    file: string,
    text = "x",
  ): { file: string; tokens: Token[] } => ({
    file,
    tokens: Array.from({ length: 100 }, (_, i) => ({
      text,
      line: i + 1,
      last: i + 1,
    })),
  });

  test("finds a 100-token run shared by two files", () => {
    const res = duplicates([run("a.ts"), run("b.ts")]);
    expect(res.duplicates).toEqual({ "a.ts": 100, "b.ts": 100 });
    expect(res.groups).toHaveLength(1);
    expect(res.groups[0]).toMatchObject({ files: ["a.ts", "b.ts"], copies: 2 });
  });

  test("joins overlapping runs in one file into one copy", () => {
    const one = run("a.ts");
    one.tokens = one.tokens.concat(
      Array.from({ length: 100 }, (_, i) => ({
        text: "x",
        line: i + 101,
        last: i + 101,
      })),
    );
    const res = duplicates([one]);
    expect(res.duplicates).toEqual({ "a.ts": 200 });
    expect(res.groups).toHaveLength(1);
    expect(res.groups[0]?.copies).toBe(1);
  });

  test("reports nothing when no run repeats", () => {
    const unique = (file: string): { file: string; tokens: Token[] } => ({
      file,
      tokens: Array.from({ length: 100 }, (_, i) => ({
        text: `${file}:${String(i)}`,
        line: i + 1,
        last: i + 1,
      })),
    });
    const res = duplicates([unique("a.ts"), unique("b.ts")]);
    expect(res.duplicates).toEqual({});
    expect(res.groups).toEqual([]);
  });
});

describe("measure", () => {
  test("measures lines, functions, imports and branches", () => {
    const dir = mkdtempSync(join(tmpdir(), "ts-scan-"));
    const file = join(dir, "a.ts");
    writeFileSync(
      file,
      'import { b } from "./b";\nexport function f(x: number): number {\n  if (x > 0) return x;\n  return 0;\n}\n',
    );
    const known = new Set([file, join(dir, "b.ts")]);
    const errors: string[] = [];
    const m = measure(file, known, errors);
    expect(errors).toEqual([]);
    expect(m.lines).toBe(5);
    expect(m.imports).toEqual([join(dir, "b.ts")]);
    expect(m.functions).toEqual([{ name: "f", lines: 4, complexity: 2 }]);
  });

  test("names callbacks and variable functions", () => {
    const dir = mkdtempSync(join(tmpdir(), "ts-scan-"));
    const file = join(dir, "c.ts");
    writeFileSync(
      file,
      'const f = function () { return 1; };\ntest("sends", () => {});\n',
    );
    const m = measure(file, new Set([file]), []);
    expect(m.functions.map((fn) => fn.name)).toEqual(["f", 'test("sends")']);
  });

  test("records a syntax error instead of returning a count", () => {
    const dir = mkdtempSync(join(tmpdir(), "ts-scan-"));
    const file = join(dir, "broken.ts");
    writeFileSync(file, "function f( {\n");
    const errors: string[] = [];
    measure(file, new Set([file]), errors);
    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain("broken.ts");
  });
});
