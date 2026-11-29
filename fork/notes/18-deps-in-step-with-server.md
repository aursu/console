# 18 — dependencies in step with aursu/minio; go-openapi 1.0, mc, TUI libraries

Date: 2026-11-29. The console side of aursu/minio plan 04 step 2.4, group H,
the console family (aursu/minio notes 58–60 have the other families). The
server PR follows this one and points its `replace` at the merge commit.

## Why

The console is built inside aursu/minio, where version selection takes the
higher of the two `go.mod` files for every shared module. Until now this
`go.mod` was months behind the server's (minio/pkg v3.0.29, madmin-go
v3.0.91, minio-go v7.0.85, etcd 3.5, prometheus client 1.23). So the console's
own CI tested it against versions it is never built with; in the server it
runs on minio/pkg v3.1.3, madmin-go v3.0.110, minio-go v7.4.1, etcd 3.6.17.
The test change below is the visible result of that gap.

## What

Two steps, both with `go get`, then `go mod tidy`:

1. **Brought to the server's versions** (aursu/minio master `fd93be7ee`,
   #91's merge): every module the two `go.mod` files share where the console
   required less — 29 of 145, among them minio/pkg v3.1.3, madmin-go
   v3.0.110, minio-go v7.4.1, prometheus client_golang 1.25.0 / common
   0.74.0 / procfs 0.23.0, etcd client 3.6.17, grpc 1.84.0, x/crypto 0.59.0,
   x/net 0.63.0, x/oauth2 0.38.0, compress 1.20.5, jwx 2.1.7. After this, no
   shared module is older here than in the server.
2. **The family**, latest within each module's line:

| Module | Before → after |
|---|---|
| go-openapi/runtime | v0.28.0 → v0.33.5 (+ `runtime/server-middleware`, now its own module) |
| go-openapi/spec, validate, analysis, jsonreference | v0.22.3, v0.25.1, v0.24.2, v0.21.4 → v1.0.1, v1.0.3, v1.0.2, v1.0.3 |
| go-openapi/loads, strfmt, errors, jsonpointer | v0.23.2, v0.26.1, v0.22.7, v1.0.1 → v0.25.4, v0.27.4, v0.22.9, v1.0.2 |
| minio/mc | pseudo 2025-02-08 → 2025-11-06 |
| charmbracelet lipgloss, bubbletea, x/ansi, x/term; x/cellbuf | v1.0.0, v1.3.0, v0.8.0, v0.2.1 → v1.1.0, v1.3.4, v0.11.8, v0.2.2; pseudo → v0.0.15 |
| mattn go-colorable, go-isatty, go-runewidth; muesli/termenv; lucasb-eyer/go-colorful | latest |
| unrolled/secure | v1.17.0 → v1.18.0 |
| cheggaaa/pb/v3, fatih/color | v3.1.6 → v3.3.0, v1.18.0 → v1.19.0 |

The `go` line stays at 1.26.0; prometheus/prometheus stays at v0.311.3 and
go-systemd at v22.6.0, as in the server (0.312+ needs go-systemd 22.7, which
does not build for netbsd).

**x/cellbuf v0.0.15:** mc's lipgloss 1.1.0 asks for a cellbuf pseudo-version
of 2025-03-11 that does not compile against x/ansi 0.11.8 (which minio-go
7.4.1 pulls in: `b.Italic` takes a bool, `SlowBlink` is gone). v0.0.15
compiles with it. The server will pick it up the same way.

The go-openapi 0.x → 1.0 steps keep the module paths (Go treats v0 and v1 as
one line). The swagger-generated server code in `api/` and `models/`
compiles and passes its tests unchanged; no regeneration needed.

## Test change: `Test_policyMatchesBucket/Test3`

Test3's policy has a statement with a bare `"Resource": "*"`. minio/pkg
v3.0.29 did not recognise a bare `*` as a resource, so the console decided
the policy does not concern bucket `test1` (`want: false`). From v3.1.0
minio/pkg parses it as `ResourceARNAll`, every resource, as in AWS IAM, and
`policyMatchesBucket` returns true. Found by bisecting this `go.mod` change
module by module: madmin-go v3.0.110 requires minio/pkg ≥ v3.1.0; minio/pkg
v3.0.29 → v3.1.0 alone flips the result.

The console inside aursu/minio has been built with minio/pkg v3.1.3 for a
while, so released servers (`aursu.5` included) already behave this way; only
this repository's CI still tested the old one. Recommended, accepted
(Alexander, 2026-11-29): update the expectation to true, with a comment,
rather than change `policyMatchesBucket` (which would change shipped
behaviour) or keep minio/pkg behind (which keeps the CI testing a version
the console is never built with).

## Tests (media-gw, golang:1.27.4)

- `go mod tidy` again: no change. gofmt: clean. golangci-lint v2.15.0
  (`.golangci.yml`): 0 issues. govulncheck v1.10.0: no vulnerabilities.
- `make test` (`api`) and `make test-pkg` (`pkg`) as `go test ./...`: ok.
- Cross-compile, the targets of `cross-compile.sh` with `kqueue`: all ok.
- What the Integration and SSO jobs do: aursu/minio master `fd93be7ee` +
  `go mod edit -replace github.com/minio/console=<this tree>` +
  `go mod tidy`: tidies and builds. In the server's `go.mod` only this
  family moves (go-openapi, mc, the TUI libraries, unrolled/secure, ulid).
