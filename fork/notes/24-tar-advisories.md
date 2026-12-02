# 24 — tar 8: the node-tar advisories of 2026-12-01/02

Date: 2026-12-02.

## What

`web-app/package.json` gets one more `resolutions` entry, `"tar": "^8.0.4"`.
In `web-app/yarn.lock`, `tar` 7.5.23 becomes **8.0.4**, and the packages
only tar 7 used leave the tree: `@isaacs/fs-minipass` 4.0.1, `chownr`
3.0.0, `minipass` 7.1.3 (the `^7.0.4` entry), `minizlib` 3.1.0,
`yallist` 5.0.0. Nothing else moves.

## Why

The UI audit of every server release (aursu/minio
`fork/releases/README.md`, check 2) found **20 advisories in `tar`
7.5.23** while preparing aursu.8: 19 high, 1 moderate, published
2026-12-01 (1) and 2026-12-02 (19). They are symlink and path escapes on
extraction and a stuck sync unpack: GHSA-25mm-r35j-6hgm,
GHSA-mhqm-9wj8-w7r4, GHSA-jmj2-9c5q-vw73, GHSA-hqgx-p3r3-2cfg,
GHSA-gvrf-jx37-rjv5, GHSA-6wwr-g865-f46r, GHSA-4pf9-5fpx-xmr6 and 13
more, all fixed only in tar 8 (`< 8.0.0`). The same console commit
(`d967c7d09`) gave no audit suggestions at aursu.7.

`tar` is in the production tree only through `node-gyp` 12.4.0:

- `react-pdf` → `pdfjs-dist` → `canvas` (an optional dependency of
  pdfjs-dist) → `node-gyp` → `tar`;
- `react-scripts` → … → `fsevents` → `node-gyp` → `tar`.

The built UI does not contain it: the 155 JS files of `web-app/build`
that the server embeds have no node-tar, node-gyp or native canvas code.
So this is a build-time exposure, not one of the shipped UI; the audit
still flags it, and the release checklist wants it clean.

## Why `tar` 8 through `resolutions`

- **No `node-gyp` depends on tar 8.** The newest, 13.1.0, still asks for
  `tar ^7.5.7`, so upgrading node-gyp does not help.
- **8.0.4, not 8.1.0:** Yarn's default `npmMinimalAgeGate` (1 day,
  `.yarnrc.yml`) refuses 8.0.5 and 8.1.0, published the same day. 8.0.4
  (2026-11-30) is past every advisory's range; the lockfile pins it until
  someone moves it.
- **`node-gyp` 12.4.0 cannot extract Node's headers with tar 8.**
  `lib/install.js:234` streams the headers tarball into
  `tar.extract({ strip, cwd, filter, onwarn })` without a file; tar 8
  throws `extract needs input or file` (measured: `node-gyp install`
  fails). node-gyp only runs here as canvas's fallback
  (`prebuild-install -r napi || node-gyp rebuild`) when the prebuilt
  N-API binary cannot be downloaded; install scripts are off for every
  other package (`enableScripts: false`), so fsevents never runs it. And
  canvas is optional: when its build fails, `yarn install` warns and
  goes on (measured with `npm_config_build_from_source=true`: exit 0,
  `YN0009 canvas couldn't be built`). What changes is that a canvas
  source build, which already needs Python, a C++ toolchain and Cairo,
  now also fails on the headers; Jest then runs without canvas, as it
  does on any machine without the native build.
- **Not taken:**
  - a Yarn patch of node-gyp to stream into `new tar.Unpack(...)`: it
    keeps a fallback nobody here uses, at the cost of carrying a patch of
    a third-party tool;
  - `node-gyp/tar` scoped to 7: it keeps the vulnerable tar;
  - removing canvas from the tree: Jest's jsdom loads it (`.yarnrc.yml`).

## Tests (build server, node:26.13.1-bookworm-slim, corepack 0.36.0, yarn 4.18.1)

- `yarn install`, then `yarn install --immutable`: pass.
- `yarn npm audit --recursive --environment production
  --no-deprecations`: **No audit suggestions** (20 before).
- canvas: the prebuilt binary is fetched and loads
  (`require("canvas").createCanvas` is a function).
- The CI's web-app checks: `check-warnings.sh` (`yarn build`, "Compiled
  successfully."), `check-prettier.sh`, `check-deadcode.sh`: pass.
- **The build is byte-identical** to the committed `web-app/build`
  (`diff -r`: no difference), so the bundle the server embeds does not
  change.
