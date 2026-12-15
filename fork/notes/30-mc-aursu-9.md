# 30 — mc aursu.9

Date: 2026-12-15.

## What

`go.mod`: the mc `replace` (notes 21–29) moves from aursu.8 (`0cb64b14`)
to **`RELEASE.2026-12-15T01-27-25Z.aursu.9`** (`fb598dfc`,
`v0.0.0-20261215012335-fb598dfc1407`). `go mod tidy` changes nothing
else; `go.sum` changes only in the two mc lines.

## Why

The console stays on the same mc release as the server and `/usr/bin/mc`
in the server image (note 22). aursu.9 changes no Go source of mc either:
its `go.mod` replaces `minio/pkg` with `aursu/minio-pkg v3.1.3-aursu.2`,
so that mc's own policy parser accepts `s3:ForceDeleteObject`, the action
the server aursu.16 adds (aursu/mc note 22). A `replace` acts only in the
main module, so it does not reach the console's build; the console keeps
`minio/pkg v3.1.3` as before. Inside the server the server's own
`replace` of `minio/pkg` applies to the console and mc code alike.

## Tests (build server, golang:1.27.5, `GOTOOLCHAIN=local`)

- `go build ./...`, `go vet ./api/... ./pkg/...`: clean.
- `go test ./api/... ./pkg/...`: 9 packages ok, none failed.
- `govulncheck` v1.10.0: no vulnerabilities found; `go mod verify`: all
  modules verified.
- `web-app` is unchanged.
