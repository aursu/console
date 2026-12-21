# 32 — OpenID sessions are renewed with the IdP's refresh token

Date: 2026-12-21.

## What

**Renewal.** An OpenID session for which the IdP issued a refresh token is
renewed by the console.
- Its STS credentials live as long as the IdP's tokens, at least 15
  minutes.
- In the last third of that lifetime, `AuthenticationMiddleware`
  (`api/session_renewal.go`):
  1. exchanges the refresh token at the IdP's token endpoint;
  2. calls `AssumeRoleWithWebIdentity` with the new `id_token`;
  3. sets a new `token` cookie, and a new refresh cookie when the IdP
     rotated the token;
  4. passes the new credentials to the request it is serving.

**When the IdP refuses.** The request goes on with the credentials it has;
the session ends when they expire, as before. The same refresh token is
not offered again on that node for a minute. The requests of one session
that need renewal at the same time share one renewal (`singleflight`).

**What bounds a session.** The IdP ends a session by refusing its refresh
token. `CONSOLE_STS_DURATION` (the server's
`MINIO_BROWSER_SESSION_DURATION`) is the longest session from sign-in:
- a renewal ending after it is not made;
- both cookies expire at it;
- when it is not set, 12 hours, the cookie's lifetime before.

**Session claims.** `TokenClaims` gains `stsIat`, `stsExp` and
`sessStart`. `NewEncryptedTokenForOpenID` sets them at sign-in; a renewal
keeps everything else.

**Refresh cookie** (`idp-refresh-token`):
- encrypted with the session key;
- carries the IdP's name;
- has associated data of its own, so neither cookie decrypts as the other;
- expires with the session.

Logout decrypts it for the IdP's end-session call. A clear-text cookie set
before this change is still used there, but never for renewal.

**Days.** `CONSOLE_STS_DURATION` accepts days: `7d`, `1d12h`
(`token.ParseSessionDuration`). An invalid value is logged once and 12
hours are used, as before, when it was silent.

**Sessions without a refresh token** keep the lifetime they had:
`CONSOLE_STS_DURATION` if set, else the IdP's tokens at most 12 hours,
at least 15 minutes. These are IdPs that send none, and Keycloak clients
with refresh tokens off.

## Why

Measured on aursu.19 with Keycloak 26.8.2 defaults (aursu/minio
workspace, C2 phase 0):

- **Without `MINIO_BROWSER_SESSION_DURATION`** a console session ended
  after 15 minutes: the 5-minute access token raised to the STS minimum.
  The refresh token was stored but never used.
- **`7d`** did the same, since `time.ParseDuration` has no days and the
  error was ignored.
- **`8h`** gave STS credentials of 8 hours. A user logged out or disabled
  in Keycloak kept a working console session for those 8 hours.
- **The refresh cookie** held the token in clear, without a lifetime.

The decision (D36 (a), aursu/minio plan aursu.20) is that the IdP bounds
the session. A Keycloak logout now reaches the console at the next
renewal, within one STS lifetime.

## Alternatives rejected

- **Renew from the browser through a new endpoint.** The web app would
  need a timer and a new API call. The middleware renews on any request
  the UI makes, without a UI change.
- **Keep `MINIO_BROWSER_SESSION_DURATION` as the STS lifetime and renew
  only without it** (D36 (b)). A deployment that set it, as Crytek's
  `8h`, would keep sessions the IdP ended for hours.
- **Keep the refresh token on the server.** The console of each node has
  no shared state. A self-contained cookie renews on whichever node
  serves the request.
- **Read the expiry from the STS session token.** That token's format is
  the server's. The claims the console writes itself are explicit, and
  sessions without them are simply not renewed.

## Limits

- **A renewal needs a request.** A tab left open renews on its next
  request if the IdP still accepts the refresh token: Keycloak's SSO
  Session Idle, 30 minutes by default, decides.
- **WebSocket connections** keep the credentials they were opened with.
- **The IdP's end reaches the console only at the next renewal**, up to
  one STS lifetime later. The STS credentials already issued stay valid
  on the server until they expire.
- **A session ends at its longest end, or up to 15 minutes before**,
  since no shorter STS session is asked for.
- **Sessions signed in before this change** have no renewal claims and
  end as before.
- **`x/oauth2` asks the IdP twice when it refuses a refresh token**: the
  client secret in the header, then in the form. This is its automatic
  auth-style detection, as at sign-in.

## Tests

- `api/session_renewal_test.go`, against a stub IdP and a stub STS
  endpoint:
  - renewal in the last third: new credentials, cookies and refresh token;
    features and sign-in time kept; STS asked for 900 s;
  - no renewal in the first two thirds, near the longest end, or with a
    clear-text refresh cookie;
  - an IdP refusal keeps the session and pauses the token;
  - eight concurrent requests share one renewal.
- `pkg/auth/token/config_test.go`: day durations and invalid values.
- `pkg/auth/token_test.go`: the refresh cookie round trip, no cross
  decryption, the OpenID claims.
- `pkg/auth/idp/oauth2/provider_test.go`: the STS lifetime with and
  without a refresh token.
- **Live, Keycloak 26.8.2 defaults** (aursu/minio workspace,
  `tools/console-c2/`), the server built with this branch:
  - **sessions renew past 15 minutes:** without
    `MINIO_BROWSER_SESSION_DURATION` and with `7d`, renewed at t0+10m and
    t0+20m, and 200 for 27 minutes (on aursu.19 they ended at 15);
  - **a Keycloak logout ends the session:** with `8h`, a logout at t0+12m
    meant no renewal at t0+20m and 401 from t0+25m, the expiry of the
    credentials renewed at t0+10m (on aursu.19, 8 hours);
  - **a client with refresh tokens off** ends at 15 minutes, as before;
  - **console logout** ends the Keycloak session (1 → 0);
  - **cookie sizes:** the session cookie is 1384 bytes and the encrypted
    refresh cookie 996 bytes.

  The server silences the embedded console's log outside debug mode, so
  a refused renewal shows only in the session's timeline.
