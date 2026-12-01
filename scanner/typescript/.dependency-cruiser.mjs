/**
 * The architecture of scanner/typescript, checked by dependency-cruiser.
 *
 * Entries: ts-scan.ts is the scanner's TypeScript entry; scanner/typescript.go
 * runs it as a bun script with the file list on stdin. ts-scan.test.ts is the
 * entry of `bun test`. Both have no importer by design, so the no-orphans rule
 * exempts them.
 *
 * ts-scan.ts may import only the TypeScript compiler and Node built-ins, so a
 * user install (`bun install --production`) holds everything the scanner needs
 * at runtime and no dev tool.
 *
 * @type {import("dependency-cruiser").IConfiguration}
 */
export default {
  forbidden: [
    {
      name: "no-circular",
      severity: "error",
      from: {},
      to: { circular: true },
    },
    {
      name: "no-orphans",
      severity: "error",
      from: {
        orphan: true,
        pathNot: "^(ts-scan\\.ts|ts-scan\\.test\\.ts)$",
      },
      to: {},
    },
    {
      name: "ts-scan-imports-only-typescript-and-node",
      comment:
        "ts-scan.ts is the scanner's TypeScript entry. It may import only the TypeScript compiler and Node built-ins, so a user install needs no dev tool. dependency-cruiser resolves `node:fs` to `fs` (dependencyType core) and `typescript` to its package entry under node_modules, so the rule allows core modules and the typescript package only.",
      severity: "error",
      from: { path: "^ts-scan\\.ts$" },
      to: {
        dependencyTypesNot: ["core"],
        pathNot: "^node_modules/typescript/",
      },
    },
  ],
  options: {
    doNotFollow: {
      path: "node_modules",
      dependencyTypes: [
        "npm",
        "npm-dev",
        "npm-optional",
        "npm-peer",
        "npm-bundled",
        "npm-no-pkg",
      ],
    },
    exclude: {
      path: "^(eslint\\.config\\.mjs|\\.dependency-cruiser\\.mjs)$",
    },
    tsPreCompilationDeps: true,
    tsConfig: {
      fileName: "tsconfig.json",
    },
  },
};
