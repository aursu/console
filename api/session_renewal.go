// This file is part of MinIO Console Server
// Copyright (c) 2026 MinIO, Inc.
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program.  If not, see <http://www.gnu.org/licenses/>.

package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/minio/console/pkg/auth"
	"github.com/minio/console/pkg/auth/token"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"golang.org/x/sync/singleflight"
)

// Renewal of OpenID sessions with the IdP's refresh token (fork note 32).
// A session's STS credentials live as long as the IdP's tokens. In the
// last third of that lifetime, a request exchanges the refresh token for
// new IdP tokens, asks the server for new STS credentials with them, and
// gets new session and refresh cookies. The IdP ends the session by
// refusing the refresh token; CONSOLE_STS_DURATION bounds it from sign-in.

const (
	// minRenewedSession is the shortest STS session the server issues: a
	// renewal that would end after the session's longest end is not made.
	minRenewedSession = 15 * time.Minute
	// renewalTimeout bounds the IdP's and the server's answers.
	renewalTimeout = 30 * time.Second
	// refusedRenewalPause is how long a refresh token the IdP refused is
	// not offered again, so that every request of a session the IdP ended
	// does not ask it again.
	refusedRenewalPause = time.Minute
)

var (
	// renewals makes the requests of one session that need renewal at the
	// same time share one renewal.
	renewals singleflight.Group

	refusedRenewalsMu sync.Mutex
	// refusedRenewals holds, by refresh cookie hash, until when a refused
	// refresh token is not offered again.
	refusedRenewals = map[string]time.Time{}
)

// renewedSession is a renewal's result.
type renewedSession struct {
	claims  *auth.TokenClaims
	session string // the session cookie's value
	refresh string // the refresh cookie's value
	until   time.Time
}

// renewalDue tells whether a session's STS credentials are in the last
// third of their lifetime, or past it. Sessions without the renewal claims
// are never renewed.
func renewalDue(c *auth.TokenClaims, now time.Time) bool {
	if c.STSExpiresAt == 0 || c.STSIssuedAt == 0 || c.SessionStart == 0 {
		return false
	}
	issued, expires := time.Unix(c.STSIssuedAt, 0), time.Unix(c.STSExpiresAt, 0)
	return !now.Before(expires.Add(-expires.Sub(issued) / 3))
}

// renewalPaused tells whether the refresh token behind key was refused
// recently.
func renewalPaused(key string, now time.Time) bool {
	refusedRenewalsMu.Lock()
	defer refusedRenewalsMu.Unlock()
	until, ok := refusedRenewals[key]
	return ok && now.Before(until)
}

// pauseRenewal remembers that the refresh token behind key was refused,
// and drops the entries whose pause is over.
func pauseRenewal(key string, now time.Time) {
	refusedRenewalsMu.Lock()
	defer refusedRenewalsMu.Unlock()
	for k, until := range refusedRenewals {
		if !now.Before(until) {
			delete(refusedRenewals, k)
		}
	}
	refusedRenewals[key] = now.Add(refusedRenewalPause)
}

// renewOpenIDSession renews the session of r when it is due, sets the new
// cookies on w, and returns the new claims. It returns nil when the
// session is not renewed: not due, at its longest, without a usable
// refresh cookie, or refused. The request then goes on with the claims it
// has, and fails as before when they have expired.
func renewOpenIDSession(w http.ResponseWriter, r *http.Request, claims *auth.TokenClaims) *auth.TokenClaims {
	now := time.Now()
	if !renewalDue(claims, now) {
		return nil
	}
	until := time.Unix(claims.SessionStart, 0).Add(token.GetConsoleSTSDuration())
	longest := until.Sub(now)
	if longest < minRenewedSession {
		return nil
	}
	cookie, err := r.Cookie("idp-refresh-token")
	if err != nil {
		return nil
	}
	sum := sha256.Sum256([]byte(cookie.Value))
	key := hex.EncodeToString(sum[:])
	if renewalPaused(key, now) {
		return nil
	}
	rc, err := auth.DecryptRefreshToken(cookie.Value)
	if err != nil {
		// A cookie set before fork note 32 holds the token in clear.
		return nil
	}
	v, err, _ := renewals.Do(key, func() (any, error) {
		return renewSession(r, rc, claims, longest, until)
	})
	if err != nil {
		pauseRenewal(key, now)
		LogError("console session renewal with IdP %q failed: %v", rc.IDPName, err)
		return nil
	}
	renewed := v.(*renewedSession)
	sessionCookie := openIDSessionCookie("token", renewed.session, renewed.until)
	http.SetCookie(w, &sessionCookie)
	refreshCookie := openIDSessionCookie("idp-refresh-token", renewed.refresh, renewed.until)
	http.SetCookie(w, &refreshCookie)
	return renewed.claims
}

// renewSession asks the IdP for new tokens with the refresh token, and the
// server for STS credentials with them, which live at most longest. The
// new claims keep everything of the old ones but the credentials and their
// times.
func renewSession(r *http.Request, rc *auth.RefreshClaims, claims *auth.TokenClaims, longest time.Duration, until time.Time) (*renewedSession, error) {
	providerCfg, ok := minIOConfig().OpenIDProviders[rc.IDPName]
	if !ok {
		return nil, fmt.Errorf("IdP %q is not configured", rc.IDPName)
	}
	// Not the request's context: the requests that share this renewal
	// must not lose it when the first one ends.
	ctx, cancel := context.WithTimeout(context.Background(), renewalTimeout)
	defer cancel()
	client := GetConsoleHTTPClient(getClientIP(r))
	provider, err := providerCfg.GetOauth2Provider(rc.IDPName, nil, r.WithContext(ctx), client)
	if err != nil {
		return nil, err
	}
	// The renewed credentials keep the session's token revoke type, so that
	// the logout revokes them too (fork note 33).
	provider.RevokeType = claims.RevokeType
	issued := time.Now()
	creds, err := provider.Renew(ctx, rc.RefreshToken, providerCfg.RoleArn, longest).GetWithContext(&credentials.CredContext{Client: client})
	if err != nil {
		return nil, err
	}
	if creds.Expiration.IsZero() {
		return nil, fmt.Errorf("STS credentials without expiration")
	}
	renewed := *claims
	renewed.STSAccessKeyID = creds.AccessKeyID
	renewed.STSSecretAccessKey = creds.SecretAccessKey
	renewed.STSSessionToken = creds.SessionToken
	renewed.STSIssuedAt = issued.Unix()
	renewed.STSExpiresAt = creds.Expiration.Unix()
	session, err := auth.EncryptClaims(&renewed)
	if err != nil {
		return nil, err
	}
	refreshToken := provider.RefreshToken
	if refreshToken == "" {
		refreshToken = rc.RefreshToken
	}
	refresh, err := auth.NewEncryptedRefreshToken(rc.IDPName, refreshToken)
	if err != nil {
		return nil, err
	}
	return &renewedSession{claims: &renewed, session: session, refresh: refresh, until: until}, nil
}

// sessionJSON is the decrypted session token the API handlers read.
func sessionJSON(claims *auth.TokenClaims) ([]byte, error) {
	return json.Marshal(claims)
}
