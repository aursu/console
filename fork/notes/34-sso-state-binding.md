# 34 — The SSO state expires and is bound to the browser

Date: 2026-12-21.

## What

**State.** The signed part of the SSO state is now
`<25 random>.<issued, Unix seconds>.<sha256 of the browser's nonce, hex>`.
`GetRandomStateWithHMAC` builds it; the HMAC and its key are unchanged
(aursu/minio note 185).

**Cookie.** `GET /api/v1/login` sets the cookie `sso-state` when SSO is
configured:
- the value is a random nonce, 16 bytes in hex;
- `Max-Age` 30 minutes, `HttpOnly`, `SameSite=Lax`, `Secure` with TLS;
- the nonce of a cookie the browser already holds is used again, so that
  several login tabs of one browser do not undo each other.

The login URLs' states carry that nonce's hash. A successful SSO sign-in
clears the cookie.

**Check.** `validateOauth2State` accepts a state only:
- with a valid HMAC, compared in constant time;
- issued less than 30 minutes before or after now
  (`oauth2.StateLifetime`, D39);
- with the request's `sso-state` cookie hashing to the state's nonce
  hash.

The errors are fixed texts: "SSO state is invalid / has expired / was
issued to another browser, sign in again". A state of the old form (no
time, no nonce) is invalid, so a sign-in begun before the upgrade starts
again.

## Why

Measured on aursu.19 with Keycloak (aursu/minio workspace, C5 phase 0):

- **Login CSRF.** The state had neither a time nor anything of the
  browser. The code and state of one client's sign-in signed a fresh
  client without cookies in (204): an attacker could sign a victim's
  browser in to the attacker's account.
- **Forged states.** A wrong HMAC was answered with the expected HMAC:
  "oauth2 state is invalid, expected <HMAC>". A state built with it
  passed the check, so anyone could sign any state without the key.

## Alternatives rejected

- **The nonce in the state, not its hash.** The state travels through
  the IdP and its logs. The hash binds it just as well.
- **A new nonce on every login page.** A second login tab would make the
  first one's state invalid.
- **10 minutes** (D39 (b)). It would cut off slow but lawful sign-ins
  (MFA, enrolling a second factor). Keycloak gives a sign-in 30 minutes
  by default and closes its own login session after that, so a longer
  lifetime gains nothing.
- **Keep the state server-side.** The console of each node has no shared
  state, and the callback may reach another node.

## Limits

- **The browser must keep the cookie** between the login page and the
  callback. The callback is the console's own request (`SameSite=Lax`
  allows it).
- **The time check trusts the clocks of the cluster's nodes.** A node
  more than 30 minutes off refuses the states of the others.

## Tests

- `pkg/auth/idp/oauth2/provider_test.go` `TestValidateOauth2State`:
  - accepted fresh, URL-escaped, and 29 minutes later;
  - expired 31 minutes later, or issued 31 minutes ahead;
  - another browser's nonce, or no cookie;
  - an old-form state, a wrong HMAC, not base64, a non-numeric time;
  - no error names the expected HMAC.
- `api/sso_state_test.go` `TestSSOStateBinding`, against a stub IdP:
  - login details set a 32-hex nonce, and their state carries its hash;
  - a second tab reuses the browser's nonce; a malformed cookie gets a
    new one;
  - the callback without the cookie, or with another one, is refused
    with a state error;
  - with the browser's cookie it reaches the code exchange.
- **`sso-integration/sso_test.go`**, two changes:
  - its HTTP client now keeps cookies, as a browser does. Without a jar
    it sent the callback without the `sso-state` cookie;
  - it URL-decodes the state it takes from the callback's raw query, as
    the browser's callback page reads it. The longer state ends its
    base64 with `=`; the old one passed undecoded only because its
    length gave no padding with the IdP name `_`.
- **Live with Keycloak 26.8.2** (aursu/minio workspace,
  `tools/aursu20-phase0/c5/`), aursu.19 against the branch:

  | | aursu.19 | branch |
  |---|---|---|
  | foreign code and state | 204 | 500, "SSO state was issued to another browser" |
  | sign-in in the browser that began it | 204 | 204, `sso-state` cleared |
  | wrong HMAC | answered with the expected HMAC | a fixed text |
