# 31 — semver resolution ^7.5.2 → ^7.8.6

Date: 2026-12-18.

## What

`web-app/package.json` `resolutions`: `"semver": "^7.8.6"` (was `^7.5.2`).
`yarn.lock`: the one `semver` entry moves from 7.6.3 to 7.8.6; nothing else
changes (`yarn install --mode=update-lockfile`, Yarn 4.18.1, Node 26.13.1).

## Why

GHSA-rfgr-cjwv-66j6: ReDoS in `semver`'s range parsing, versions
`>=7.0.0 <7.8.6`, moderate. In this tree `semver` is used only at build
and install time (Babel, ESLint, node-gyp and other tooling; `web-app/src`
does not import it), so it never reaches the static bundle that the server
embeds, and `yarn npm audit --environment production` did not list it.
It is taken anyway (Alexander, 2026-12-18: yes, in aursu.18): the
resolution exists to pin a safe floor, and 7.6.3 is no longer one.

## Why not the obvious alternative

**Drop the resolution and let each tool take its own `semver`:** Babel and
others ask for `^6` (`@babel/core`: `semver: ^6.3.1`), which would bring
6.x back; upstream added the resolution for the same reason, a `semver`
advisory (`0e11098c3`, minio/console #2902, 2023-06-22). Raising its floor is the
smallest change that removes the advisory.

## Tests

- `yarn npm audit --recursive --no-deprecations` (all environments): no
  `semver` entry after the change; before, `semver 7.6.3` under
  GHSA-rfgr-cjwv-66j6.
- `yarn npm audit --recursive --environment production --no-deprecations`:
  "No audit suggestions" (as before).
- The bundle and integration CI jobs build and run the UI.

The full audit still lists 156 advisories in build and test tooling (75
high or critical: Babel plugins, browserslist, body-parser of the dev
server, …), none in the production set. They are outside this change.
