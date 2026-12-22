# 36 — The console links to the fork; the License screen shows the AGPL v3

Date: 2026-12-22. aursu.20 C6; decisions D46 (a) and D50 (Alexander,
2026-12-22).

## What

**Documentation links.** Every `min.io/docs/minio/{linux,macos,windows,kubernetes/upstream}/`
link goes to `https://aursu.github.io/minio/`: 48 links in 28 UI files and
the documentation tab of the help menu (`helpTopics.json`). `?ref=con`,
`?ref=docs`, empty `#` and leading spaces are gone. Pages that moved in
aursu/docs and renamed anchors are mapped one by one (multi-site
replication, the server settings pages, metrics, erasure coding, healing,
trace, watch, OIDC policies). Sphinx's numbered table-of-contents anchors
(`#id3`, `#id4`) are replaced by the section ids (`#access-keys`,
`#configuration-settings`) or dropped.

**Help menu** (`helpTopics.json`):
- The SUBNET topics go (`call_home`, `register`, `marketplace`,
  `health_info`, `inspect`, `performance`, `profile`), and the links to the
  SUBNET registration page in the other topics.
- `bucket_details` and `group_details`, which their screens set but which
  did not exist (the menu fell back to `help`), get the topics of
  `bucket_detail_summary` and `groups_members`.
- Blog and Video keep the links that are live (Alexander's rule), measured
  on 2026-12-22: 20 posts, now at their final `www.min.io/blog/<slug>`, and
  26 public videos. Gone: 19 posts whose redirect lands on the generic blog page,
  6 private or removed videos, the post and the video about SUBNET, and a
  post that only a SUBNET topic showed. The tab footers "Visit MinIO
  Videos" and "Visit MinIO Blog" (general pages) go; "Visit MinIO
  Documentation" goes to `aursu.github.io/minio/`.
- **No card images** in any tab (D50, after the browser check): the
  server's default Content-Security-Policy for the console is
  `default-src 'self' …` with no `img-src`
  (aursu/minio `internal/config/browser/browser.go`), so the browser never
  loaded them. `HelpItem` drew a `data:` GIF (blocked too, so its alt text
  showed over the card) on a background of the remote image and a bundled
  "You are not able to load outside content" placeholder. The cards are
  text now (title, summary, "Learn more"), as the documentation tab already
  was; the `img` fields (570), the `displayImage` switch and
  `placeholderimage.png` go. The admin's browser fetches nothing from
  YouTube or MinIO Inc.'s CDN.
- The `license` topic links the AGPL v3 text.

**Login and common links.** Footer of the login page: Documentation
(`aursu.github.io/minio/`, on Kubernetes the Kubernetes deployment page),
GitHub (`github.com/aursu/minio`), Support (its issues), Download
(`aursu.github.io/downloads/minio/`). The promo text of the login and
OIDC callback pages no longer says "dual licensed … commercial license" or
links `www.min.io`; it says GNU AGPL v3 and links the fork's site. The
copyright line and the menu's Documentation entry link the fork's site;
so does the systemd unit's `Documentation=`.

**License screen.** A permanent notice: the AGPL v3 logo, what the license
allows and section 13's source offer, links to the license text, the
`LICENSE` files of aursu/console and aursu/minio, both sources and the FSF
GPL FAQ. Gone: the plans and support tiers (SUBNET, `min.io/signup`,
Slack), the one-time Acknowledge pop-up and its `localStorage` flag, the
menu badge that waited for it, MinIO Inc.'s license FAQ, the
`/api/v1/subnet/info` call (the console has no such endpoint), and the
code only they used (`LicensePlans`, `CheckIcon`, `LicenseConsentModal`,
`LicenseFAQ`, `LicenseLink`, `licenseSlice`, `utils`, `types`,
`licenseInfo` and `setSystemLicenseInfo` in `systemSlice`,
`registeredCluster` in `config.ts`). The menu entry, route and permission
stay.

**`GET /api/v1/releases`** reads the GitHub releases of `aursu/minio`,
`aursu/mc` or `aursu/console` (`api.github.com/repos/aursu/<name>/releases`,
newest 100) instead of MinIO Inc.'s `enterprise-updates.ic.min.dev`:
- `repo` must name one of the three, alone or after `aursu/` or `minio/`;
  anything else is a 400, and nothing is fetched;
- `current` keeps the releases newer than that tag; `search` keeps those
  whose name, tag or notes contain it (case ignored); drafts are skipped;
- `filter` is refused (400): what MinIO Inc.'s service did with it is not
  known, and ignoring it silently would answer another question;
- the response keeps its shape: `metadata` is GitHub's release object
  (the model mirrors it), `notesContent` its notes.
`RELEASE_SERVICE_HOST` now overrides the GitHub API base URL.

**`console update`** takes the latest release of `aursu/console` from the
GitHub API and its binary from that release, checked with the fork's
minisign key (`2E3AFDFB5DE980EF`, the server's and mc's). A non-200 answer
is an error, not a binary; while no release exists (C7) the command says
"no aursu/console release has been published yet".

**Also:** the doc comment in `api/admin_config.go` links the fork's docs;
the unused `ConsoleSubnetProxy` (`CONSOLE_SUBNET_PROXY`) goes.

## Why

The console sent its users to MinIO Inc.: every `min.io/docs` link now
redirects to the commercial AIStor documentation, often to its front page;
SUBNET, plans, pricing and Slack are MinIO Inc.'s commercial offer (Slack
answers 403); the License screen showed the plans and showed the license
only once, in a pop-up. `console update` would have replaced the fork's
console with upstream's, signed by MinIO Inc.'s key, and the release list
asked MinIO Inc.'s service.

