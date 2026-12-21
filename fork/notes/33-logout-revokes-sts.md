# 33 — The console logout revokes the session's STS credentials on the server

Date: 2026-12-21.

## What

Each console session gets a token revoke type of its own,
`console-<16 hex>` (`auth.NewSessionRevokeType`), when the console asks
for its STS credentials:
- **key and secret sign-in:** `AssumeRole`, `getConsoleCredentials`;
- **LDAP:** `AssumeRoleWithLDAPIdentity`, `auth.GetCredentialsFromLDAP`,
  including the fallback to `AssumeRole`;
- **SSO:** `AssumeRoleWithWebIdentity`, `oauth2.Provider.RevokeType`.

The type is kept in the session claims (`TokenClaims.RevokeType`, JSON
`trt`). The renewal of note 32 asks for the renewed credentials with the
same type.

**At logout** (`revokeSessionCredentials`, `api/user_logout.go`), before
the IdP logout and the cookies are cleared, the console calls
`revoke-tokens` with that type and the session's own credentials. The
server deletes the session's credentials and, since aursu/minio aursu.19
(note 195), tells every node.

**When nothing is revoked:**
- a session without a type: signed in before this change, or with STS
  credentials a caller handed in (the `sts` login field, the embedded
  object browser). The console never revokes every token of the user;
- a failed revocation is logged; the logout goes on.

## Why

A061: the console logout forgot the credentials in the console only, and
they stayed valid on the server until they expired. Measured on aursu.19
(aursu/minio workspace, C1 phase 0): after the logout the session's
temporary key was still listed.

The same phase 0 measured the mechanism, for built-in users, root, OpenID
and LDAP alike:
- a session that carries a `TokenRevokeType` revokes that type with its
  own credentials, without any right;
- only that type goes: the user's sessions of another type, or without
  one, stay.

A type unique to the session (D38 (a), aursu/minio plan aursu.20) makes
the logout end that session and no other.

## Alternatives rejected

- **One type `console` for every session** (D38 (b)). A logout in one
  browser would end the user's console sessions in every other browser.
  An administrator who wants that has `fullRevoke`.
- **`fullRevoke` at logout.** It would end the user's other console
  sessions and every `mc` session and access-key session of the user.
- **Revoke through an administrator's credentials.** The console has
  none, and a self revoke by type needs no right.

## Limits

- **Sessions signed in before this change** have no type; their
  credentials stay valid on the server until they expire, as before.
- **The server's answer is bounded by 10 seconds.** When the server does
  not answer, the logout still ends the console session, and the
  credentials stay valid until they expire.
- **The revocation reaches a node the server could not notify** only at
  its next IAM refresh, 5 to 15 minutes later (aursu/minio note 195).
- **An access key cannot sign in to the console:** the server refuses
  `AssumeRole` with one (403, phase 0). There is nothing to revoke.

## Tests

- `api/session_revoke_test.go`, against a stub server:
  - a key and secret sign-in sends a type `console-…` of its own to
    `AssumeRole`, a different one per session;
  - the logout revokes the session's type;
  - a session without a type revokes nothing;
  - a refused revocation does not stop the logout.
- `api/session_renewal_test.go`: the renewal sends the session's type to
  `AssumeRoleWithWebIdentity`, and the renewed claims keep it.
- `api/user_login_test.go`: `login` puts the credentials' type into the
  claims.
- `pkg/auth/token_test.go`: the type's form and uniqueness;
  `NewEncryptedTokenForSession` keeps it, `NewEncryptedTokenForClient`
  sets none.
- **Live** (aursu/minio workspace, `tools/console-c1/`): two-node
  clusters with LDAP, with a built-in user, and with Keycloak. For each,
  two console sessions and one session outside the console. The logout
  of the first removes its temporary key on both nodes; the second
  console session and the outside session keep working.
