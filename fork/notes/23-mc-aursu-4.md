# 23 — mc aursu.4

Date: 2026-12-01.

## What

`go.mod`: the mc `replace` (notes 21, 22) moves from aursu.3 (`19557a5c`)
to **`RELEASE.2026-12-01T13-56-00Z.aursu.4`** (`80b0637a`,
`v0.0.0-20261201135256-80b0637a726c`). `go.sum` follows; nothing else
moves.

## Why

aursu.4 brings `mc update` from the fork's site with a mandatory
signature check (aursu/mc #18, its note 13). The packages the console
calls (`mc/cmd`'s S3 client, `pkg/probe`) do not change, but the console
stays on the same mc release as the server (aursu/minio note 81) and
`/usr/bin/mc` in the server image, as note 22 explains.

## Tests (build server, golang:1.27.4)

- `go build ./...`, `go vet ./api/... ./pkg/...`: clean.
- `go test ./api/... ./pkg/...`: all 9 packages ok.
- `govulncheck` v1.10.0: no vulnerabilities found.
