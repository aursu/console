# 40 — A session is issued renewable only when it can be renewed

Date: 2026-12-24. aursu.21 C8; review 19 N5.

## What

At the SSO sign-in, when the IdP sent a refresh token,
`Provider.renewableAtSignIn` (`pkg/auth/idp/oauth2/provider.go`):

- refreshes once, and keeps the refreshed tokens (an IdP that rotates
  refresh tokens has revoked the first one);
- issues the session as renewable only when that refresh brought an
  `id_token`, and the refresh token fits in the refresh cookie
  (`Provider.RefreshTokenFits`, set by the sign-in to
  `refreshCookieFits`: the encrypted cookie, name and value, at most 4096
  bytes, what browsers keep);
- otherwise drops the refresh token: the session is issued as before note
  32, not renewed, with STS credentials for `CONSOLE_STS_DURATION` if it
  is set, else the IdP token's lifetime, at most 12 hours.

## Why

Review 19 N5. A renewable session gets STS credentials only as long as
the IdP's tokens (15 minutes at least) and is meant to be renewed. A
renewal needs an `id_token` for its STS request, which OIDC Core §12.2
lets an IdP leave out of a refresh answer; and a refresh cookie over
4096 bytes is dropped by the browser. Either way the session was issued
as renewable and ended at its first STS expiry.

## Alternatives rejected

- **A per-provider switch to turn renewal off:** the operator would have
  to know the IdP's behaviour; the sign-in finds it out itself, at the
  cost of one token request.
- **Fall back at the first failed renewal:** the session's credentials
  are short by then and cannot be made longer without an `id_token`.

## Limits

- One more token request to the IdP per SSO sign-in that gets a refresh
  token.
- An IdP that sends an `id_token` at the sign-in's refresh but not later
  still ends the session at an STS expiry.
- A renewal whose new refresh token no longer fits in the cookie is not
  caught; the browser keeps the old cookie.
- Not checked live: Keycloak sends an `id_token` on every refresh with
  the `openid` scope.

## Tests

- `pkg/auth/idp/oauth2/renewable_sign_in_test.go`, `TestRenewableAtSignIn`
  (a stub token endpoint): an `id_token` on refresh keeps the refreshed
  tokens; none, a refused refresh, or a refresh token that does not fit
  drops the refresh token and keeps the sign-in's `id_token`.
- `api/session_binding_test.go`, `TestRefreshCookieFits`: 1000 bytes fit,
  3500 do not.
- Mutations, each caught: no `id_token` check; no size check.
