# 21 — mc from aursu/mc

Date: 2026-12-01.

## What

`go.mod`:

```
replace github.com/minio/mc => github.com/aursu/mc v0.0.0-20261130204213-e95ae707b0ec
```

`e95ae707` is aursu/mc's release `RELEASE.2026-11-30T20-44-49Z.aursu.2`.
The `require` line keeps upstream's pseudo-version (`77f82e18`, 2025-11-06),
in the same way aursu/minio requires `github.com/minio/console` and replaces it
with aursu/console. `go mod tidy` changes nothing else: no module that
aursu/mc requires is newer than what the console already has (note 18).
`go.sum` swaps the two lines of `github.com/minio/mc` for those of
`github.com/aursu/mc`.

The release tags of aursu/mc (`RELEASE.<time>.aursu.<N>`) are not semantic
versions, so Go cannot use them; the pseudo-version of the tagged commit
stands for the release.

## Why

The console links mc's code: `github.com/minio/mc/cmd` (the S3 client
behind object browsing, upload, delete and watch) and `pkg/probe`, in
`api/client.go`, `admin_objects.go`, `user_buckets.go`, `user_objects.go`
and `user_watch.go`. Through the console that code is in every MinIO
server binary. Until now it came from upstream's archived repository, so
nothing fixed in aursu/mc reached the console or the server.

Between upstream `77f82e18` and aursu.2, aursu/mc changed 30 files under
`cmd/` and `pkg/` (mechanical lint fixes, aursu/mc note 02; the support
commands without SUBNET, its note 09) and moved its dependencies (its
notes 04–07). None of the code the console calls changes behaviour; from
now on, fixes in aursu/mc reach the console with a pin bump.

## Alternatives rejected

- **Pin a commit that is not a release** (aursu/mc #14's branch, with the
  etcd update). An unmerged commit can disappear with its branch. The
  next release, aursu.3, moves this line.
- **Rename the module to `github.com/aursu/mc`.** Every importer
  (console, server, users of the library) would have to change its
  imports; a `replace` keeps the module path.

## Not in this change

A `replace` applies only in the main module. The server builds the console
as a dependency, so aursu/minio needs its own line (its note 75, with the
`install-mc.sh` pin). Until then the server binary still links upstream mc,
and so do this repository's CI jobs that build the server with this console
embedded (note 17).

## Tests (build server, golang:1.27.4, `GOTOOLCHAIN=local`)

- `go build ./...`, `go vet ./api/... ./pkg/...`: clean.
- `go test ./api/... ./pkg/...`: all 9 packages ok.
- `govulncheck` v1.10.0 `./...`: no vulnerabilities found.
- The same checks with aursu/mc #14's branch (etcd 3.6.17) in the
  `replace`: the same result, and again no other `go.mod` change.
