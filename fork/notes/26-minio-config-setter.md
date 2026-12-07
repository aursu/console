# 26 — The server's configuration is set through SetMinIOConfig

Date: 2026-12-07.

## What

`api.SetMinIOConfig(MinIOConfig)` and the unexported `minIOConfig()`,
over an `atomic.Pointer[MinIOConfig]`, take over from `api.GlobalMinIOConfig`
(a plain package variable), which stays as a deprecated fallback. The login handlers
(`api/user_login.go`: login details, OAuth2 login) and the logout handler
(`api/user_logout.go`) read the OpenID providers through `minIOConfig()`.
A configuration is replaced as a whole; the caller must not change one (its
maps) after passing it. Before it is set, `minIOConfig()` returns an empty
configuration… unless the server assigned `GlobalMinIOConfig`:
`minIOConfig()` returns the value set through `SetMinIOConfig`, else the
variable.

The SSO integration test sets it with `SetMinIOConfig`.

## Why

The MinIO server builds the console's OpenID providers when the console
starts. aursu/minio note 110 lets the server start while its OpenID
provider does not answer and initialize OpenID later; the console of such
a server then has no SSO providers. To give them to a running console the
server must set the configuration again while the login handlers read it.
With a plain variable that is a data race (a struct with a map, read on
every login). The atomic pointer makes the replacement safe without a lock
on the login path.

Measured on the server side (aursu/minio note 110): a server started while
the provider was down answered `/api/v1/login` with `loginStrategy: form`
after the provider was back; after a restart, `redirect` with the SSO rule.

## Alternatives rejected

- **Remove the variable** (the first version of this change): the
  console's CI builds aursu/minio `master` against the branch, and
  `master` assigns the variable (`cmd/common-main.go:271`), so every job
  that builds the server failed to compile (`undefined:
  consoleapi.GlobalMinIOConfig`). Server and console would have to change
  in lockstep. The variable stays, deprecated: assigned once before the
  console starts, as the server does, it is not racy; only a second
  assignment would be.
- **A mutex**: the login path would take it on every request; an atomic
  pointer is enough for a value replaced as a whole.

## Compatibility

A server that assigns `GlobalMinIOConfig` before the console starts
(aursu/minio up to `master` `35217bd1e`) works unchanged: builds and serves
the providers it assigned. To set them again later (aursu/minio #159,
note 110) the server must call `SetMinIOConfig`, which takes precedence.

## Tests (build server, golang:1.27.4)

- `TestSetMinIOConfigWhileServing` (`api/config_minio_test.go`, `-race`):
  empty before it is set; the deprecated variable read when
  `SetMinIOConfig` was not called, and not after; 200 replacements while four readers walk the
  providers as the handlers do; no race, no torn configuration.
- `go build ./...`, `go vet ./api/... ./pkg/... ./sso-integration/...`;
  `go test ./api/... ./pkg/...`: all ok; golangci-lint v2.15.0 on
  `./api/... ./sso-integration/...`: 0 issues.
- aursu/minio (#159 tree, still assigning `GlobalMinIOConfig`) builds with
  this console through a local `replace`.
