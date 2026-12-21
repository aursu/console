# 35 — mc aursu.10

Date: 2026-12-21.

## What

`go.mod`: the mc `replace` (notes 21–30) moves from aursu.9 (`fb598dfc`)
to **`RELEASE.2026-12-21T10-46-56Z.aursu.10`** (`f5d80e58`,
`v0.0.0-20261221104607-f5d80e5858f9`). `go mod tidy` changes nothing
else; `go.sum` changes only in the two mc lines.

## Why

The console stays on the same mc release as the server and `/usr/bin/mc`
in the server image (note 22).

aursu.10 changes Go source of mc only in CLI commands:
- `--expiry-duration` parsing of the access-key commands;
- `idp ldap accesskey sts-revoke`;
- `retention` and `legalhold` with Signature V2;
- help texts.

The console uses mc's client types (`ClientURL`, `ListOptions`,
`GetOptions` and the like), not these commands, so nothing the console
runs changes.

aursu.10's `go.mod` moves `minio/pkg` to `aursu/minio-pkg v3.1.3-aursu.3`.
A `replace` acts only in the main module, so, as in note 30, it does not
reach the console's build; inside the server the server's own `replace`
applies.

## Tests (build server, golang:1.27.5, `GOTOOLCHAIN=local`)

- `go build ./...` and `go vet ./...`: clean.
- `go test ./pkg/... ./api/...`: pass.
- govulncheck v1.10.0: "No vulnerabilities found."
