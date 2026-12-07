# 26 — The server's configuration is set through SetMinIOConfig

Date: 2026-12-07.

## What

`api.GlobalMinIOConfig` (a plain package variable) is replaced by
`api.SetMinIOConfig(MinIOConfig)` and the unexported `minIOConfig()`,
over an `atomic.Pointer[MinIOConfig]`. The login handlers
(`api/user_login.go`: login details, OAuth2 login) and the logout handler
(`api/user_logout.go`) read the OpenID providers through `minIOConfig()`.
A configuration is replaced as a whole; the caller must not change one (its
maps) after passing it. Before it is set, `minIOConfig()` returns an empty
configuration, as the zero variable did.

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

- **Keep the variable, add a setter beside it**: two ways to set the same
  configuration, one of them racy.
- **A mutex**: the login path would take it on every request; an atomic
  pointer is enough for a value replaced as a whole.

## Compatibility

`GlobalMinIOConfig` disappears: the server (aursu/minio
`cmd/common-main.go` `initConsoleServer`) must call `SetMinIOConfig`
when its `replace` moves to a console with this change.

## Tests (build server, golang:1.27.4)

- `TestSetMinIOConfigWhileServing` (`api/config_minio_test.go`, `-race`):
  empty before it is set; 200 replacements while four readers walk the
  providers as the handlers do; no race, no torn configuration.
- `go build ./...`, `go vet ./api/... ./pkg/... ./sso-integration/...`;
  `go test ./api/... ./pkg/...`: all ok; golangci-lint v2.15.0 on
  `./api/... ./sso-integration/...`: 0 issues.
