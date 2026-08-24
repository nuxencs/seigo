# Bun 1.4 frontend evaluation

Date: 2026-08-24

## Decision

Use Bun 1.4 selectively. Keep Vite as the frontend builder and development server for now.

Recommended next steps:

1. Run the existing frontend tests in normal local and CI checks.
2. Pilot Vite under the Bun runtime with `bunx --bun vite`.
3. Keep the exact `bun@1.4.0` pin during the pilot.
4. Reconsider a native Bun build after its Tailwind and development-server paths mature.

Do not replace Vite only to gain Bun's built-in React Compiler. The current native Bun path adds migration work, weakens the development proxy, and produced a larger build in a local trial.

## Repository state at evaluation time

- The root package declares `bun@1.4.0` and one `web` workspace.
- CI, the release workflow, and the Docker build also select Bun 1.4.0.
- Vite 8 builds React 19 and Tailwind CSS 4.3.3 into `internal/webui/dist`.
- Go embeds the generated hashed assets in the application binary.
- The Vite development server proxies `/api` to the Go service. It also rewrites `Origin`.
- Five frontend test files already used `bun:test`. No package script, Make target, or CI step ran them.
- `bun run dev` and `bun run build` do not make Vite use Bun. Bun respects Vite's `#!/usr/bin/env node` line unless the command uses `--bun`. See the [Bun runtime rules](https://bun.com/docs/runtime#bun) and the [official Vite guide](https://bun.com/guides/ecosystem/vite).

## Global package reuse

Bun has two features with similar names:

- The global cache stores downloaded package data for reuse.
- The Bun 1.4 global virtual store lets projects reuse installed package contents through symlinks.

The global virtual store applies when the project uses the `isolated` linker. It is not the default for an old project that retains a hoisted lockfile. New monorepos default to `isolated`. Bun documents an explicit setting:

```toml
[install]
linker = "isolated"
```

This repository has a workspace, `bun.lock` has `configVersion: 1`, and workspace packages link through `node_modules/.bun`. It already uses the isolated layout. Bun 1.4 therefore uses the global virtual store when it installs this project. A `bunfig.toml` entry would make the policy explicit, but it is not required to enable the current behavior.

This differs from `bun add --global`, which installs a package for direct global use.

The largest gain is for local machines with several projects. An ephemeral CI runner needs a restored Bun cache to reuse the data. The Docker build already caches its install layer when package manifests and `bun.lock` do not change.

