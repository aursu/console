# 25 — mc aursu.5

Date: 2026-12-05.

## What

`go.mod`: the mc `replace` (notes 21–23) moves from aursu.4 (`80b0637a`)
to **`RELEASE.2026-12-05T17-47-52Z.aursu.5`** (`f10820c7`,
`v0.0.0-20261205173720-f10820c7c25d`). `go mod tidy` raises
`github.com/tinylib/msgp` (indirect) from v1.6.4 to v1.6.5, which mc
aursu.5 requires; `go.sum` follows.

## Why

aursu.5 replaces madmin-go and msgp with the forks the server uses, which
fixes the panic of `mc admin prometheus metrics --json` (aursu/mc #24, its
note 15). The packages the console calls (`mc/cmd`'s S3 client,
`pkg/probe`) do not change, but the console stays on the same mc release
as the server and `/usr/bin/mc` in the server image (note 22).

The console does not add the madmin-go and msgp `replace` lines itself:
the server's `go.mod` replaces both for the binary that embeds the console.

## Tests (build server, golang:1.27.4)

- `go build ./...`, `go vet ./api/... ./pkg/...`: clean.
- `go test ./api/... ./pkg/...`: all 9 packages ok.
- `govulncheck` v1.10.0: no vulnerabilities found.
