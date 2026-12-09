# 27 — mc aursu.6

Date: 2026-12-09.

## What

`go.mod`: the mc `replace` (notes 21–25) moves from aursu.5 (`f10820c7`)
to **`RELEASE.2026-12-09T11-44-12Z.aursu.6`** (`3f69bc89`,
`v0.0.0-20261209112814-3f69bc89b5d4`). `go mod tidy` changes nothing
else; `go.sum` follows.

## Why

The console stays on the same mc release as the server and `/usr/bin/mc`
in the server image (note 22). aursu.6 changes for mc users: `mc
--version` is one line (`-vv`, `-vvv`, `--copyright` print the rest),
`mc support inspect` no longer exits without `SHELL`, and mc's madmin-go
and msgp `replace`s are the server's (`v3.0.110-aursu.2`,
`v1.6.5-aursu.3`). The packages the console calls (`mc/cmd`'s S3 client,
`pkg/probe`) do not change.

As before, the console does not add the madmin-go and msgp `replace`
lines itself: the server's `go.mod` replaces both for the binary that
embeds the console.

## Tests (build server, golang:1.27.4)

- `go build ./...`, `go vet ./api/... ./pkg/...`: clean.
- `go test ./api/... ./pkg/...`: all packages ok.
- `govulncheck` v1.10.0: no vulnerabilities found; `go mod verify`: all
  modules verified.
