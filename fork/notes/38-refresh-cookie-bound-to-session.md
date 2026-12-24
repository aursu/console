# 38 — A refresh cookie renews only its own session

Date: 2026-12-24. aursu.21 C8; review 19 N3.

## What

- `auth.RefreshClaims` (`pkg/auth/token.go`), the content of the
  encrypted `idp-refresh-token` cookie, also holds the `SessionStart` and
  `RevokeType` of the session cookie issued with it: at the SSO sign-in
  (`api/user_login.go`) and at every renewal (`api/session_renewal.go`,
  which keeps them).
- `renewOpenIDSession` renews only when `RefreshClaims.BelongsTo` the
  request's session: both values set and equal to the session cookie's.
- `NewEncryptedRefreshToken` takes a `RefreshClaims`.

## Why

Review 19 N3. The refresh cookie carried only the IdP name and its
refresh token. A victim's refresh cookie (from a browser profile, a
backup, or a proxy without TLS: `Secure` is set only with the console's
own certificates) together with any renewable session cookie, the
attacker's own included, gave the victim's STS credentials under the
attacker's `SessionStart` and revoke type. The session's longest end then
counted again from the attacker's sign-in, and the victim's logout did
not revoke them. Live (below), aursu.20 renewed the attacker's session
with the victim's refresh cookie; the branch does not.

## Alternatives rejected

- **Bind to the session cookie's hash:** the session cookie changes on
  every renewal, and the old one must still renew for a while (note 39).
- **Keep the refresh token in the session cookie:** the session cookie
  goes in the `Authorization` header to every handler; the refresh token
  would then be one decryption away for all of them.

## Limits

- A refresh cookie set before this change belongs to no session: such a
  session is not renewed and ends at its STS expiry. Signing in again
  gives a bound one.
- Both cookies of one session stolen together still renew it, up to the
  session's longest end; that is the session itself.
- The logout still ends the IdP session with whatever refresh cookie the
  request carries.

## Tests

- `api/session_binding_test.go`, `TestRenewalOnlyWithItsOwnRefreshCookie`:
  another session's sign-in time, another revoke type, and a cookie
  without the binding do not renew and do not reach the IdP; the
  session's own cookie renews, and the renewed one is still bound.
- `pkg/auth/token_test.go`, `TestRefreshTokenCookie`: the two values
  round-trip.
- Mutation, caught: the binding check removed (the old behaviour).
- Live (aursu/minio workspace `tools/c8-aursu21/c8-live.sh`, logs
  `c8-live-{aursu20,branch}.log`): Keycloak 26.8.2 with refresh-token
  rotation and revocation, 15-min tokens; four SSO sessions of one user;
  aursu.20 against aursu/minio `master` built with this branch.
  The attacker's session cookie with the victim's refresh cookie, at
  660 s: aursu.20 renewed it (new cookies) and it answered 200 at 960 s,
  past its own STS expiry; the branch did not renew it, 401 at 960 s.
