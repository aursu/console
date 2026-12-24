# 39 — No renewal on WebSocket upgrades and the logout; a renewal is reused for a minute

Date: 2026-12-24. aursu.21 C8; review 19 N4, measured by M14.

## What

- `renewalAllowed` (`api/session_renewal.go`): a request to `/ws/…` or
  to `/api/v1/logout` does not renew the session.
- `recentRenewals`: a successful renewal is kept for `renewalReuse` (one
  minute) under the hash of the refresh cookie it replaced. A request that
  still carries that cookie gets the same new cookies and credentials,
  without asking the IdP again.

## Why

With an IdP that rotates refresh tokens and revokes the used one, a
renewal spends the refresh token; the browser must get the new one.

- A WebSocket upgrade is answered `101 Switching Protocols` by
  `upgrader.Upgrade(w, req, nil)` (`api/ws_handle.go`), which drops the
  headers the middleware set. M14 (aursu/minio workspace,
  `tools/m14-aursu21/`), Keycloak 26.8.2 with rotation and revocation,
  15-min tokens, aursu.20: the session whose first request in the renewal
  window was `/ws/objectManager` got `101` without `Set-Cookie`, its next
  request did not renew, and it answered 401 at 960 s; the control
  session renewed and lived.
- The logout sends the refresh token to the IdP's end-session endpoint;
  a renewal right before it spends that token.
- Requests sent together by one browser (the console's page loads make
  several) can reach the console one after another after the first
  renewal ended; `singleflight` joins only those that overlap.

## Alternatives rejected

- **Set the cookies on the WebSocket's `101`:** `Upgrade` takes a header
  argument, but the renewal happens in the middleware, before the
  handler; passing it through would touch every WebSocket handler, and a
  browser may still not store cookies from a `101`.
- **A longer reuse:** a minute covers requests in flight and a page
  load; the old cookie stays usable no longer than that.

## Limits

- The reuse is per console process: requests of one browser spread over
  several nodes behind a load balancer can still offer the spent token on
  another node within the minute.
- A session whose only requests in the renewal window are WebSocket
  upgrades is not renewed and ends at its STS expiry; the object browser
  also makes plain API requests.

## Tests

- `api/session_binding_test.go`:
  - `TestNoRenewalOnWebSocketOrLogout`: `/ws/objectManager`,
    `/ws/watch/bucket`, `/api/v1/logout` do not renew; `/api/v1/buckets`
    and `/wsx` do;
  - `TestRenewalReusedForTheReplacedCookie`: a second request with the
    replaced cookie gets the renewal's cookies without an IdP request;
    after the reuse time it renews again.
- Mutations, each caught: renewal on every path; no reuse.
- Live (aursu/minio workspace `tools/c8-aursu21/c8-live.sh`, logs
  `c8-live-{aursu20,branch}.log`): Keycloak 26.8.2 with refresh-token
  rotation and revocation, 15-min tokens; four SSO sessions of one user;
  aursu.20 against aursu/minio `master` built with this branch.
  `/ws/objectManager` first in the renewal window (101, no Set-Cookie on
  either): on aursu.20 the next request did not renew and the session
  answered 401 at 960 s; on the branch the next request renewed and the
  session answered 200 at 960 s.
