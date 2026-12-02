/**
 * The architecture of this repository, checked by dependency-cruiser.
 *
 * Layers:
 * - fake-core/  base layer: the fake core, reusable in the browser (in-page mode)
 * - src/        client layer: the React app and the client protocol; it may use the fake core
 * - server.ts   server entry: serves the page and the fake core
 * - build.ts    build entry: bundles the page
 * - test/       tests; they may reach every layer
 *
 * The entries server.ts, build.ts, fake-core/serve.ts, src/main.tsx and the
 * test files have no importer by design; the no-orphans rule exempts them.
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
        pathNot: "^(src/main\\.tsx|fake-core/serve\\.ts|test/)",
      },
      to: {},
    },
    {
      name: "src-stays-in-the-client",
      comment:
        "src/ is the client. It may reach fake-core/ for the in-page core, but not the server, the build or the tests.",
      severity: "error",
      from: { path: "^src/" },
      to: { path: "^(server\\.ts|build\\.ts|test/)" },
    },
    {
      name: "fake-core-is-the-base-layer",
      comment:
        "fake-core/ may not reach the client, the server, the build or the tests.",
      severity: "error",
      from: { path: "^fake-core/" },
      to: { path: "^(src/|server\\.ts|build\\.ts|test/)" },
    },
    {
      name: "server-serves-only",
      comment:
        "server.ts serves the page and the fake core. It may not reach the client, the build or the tests.",
      severity: "error",
      from: { path: "^server\\.ts$" },
      to: { path: "^(src/|build\\.ts|test/)" },
    },
    {
      name: "build-builds-only",
      comment:
        "build.ts bundles the page. It may not reach the client, the core, the server or the tests.",
      severity: "error",
      from: { path: "^build\\.ts$" },
      to: { path: "^(src/|fake-core/|server\\.ts|test/)" },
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
