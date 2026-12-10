# 28 — mc aursu.7

Date: 2026-12-10.

## What

`go.mod`: the mc `replace` (notes 21–27) moves from aursu.6 (`3f69bc89`)
to **`RELEASE.2026-12-10T01-45-37Z.aursu.7`** (`c07ce501`,
`v0.0.0-20261210010800-c07ce5011649`). `go mod tidy` changes nothing
else; `go.sum` follows.

## Why

The console stays on the same mc release as the server and `/usr/bin/mc`
in the server image (note 22). aursu.7 changes only mc's command line:
every version flag with a command or argument is refused, and `-vv`,
`-vvv`, `--copyright` no longer set up mc's configuration (aursu/mc
notes 19, 20). The packages the console calls (`mc/cmd`'s S3 client,
`pkg/probe`) do not change.

## Tests (build server, golang:1.27.4)

- `go build ./...`, `go vet ./api/... ./pkg/...`: clean.
- `go test ./api/... ./pkg/...`: all packages ok.
- `govulncheck` v1.10.0: no vulnerabilities found; `go mod verify`: all
  modules verified.
