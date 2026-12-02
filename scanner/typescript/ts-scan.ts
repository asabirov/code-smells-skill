// Measures the TypeScript files named on stdin (a JSON array), relative to the project
// folder given as the only argument, for the scanner: file lines, function lines that
// hold code (comment and blank lines do not count), branch complexity, local imports,
// and lines and groups of identical runs of 100 tokens. A file with a syntax error
// fails the scan. Uses the compiler that the bun.lock next to this file pins, so the
// numbers do not drift.
import ts from "typescript";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";

const WINDOW = 100;
const K = ts.SyntaxKind;
const BRANCHES = new Set([
  K.IfStatement,
  K.ForStatement,
  K.ForInStatement,
  K.ForOfStatement,
  K.WhileStatement,
  K.DoStatement,
  K.CatchClause,
  K.CaseClause,
  K.ConditionalExpression,
]);
const LOGICAL = new Set([
  K.AmpersandAmpersandToken,
  K.BarBarToken,
  K.QuestionQuestionToken,
]);

export interface Fn {
  name: string;
  lines: number;
  complexity: number;
}

export interface Token {
  text: string;
  line: number;
  last: number;
}

export interface MeasuredFile {
  file: string;
  lines: number;
  functions: Fn[];
  imports: string[];
  tokens: Token[];
}

export function physicalLines(raw: string): number {
  return raw.split("\n").length - (raw.endsWith("\n") ? 1 : 0);
}

export function lineOf(s: ts.SourceFile, pos: number): number {
  return s.getLineAndCharacterOfPosition(pos).line + 1;
}

// A callback is named after the call it is passed to, plus the call's first string
// argument when it has one: test("sends"), addEventListener("click").
export function calleeName(
  call: ts.CallExpression | ts.NewExpression,
  s: ts.SourceFile,
): string {
  const callee = call.expression;
  const name = ts.isPropertyAccessExpression(callee)
    ? callee.name.text
    : callee.getText(s);
  const first = call.arguments?.[0];
  return first && ts.isStringLiteralLike(first)
    ? `${name}(${JSON.stringify(first.text)})`
    : name;
}

export function nameOf(n: ts.SignatureDeclaration, s: ts.SourceFile): string {
  if (ts.isConstructorDeclaration(n)) return "constructor";
  if (n.name) return n.name.getText(s);
  let p = n.parent;
  while (ts.isParenthesizedExpression(p)) p = p.parent;
  if (
    ts.isVariableDeclaration(p) ||
    ts.isPropertyAssignment(p) ||
    ts.isPropertyDeclaration(p)
  ) {
    return p.name.getText(s);
  }
  if (ts.isBinaryExpression(p) && p.operatorToken.kind === K.EqualsToken)
    return p.left.getText(s);
  if (ts.isCallExpression(p) || ts.isNewExpression(p)) return calleeName(p, s);
  return "anonymous";
}

// Branches in the function itself; nested functions are measured on their own.
export function complexity(fn: ts.Node): number {
  let n = 1;
  const count = (x: ts.Node) => {
    if (x !== fn && ts.isFunctionLike(x)) return;
    if (BRANCHES.has(x.kind)) n++;
    if (ts.isBinaryExpression(x) && LOGICAL.has(x.operatorToken.kind)) n++;
    ts.forEachChild(x, count);
  };
  count(fn);
  return n;
}

export function resolveImport(
  file: string,
  spec: string,
  known: Set<string>,
): string | undefined {
  if (!spec.startsWith(".")) return undefined;
  const base = join(dirname(file), spec);
  return [
    base,
    `${base}.ts`,
    `${base}.tsx`,
    `${base}/index.ts`,
    `${base}/index.tsx`,
  ].find((c) => known.has(c));
}

