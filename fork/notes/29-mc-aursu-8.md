# 29 — mc aursu.8

Date: 2026-12-11.

## What

`go.mod`: the mc `replace` (notes 21–28) moves from aursu.7 (`c07ce501`)
to **`RELEASE.2026-12-11T18-12-32Z.aursu.8`** (`0cb64b14`,
`v0.0.0-20261211180928-0cb64b14f0b7`). `go mod tidy` follows mc's own
requirements: `golang.org/x/net` v0.63.0 → v0.64.0 and
`golang.org/x/crypto` v0.59.0 → v0.60.0; `go.sum` follows.

`toolchain` moves from go1.27.4 to **go1.27.5**. The console's CI takes
its Go from that line (note 14); its govulncheck job reports for go1.27.4
the six standard library vulnerabilities fixed in go1.27.5 (GO-2026-7037,
-7038, -7039, -7049, -7051, -7052), as the server's did before its #198.
The server builds the console with its own toolchain, go1.27.5 since #198.

## Why

The console stays on the same mc release as the server and `/usr/bin/mc`
in the server image (note 22). aursu.8 changes no Go source of mc: it is
built with Go 1.27.5 and x/net v0.64.0, which fix GO-2026-7051 and
GO-2026-7052 in x/net's HTTP/2 code (aursu/mc note 21). The console's own
x/net moves with it.

## Tests (build server, golang:1.27.5, `GOTOOLCHAIN=local`)

- `go build ./...`, `go vet ./api/... ./pkg/...`: clean.
- `go test ./api/... ./pkg/...`: 9 packages ok, none failed.
- `govulncheck` v1.10.0: no vulnerabilities found; `go mod verify`: all
  modules verified.
- `web-app` is unchanged; `yarn npm audit --recursive --environment
  production --no-deprecations` (Node 26.13.1, yarn 4.18.1): no audit
  suggestions.
