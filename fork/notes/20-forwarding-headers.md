# 20 — The client address goes to MinIO in every forwarding header

Date: 2026-12-01.

## What

`api/tls.go`: `ConsoleTransport`, the transport of every request the
console sends to MinIO, now sets `X-Forwarded-For`, `X-Real-IP` and
`Forwarded: for=<address>` to the address of the console's client. Before,
it added only `X-Forwarded-For`. IPv6 in `Forwarded` is bracketed and
quoted (RFC 7239, section 6). The headers are set, not added: the request
is the console's own and carries no other value.

## Why

Since aursu/minio note 26 (#51) and note 27 (#52), MinIO reads the client
address from one header, chosen by `api trusted_proxy_header`:
`x-forwarded-for` (default), `x-real-ip` or `forwarded`. The embedded
console calls the S3 API over loopback, which MinIO trusts, and passes its
client's address in the forwarding header. With `x-real-ip` or `forwarded`
configured, MinIO found no address in the header it reads and took the
console itself, 127.0.0.1, as the client: `aws:SourceIp` conditions failed
for every console user, and the audit log recorded 127.0.0.1. The SFTP and
FTP servers had the same defect and were fixed in note 27 with
`handlers.SetForwardingHeaders`, which sets the same three headers.

## Alternatives rejected

- **Set only the header MinIO is configured to read.** The console would
  have to read MinIO's configuration, and the configuration can change at
  run time. Setting all three costs nothing: MinIO reads one and ignores
  the others.
- **Keep `Add`.** It appends to a value already in the request; the
  console's own requests have none, and `Set` states that.

## Not in this change

Which address the console takes as its client is decided by MinIO before
the request reaches the console: aursu/minio note 74 replaces the
forwarding headers of every request to the embedded console with the
address the trusted proxy rules resolve. The console's own header reading
(`getClientIP` in `api/client-admin.go`) is unchanged. A standalone
console, not embedded in MinIO, still believes whatever its client sends;
this fork ships the console only inside MinIO.

## Tests

- `TestConsoleTransportForwardingHeaders` (`api/tls_test.go`): IPv4, IPv6
  and bracketed IPv6 client addresses give one value in each of the three
  headers, replacing an `X-Forwarded-For` already in the request; no
  client address, no header. On media-gw, `golang:1.27.4`; `go vet ./api/`
  clean.
- Live, together with aursu/minio note 74: a server built from both
  branches, a user whose policy allows S3 only from `203.0.113.7`
  (`aws:SourceIp`), console login and object listing through a client
  that MinIO trusts as a proxy (`MINIO_API_TRUSTED_PROXIES` = its subnet)
  and that sends `203.0.113.7` in the configured header:

  | `api trusted_proxy_header` | aursu.6 | both branches |
  |---|---|---|
  | `x-forwarded-for` | 200 | 200 |
  | `x-real-ip` | **403** (client taken as 127.0.0.1) | 200 |
  | `forwarded` | **403** (client taken as 127.0.0.1) | 200 |

  With `x-real-ip` or `forwarded` configured, the same address in
  `X-Forwarded-For` is refused on the branches (403), as it should be.