export function measure(
  file: string,
  known: Set<string>,
  syntaxErrors: string[],
): MeasuredFile {
  const raw = readFileSync(file, "utf8");
  const s = ts.createSourceFile(file, raw, ts.ScriptTarget.Latest, true);
  // The parser recovers from syntax errors; its diagnostics are the only sign of them.
  for (const d of (s as unknown as { parseDiagnostics: ts.Diagnostic[] })
    .parseDiagnostics) {
    const at = d.start === undefined ? "" : `:${String(lineOf(s, d.start))}`;
    syntaxErrors.push(
      `${file}${at}: ${ts.flattenDiagnosticMessageText(d.messageText, "\n")}`,
    );
  }
  const toks = tokens(s);
  // A line holds code when a token covers it; comments are trivia and make no tokens.
  const code = new Set(
    toks.flatMap((t) =>
      Array.from({ length: t.last - t.line + 1 }, (_, i) => t.line + i),
    ),
  );
  const functions: Fn[] = [];
  const imports = new Set<string>();
  const seen = new Map<string, number>();
  const visit = (n: ts.Node, parent: string) => {
    let scope = parent;
    if (ts.isFunctionLike(n) && "body" in n && n.body) {
      scope = parent ? `${parent}/${nameOf(n, s)}` : nameOf(n, s);
      const count = (seen.get(scope) ?? 0) + 1;
      seen.set(scope, count);
      if (count > 1) scope = `${scope}#${String(count)}`;
      let lines = 0;
      for (let l = lineOf(s, n.getStart(s)); l <= lineOf(s, n.end); l++)
        if (code.has(l)) lines++;
      functions.push({ name: scope, lines, complexity: complexity(n) });
    }
    if (ts.isImportDeclaration(n) && ts.isStringLiteral(n.moduleSpecifier)) {
      const target = resolveImport(file, n.moduleSpecifier.text, known);
      if (target) imports.add(target);
    }
    ts.forEachChild(n, (c) => {
      visit(c, scope);
    });
  };
  visit(s, "");
  return {
    file,
    lines: physicalLines(raw),
    functions,
    imports: [...imports].sort(),
    tokens: toks,
  };
}

// The leaves of the parsed tree, in order. The parser knows where a template literal
// ends, which a raw token scanner does not after a substitution. Doc comments are nodes
// in the tree, not code, so they are skipped.
export function tokens(s: ts.SourceFile): Token[] {
  const out: Token[] = [];
  const walk = (n: ts.Node) => {
    if (n.kind >= K.FirstJSDocNode && n.kind <= K.LastJSDocNode) return;
    const kids = n.getChildren(s);
    const start = n.getStart(s);
    if (kids.length > 0) kids.forEach(walk);
    else if (start < n.end)
      out.push({
        text: n.getText(s),
        line: lineOf(s, start),
        last: lineOf(s, n.end),
      });
  };
  walk(s);
  return out;
}

// A span is one run of WINDOW tokens: its file, its first and last line, and the
// window's hash.
export type Span = [string, number, number, bigint];

// collectWindows maps each run of WINDOW tokens to the spans that hold it. One span per
// window, whatever file it is in, so an identical run in two files shares a key.
function collectWindows(files: { file: string; tokens: Token[] }[]): {
  windows: Map<bigint, number[]>;
  spans: Span[];
} {
  const windows = new Map<bigint, number[]>();
  const spans: Span[] = [];
  for (const { file, tokens } of files) {
    for (let i = 0; i + WINDOW <= tokens.length; i++) {
      const key = Bun.hash(
        tokens
          .slice(i, i + WINDOW)
          .map((t) => t.text)
          .join("\0"),
      );
      windows.set(key, [...(windows.get(key) ?? []), spans.length]);
      const first = tokens[i];
      const last = tokens[i + WINDOW - 1];
      if (first === undefined || last === undefined)
        throw new Error("token window ran past the file");
      spans.push([file, first.line, last.line, key]);
    }
  }
  return { windows, spans };
}