Source: [Bun 1.4 global virtual store](https://bun.com/blog/bun-v1.4#global-virtual-store-up-to-7-faster-installs).

## Options

| Option | Value for seigo | Decision |
| --- | --- | --- |
| Run Vite under Bun | Small build startup gain. Keeps the existing Vite plugins and proxy. | Pilot now. |
| Add frontend tests to normal checks | Covers 16 existing tests that CI currently skips. | Adopt now. |
| Use `bun test --changed` | Fast focused checks during development. | Offer as a local command. |
| Use `bun test --parallel` | Useful after the test suite grows. Current suite is already below 0.1 seconds. | Defer. |
| Use `bun audit` and `bun dedupe --check` | Low-cost dependency checks. The current lockfile is clean. | Use for maintenance or a scheduled check. |
| Replace Vite with `Bun.build()` | Enables the native React Compiler and Bun metafiles. Requires new build and proxy code. | Defer. |
| Replace Vite dev server | Removes the current direct proxy configuration and Origin rewrite. | Do not adopt now. |
| Use `Bun.WebView` for end-to-end tests | No extra browser package on macOS, but the API is experimental and has platform-specific backends. | Do not make it the test foundation. |
| Create one standalone HTML file | Simple artifact, but removes independent asset caching and duplicates a problem Go embedding already solves. | Reject for normal deployment. |

## Immediate improvements

### 1. Run the frontend tests

The clearest improvement is to expose a frontend test script and include it in Make and CI. Bun 1.4 adds isolation, process parallelism, changed-file selection, timings, and sharding. See the [`bun test` release notes](https://bun.com/blog/bun-v1.4#bun-test).

Use plain `bun test web/tests` or `bun test web/tests --isolate` now. The suite is too small for parallel execution to have material value. Use `bun test --changed=main` as a local focused check. Add `--parallel` and timing data only when test duration becomes a real problem.

This change is more important than changing the bundler because CI currently does not execute any frontend tests.

### 2. Pilot Vite under Bun

Use Bun as the runtime for the existing Vite CLI:

```json
{
  "scripts": {
    "dev": "bunx --bun vite",
    "build": "tsc -b && bunx --bun vite build"
  }
}
```

A three-run warm local trial reduced Vite-only production build time from 0.29 seconds with Node to 0.21 to 0.22 seconds with Bun. The generated asset sizes were the same. This is a small improvement because the complete type-check and build command takes about 2.32 seconds.

Treat this as a pilot. A single development-server sample used more memory under Bun than Node, so the local evidence does not support a memory-saving claim. Bun's release data shows that Bun 1.4 reduced Vite memory use compared with Bun 1.3, not that it beats Node in every repository. See the [Bun 1.4 memory results](https://bun.com/blog/bun-v1.4#memory-usage).

Check development HMR, the `/api` proxy, production output, and browser behavior before making this the default. Bun 1.4 changed how Bun behaves when it is invoked as `node`, including environment-file loading. Vite loads its own environment files, but any added Node scripts need a separate check. See the [Bun 1.4 upgrade notes](https://bun.com/blog/bun-v1.4#upgrading-to-14).

### 3. Use the package maintenance commands as checks

Local results:

- `bun audit`: no vulnerabilities across 224 packages.
- `bun dedupe --check`: no duplicates across 243 packages.

Bun 1.4 adds `bun audit fix`, `bun dedupe`, and `bun prune`. `bun audit fix --dry-run` can prepare a security update without applying it. `bun dedupe --check` can fail CI when compatible duplicates enter the lockfile. See the [`bun install` release section](https://bun.com/blog/bun-v1.4#bun-install).

These commands improve dependency maintenance. They do not change browser runtime behavior. Prefer a scheduled audit if registry availability should not block every pull request.

## Why a native Bun build should wait

Bun 1.4 has useful frontend build features:

- A built-in React Compiler with `reactCompiler: true` or `--react-compiler`.
- Barrel import optimization.
- Browser package remap fixes.
- Improved large-graph code splitting.
- `metafile` and Markdown bundle reports.

The React Compiler is stable and can reduce avoidable React renders. React recommends careful testing during adoption. See the [React Compiler introduction](https://react.dev/learn/react-compiler/introduction) and the [Bun 1.4 build features](https://bun.com/blog/bun-v1.4#bun-build).

The current application has about 45 component-like functions and only five manual memoization calls. A compiler pilot could be useful, but it should include runtime profiling. Build output size alone does not show its runtime value.

The native migration has concrete costs:

- The root-relative `/src/main.tsx` HTML entry needs a Bun-compatible path.
- Tailwind requires `bun-plugin-tailwind` and the `Bun.build()` JavaScript API. Bun's CLI does not accept build plugins.
- The tested `bun-plugin-tailwind@0.1.2` emitted Tailwind 4.1.14 output while this repository uses Tailwind 4.3.3.
- Bun's static development server has no equivalent for the current Vite API proxy and Origin rewrite.
- Bun documents the HTML and static asset path as work in progress. It lists missing configuration for CORS, headers, and asset handling.
- Bun's bundler does not replace `tsc` type checking.
- Bun and Vite have different default browser targets. A migration changes the browser support contract unless targets are set explicitly.

Sources: [HTML and static sites](https://bun.com/docs/bundler/html-static), [Bun bundler](https://bun.com/docs/bundler), [Bun CSS targets](https://bun.com/docs/bundler/css), and [Vite build targets](https://vite.dev/config/build-options).

### Local production output comparison

The trial used minification and code splitting. Sizes exclude source maps and include fonts and other emitted assets.

| Builder | Raw bytes | Gzip bytes | Difference from Vite |
| --- | ---: | ---: | ---: |
| Vite 8.2.2 | 797,059 | 298,150 | Baseline |
| Bun 1.4, no React Compiler | 1,092,171 | 369,764 | +37% raw, +24% gzip |
| Bun 1.4, React Compiler | 1,143,947 | 394,636 | +44% raw, +32% gzip |

Bun inlined three WOFF2 fonts into CSS in this trial. Vite emitted them as separate cacheable assets. The Bun result is valid, but it is not a better fit for the current embedded web application without further tuning.

Native Bun bundling took about 0.17 to 0.37 seconds. Vite bundling took about 0.21 to 0.29 seconds. This does not establish a useful build-speed gain. TypeScript checking remains required and dominates the complete command.

## Browser testing

Bun 1.4 can run Playwright and adds `Bun.WebView`.

Use Playwright if the project adds end-to-end browser tests. Bun 1.4 supports the Playwright runner and UI. `Bun.WebView` is experimental, uses system WebKit by default on macOS, and uses an installed Chromium-family browser elsewhere. Those differences are not a strong base for cross-platform product tests.

Sources: [Bun 1.4 Playwright support](https://bun.com/blog/bun-v1.4#playwright) and [`Bun.WebView`](https://bun.com/docs/runtime/webview).

## Rollout sequence

1. Add the current frontend tests to package scripts, Make, and CI.
2. Change only the Vite invocation to `bunx --bun vite` on a branch.
3. Verify HMR, API requests, login, lazy routes, CSS, fonts, production embedding, and the Docker build.
4. Keep the exact Bun version pin. Bun 1.4 was released on 2026-08-20 and contains a large runtime rewrite.
5. Recheck native Bun bundling after the Tailwind plugin matches the repository's Tailwind version and the static server has a direct proxy solution.
6. If React render cost becomes measurable, compare the native React Compiler with the supported Vite React Compiler integration before selecting a builder.

## Implemented follow-up

Implemented on 2026-08-24:

- Vite, TypeScript, and ESLint now run under Bun through `bunx --bun`.
- The frontend test suite now uses an explicit package script with test-file isolation.
- Root package scripts, Make, and CI now run the frontend tests.
- Make and CI now check the lockfile with `bun dedupe --check`.
- Complete verification paths no longer run TypeScript twice before the frontend build.
- The source-build instructions now include the frontend tests.
- The local Docker build could not run because the Docker daemon was unavailable. CI retains the Docker build gate.

## Verification record

- `bun --version`: 1.4.0.
- Current `bun run build`: passed.
- `bun test web/tests`: 16 passed across five files.
- `bun test web/tests --isolate`: passed.
- `bun test web/tests --parallel=4`: passed.
- Vite production build under Node: passed.
- Vite production build under Bun: passed.
- Native Bun production builds with and without React Compiler: passed in an isolated temporary directory.
- `bun audit`: passed, no vulnerabilities.
- `bun dedupe --check`: passed, no duplicates.

## Primary sources

- [Bun 1.4 release notes](https://bun.com/blog/bun-v1.4)
- [Bun runtime and `--bun`](https://bun.com/docs/runtime#bun)
- [Bun with Vite](https://bun.com/guides/ecosystem/vite)
- [Bun HTML and static sites](https://bun.com/docs/bundler/html-static)
- [Bun bundler](https://bun.com/docs/bundler)
- [Bun WebView](https://bun.com/docs/runtime/webview)
- [React Compiler introduction](https://react.dev/learn/react-compiler/introduction)
- [Vite build targets](https://vite.dev/config/build-options)
