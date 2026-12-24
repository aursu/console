# 41 — An invalid SSO state is answered 400

Date: 2026-12-24. aursu.21 C8 (SSO state 500, seen in note 34's live
check).

## What

- `oauth2.StateError` (`pkg/auth/idp/oauth2/provider.go`) is the type of
  the state errors of note 34 (invalid, expired, issued to another
  browser); `oauth2.ErrStateInvalid` is exported.
- The SSO callback (`getLoginOauth2AuthResponse`, `api/user_login.go`)
  answers `ErrStateInvalid` for a state that is not base64, not JSON, or
  names no configured IdP.
- `ErrorWithContext` (`api/errors.go`) answers a `StateError` 400 with its
  text as the message.

## Why

A forged, foreign or expired state is the client's error, and the user's
remedy is to sign in again. It was answered 500 "an error occurred,
please try again", the text for a server fault, with the state error only
in the detailed message. Live (below), aursu.20 answered a forged state
500.

## Alternatives rejected

- **401:** the console's other 401s mean bad credentials; this is a
  sign-in to start again, not a password to retype.

## Tests

- `api/sso_state_400_test.go`, `TestSSOStateRefusedAs400`: not base64, not
  JSON, an unknown IdP, and a state that fails the check: 400 with an
  "SSO state" message.
- `api/sso_state_test.go` (note 34) still passes.
- Mutations, each caught: the 400 mapping removed; the decode error
  returned as it was.
- Live (aursu/minio workspace `tools/c8-aursu21/c8-live.sh`, logs
  `c8-live-{aursu20,branch}.log`): Keycloak 26.8.2 with refresh-token
  rotation and revocation, 15-min tokens; four SSO sessions of one user;
  aursu.20 against aursu/minio `master` built with this branch.
  A callback with a forged state: aursu.20 500 "an error occurred,
  please try again"; the branch 400 "SSO state is invalid, sign in
  again".