## Alternatives rejected

- **Delete the License screen** (the links review's advice, D46): it is
  the only place the UI shows the license.
- **Keep the Acknowledge pop-up with fork text:** the notice is on the
  screen for good; the pop-up served MinIO Inc.'s commercial licence.
- **Drop the Blog and Video tabs whole:** Alexander's rule keeps a live
  link; only dead links and general pages go.
- **Keep `blog.min.io` URLs:** they work only through a redirect;
  the final URL is the post's.
- **A static releases page on aursu.github.io:** GitHub Pages ignores the
  query, so `repo`, `current` and `search` would do nothing; the GitHub
  API serves the same data with them.
- **Delete `/api/v1/releases`:** Alexander kept it, reading GitHub.
- **Self-update through aursu.github.io** (as the server and mc): they keep
  dl.min.io's layout for old clients; the console never had one, and the
  GitHub API gives the latest release directly.
- **Delete `console update` until C7:** pointing it at aursu/console now
  stops it installing upstream and makes it work with the first release.
- **Card images:** widening the server's default CSP (`img-src` for
  YouTube, the blog CDN and `data:`) weakens a security default of every
  deployment for third-party pictures; replacing only the `data:` GIF keeps
  a placeholder that never turns into a picture.

## Limits

- The kept posts and videos are MinIO Inc.'s; they can go away. The guard
  test checks where links point, not that they answer.
- `/api/v1/releases`: 60 GitHub API requests an hour from one address
  without a token; no UI screen calls it today.
- `console update` works only after C7 publishes signed console binaries
  (`console-linux-<arch>`, `.minisig`).
- `web-app/tests/scripts/operator.sh` still downloads mc from `dl.min.io`
  (410); nothing runs it. Comments that cite upstream issues and the
  OpenAPI placeholders (`http://min.io`) stay.

## Tests

- `fork/test/test_vendor_links.py` (CI `Checking Lint`, and with the other
  fork tests in `UI bundle`): no MinIO Inc. host in the UI sources, the Go
  sources or the systemd unit, except listed ones; help topics only link
  the fork's docs (or listed third-party pages), blog posts on
  `www.min.io/blog`, YouTube videos; no card image; no SUBNET topic; every literal `setHelpName` key exists. On `master` all three
  checks fail (957 MinIO Inc. URLs, 2 missing keys).
- `TestReleases` (6): the request path and `Accept`, the mapping of
  GitHub's fields, `current`, `search`, drafts, an upstream error, and the
  refusals of a foreign `repo` and of `filter` without a request.
- `TestGetLatestRelease`: aursu/console URLs, the tag of the latest
  release, "no release" on 404, no tag from an error page.
- Every link of the branch checked live on 2026-12-22: 165 URLs (211
  while the cards still had images), all answer except placeholders, test
  data and one StackOverflow comment link (403 to scripts); anchors present
  on aursu.github.io pages; videos public (home repo,
  `workspace/minio-fork/tools/aursu20-phase0/c6/`).
- Browser (Playwright), the aursu.19 image with a server binary built
  against this branch: login page 0 MinIO Inc. links (aursu.19: 4);
  License screen shows the AGPL notice, no plans, no pop-up, 0 MinIO Inc.
  links (aursu.19: pop-up, plans, 3); help menu of the users screen 0
  MinIO Inc. links besides 1 live post, no "Visit MinIO" links, no card
  image (aursu.19: 11, both, and broken cards: alt text over the
  placeholder).
- prettier, build warnings, knip, jest (41), golangci-lint 2.15.0 (0
  issues), `go test ./api/... ./cmd/... ./pkg/...`.
