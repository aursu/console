# 19 — Documentation links point at this fork

Date: 2026-11-30. Documentation only; no code, CI or build file moves.
The same pass as aursu/minio notes 70 (links into the repository) and 71
(external links), over this repository's Markdown files. `fork/` is not
touched.

## Why

`github.com/minio/console` is gone (404), so every link into it was dead:
the README's build badge and Contributor's Guide link, `SECURITY.md`, the
systemd guide's binary and service file. The documentation site
`min.io/docs` now redirects to the documentation of AIStor, a different
product (aursu/minio note 71). Several other addresses moved or died.

## What

Every link in the Markdown files outside `fork/` was requested (redirects
followed).

- **This fork and its server**: links to `minio/minio` and `minio/console`
  go to `aursu/minio` and `aursu/console`; the README badge shows this
  repository's "Workflow" job (`jobs.yaml`); the Contributor's Guide link is
  relative.
- **README table of contents**: `Install` and `Build from source` have no
  section any more and are removed; `Debug logging` is added.
- **CHANGELOG** (upstream's history, kept): the two documentation pages go
  to the same pages in `aursu/docs` (the documentation's source, as in note
  71); the sentence pointing at SUBNET, MinIO's commercial service, is
  removed; upstream's PR #3440 is linked by its commit in this repository,
  `6cfc98533`.
- **`SECURITY.md`**: upstream's policy named MinIO's addresses and
  `minio/console` releases. This repository has no releases: the server
  embeds the commit its `go.mod` names. The file says so, points at
  `aursu/minio` releases, and gives the same reporting channels as
  `aursu/minio`'s `SECURITY.md`, which covers this repository.
- **Code of conduct and bug report template**: the contact is the
  maintainer, as in `aursu/minio`; the template's paid-support note is
  replaced by `aursu/minio`'s fork notes adapted to the console.
- **`systemd/README.md`**: there are no console binary releases, so the
  guide says to build the binary (`make console`). The service file is
  `console.service`; the guide named `minio-console.service`, so its
  `curl -O` and `systemctl enable` lines did not fit together.
- **`DEVELOPMENT.md`**: the server is cloned from `aursu/minio`. Its
  `go.mod` already replaces the console with a commit of this repository,
  so adding a second `replace` as the guide said is an error ("conflicting
  replacements", note 17); the step uses `go mod edit -replace
  github.com/minio/console=../console`, which rewrites the existing one
  (checked with Go 1.27.4 on a module with that replace).
- **`web-app/README.md`**: `yarn start` serves on port 5005
  (`package.json`), not 3000; the Create React App documentation moved from
  `facebook.github.io` (404) to `create-react-app.dev`, its repository to
  `github.com/react/create-react-app`, React's site to `react.dev`.
- **Moved addresses**: Swagger 2.0 basic structure, the git commit post
  (`cbea.ms`), GitHub's pull request guide, Go's CodeReviewComments
  (`go.dev/wiki`), the Contributor Covenant (`https`): the address they
  redirect to now. The Slack badge and "ping us on Slack" are removed, as
  in aursu/minio.

## Why not

- **Rewrite `VULNERABILITY_REPORT.md`**: it has no links; its text is
  upstream's ("MinIO Console employee"). `aursu/minio` rewrote its own
  copy; whether the console keeps one is a policy question, left open.
- **`systemd/console.service`** still has `Documentation=` pointing at
  `min.io/docs`: not Markdown, out of this pass.
- **Create React App** is deprecated upstream; the build moving off it is a
  code change, not a documentation one.
