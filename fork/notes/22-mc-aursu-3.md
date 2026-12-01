# 22 — mc aursu.3

Date: 2026-12-01.

## What

`go.mod`: the `replace` of note 21 moves from aursu/mc aursu.2
(`e95ae707`) to **`RELEASE.2026-12-01T08-16-46Z.aursu.3`** (`19557a5c`,
`v0.0.0-20261201081516-19557a5cc83a`). `go.sum` follows; nothing else
moves.

## Why

aursu.3 (aursu/mc #14, its note 10) updates the etcd client from 3.5.19 to
3.6.17 and closes GO-2026-6107. mc could not reach that advisory. The
console already builds etcd 3.6.17, so the only change here is the mc
code: the console stays on the same mc release as the server
(aursu/minio note 75) and as `/usr/bin/mc` in the server image.

## Alternatives rejected

- **Stay on aursu.2 until mc changes code the console calls.** The console,
  the server and `/usr/bin/mc` would then name different mc releases,
  which makes "which mc is this" harder to answer for no gain.

## Tests (build server, golang:1.27.4)

- `go build ./...`, `go vet ./api/... ./pkg/...`: clean.
- `go test ./api/... ./pkg/...`: all 9 packages ok.
- `govulncheck` v1.10.0: no vulnerabilities found.
