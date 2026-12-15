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

## Test setup changed

The job "Integration Tests with Latest Distributed MinIO" builds the server
from aursu/minio `master` on top of the upstream image
`RELEASE.2025-03-12T18-04-18Z`, which sets `MINIO_ROOT_USER_FILE`,
`MINIO_ROOT_PASSWORD_FILE`, `MINIO_ACCESS_KEY_FILE` and
`MINIO_SECRET_KEY_FILE` without the files. `make test-integration` started
both servers without root credentials, so they ran on `minioadmin`. Since
aursu/minio #240 (its note 173, in aursu.16) such a server refuses to start,
and the job failed with "authentication token not found in cookies
response" and "No such container: minio". The two `docker run` lines of
`test-integration` now set `MINIO_ROOT_USER` and `MINIO_ROOT_PASSWORD` to
`minioadmin`, the credentials the integration tests log in with. The other
targets either set credentials already or run the older image of
`MINIO_VERSION`, which #240 does not reach.

## Tests (build server, golang:1.27.5, `GOTOOLCHAIN=local`)

- `go build ./...`, `go vet ./api/... ./pkg/...`: clean.
- `go test ./api/... ./pkg/...`: 9 packages ok, none failed.
- `govulncheck` v1.10.0: no vulnerabilities found; `go mod verify`: all
  modules verified.
- `web-app` is unchanged.
