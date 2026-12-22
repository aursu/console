# 37 — parse5 8: the advisory GHSA-wp8c-jm64-5g84

Date: 2026-12-22.

## What

In `web-app/yarn.lock`, `hast-util-from-html` 2.0.3 becomes **2.1.0**,
inside the `^2.0.0` that `rehype-parse` asks for. 2.1.0 depends on
`parse5 ^8.0.0`, so the production tree gets `parse5` **8.1.1** and its
`entities` 9.0.0 instead of `parse5` 7.2.1. `package.json` does not change;
no `resolutions` entry. `parse5` 7.2.1 stays for `testcafe-hammerhead`, a
test-only dependency.

## Why

CI's "React Code Has No Known Vulnerable Deps" (`yarn npm audit
--recursive --environment production`) failed on aursu/console #49 and
fails on `master`: GHSA-wp8c-jm64-5g84, "parse5: denial of service
through incorrect low-surrogate pairing", high, `>= 7.0.0 < 8.1.1`,
published 2026-11-19 and updated 2026-12-21 19:30 UTC; the last passing
audit (#48) ran at 19:01 that day. Nothing in #49 changed a dependency.

The chain is `@uiw/react-textarea-code-editor` → `rehype` → `rehype-parse`
→ `hast-util-from-html` → `parse5`. The built UI does not contain parse5:
a rebuild with the new lockfile is byte-identical to the committed
`web-app/build`, and no bundle file names it. So, as with `tar` (note 24),
the exposure is the build's, not the shipped UI's; the audit flags it
and the release checklist wants it clean.

## Alternatives rejected

- **`resolutions: parse5 ^8.1.1`:** forces parse5 8 also on
  `testcafe-hammerhead`, written for 7, to fix a test-only path the audit
  does not cover; the in-range upgrade of `hast-util-from-html` needs no
  override.
- **Upgrade `rehype-parse` or `@uiw/react-textarea-code-editor`:** the
  newest `rehype-parse` (9.0.1) still asks for `hast-util-from-html ^2.0.0`;
  moving the one package that brings parse5 is enough.

## Limits

- `yarn up -R hast-util-from-html` also refreshed nothing else: the
  lockfile diff is `hast-util-from-html`, `parse5` and `entities` 9.0.0.
- `parse5` 7.2.1 remains in the dev tree (`testcafe-hammerhead`).

## Tests

- `yarn npm audit --recursive --environment production --no-deprecations`:
  the parse5 advisory before, no finding after (media-gw, Node 26.13.1,
  Yarn 4.18.1).
- prettier, build warnings, knip, jest (41), `yarn build`: the bundle is
  identical to the committed one, so `web-app/build` does not change.