// Lines of each file inside a run of WINDOW tokens that appears more than once, and the
// groups those runs form. Overlapping repeated windows in a file join one copy, and
// copies of the same windows join one group, named by a hash of the group's windows.
export function duplicates(files: { file: string; tokens: Token[] }[]): {
  duplicates: Record<string, number>;
  groups: { hash: string; files: string[]; copies: number }[];
} {
  const { windows, spans } = collectWindows(files);
  // span returns window i. The loops keep i in range, and the check states that fact.
  const span = (i: number): Span => {
    const w = spans[i];
    if (w === undefined) throw new Error(`no token window at ${String(i)}`);
    return w;
  };
  const parent = spans.map((_, i) => i);
  const root = (i: number): number => {
    const p = parent[i];
    if (p === undefined) throw new Error(`no union parent at ${String(i)}`);
    return p === i ? i : (parent[i] = root(p));
  };
  const repeated = (i: number) => (windows.get(span(i)[3]) ?? []).length > 1;
  for (const same of windows.values()) {
    const head = same[0];
    if (head === undefined) continue;
    for (const i of same) parent[root(i)] = root(head);
  }
  for (let i = 1; i < spans.length; i++) {
    if (span(i)[0] === span(i - 1)[0] && repeated(i) && repeated(i - 1))
      parent[root(i)] = root(i - 1);
  }
  return coverGroups(spans, span, repeated, root);
}

// coverGroups counts the lines each file holds inside a repeated window, and builds the
// groups of spans that repeat together.
function coverGroups(
  spans: Span[],
  span: (i: number) => Span,
  repeated: (i: number) => boolean,
  root: (i: number) => number,
): {
  duplicates: Record<string, number>;
  groups: { hash: string; files: string[]; copies: number }[];
} {
  const covered = new Map<string, Set<number>>();
  const groups = new Map<
    number,
    { keys: Set<bigint>; files: string[]; copies: number }
  >();
  for (let i = 0; i < spans.length; i++) {
    if (!repeated(i)) continue;
    const [file, first, last, key] = span(i);
    const lines = covered.get(file) ?? new Set<number>();
    for (let l = first; l <= last; l++) lines.add(l);
    covered.set(file, lines);
    const g = groups.get(root(i)) ?? { keys: new Set(), files: [], copies: 0 };
    g.keys.add(key);
    g.files.push(file);
    if (i === 0 || span(i - 1)[0] !== file || !repeated(i - 1)) g.copies++;
    groups.set(root(i), g);
  }
  return {
    duplicates: Object.fromEntries(
      [...covered].sort().map(([f, lines]) => [f, lines.size]),
    ),
    groups: [...groups.values()].map((g) => ({
      hash: Bun.hash([...g.keys].sort().join(","))
        .toString(16)
        .padStart(16, "0"),
      files: g.files,
      copies: g.copies,
    })),
  };
}

async function main(): Promise<void> {
  // Bun starts outside the project, so the project's bunfig.toml and .env are not loaded.
  const root = process.argv[2];
  if (root === undefined) {
    process.stderr.write("usage: ts-scan.ts <project-dir>\n");
    process.exit(2);
  }
  process.chdir(root);
  const paths = JSON.parse(await Bun.stdin.text()) as string[];
  const known = new Set(paths);
  const syntaxErrors: string[] = [];
  const measured = paths.map((p) => measure(p, known, syntaxErrors));
  if (syntaxErrors.length > 0) {
    process.stderr.write(
      `cannot measure files with syntax errors:\n${syntaxErrors.join("\n")}\n`,
    );
    process.exit(1);
  }
  const result = {
    typescript: ts.version,
    files: measured.map(({ file, lines, functions, imports }) => ({
      file,
      lines,
      functions,
      imports,
    })),
    ...duplicates(measured),
  };
  process.stdout.write(JSON.stringify(result));
}

if (import.meta.main) {
  await main();
}
