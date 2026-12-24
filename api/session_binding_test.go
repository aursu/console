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
	"strings"
	"testing"
	"time"

	"github.com/minio/console/pkg/auth"
)

// TestRenewalOnlyWithItsOwnRefreshCookie: a refresh cookie renews only the
// session it was issued with, and the renewed one stays bound to it (fork
// note 38).
func TestRenewalOnlyWithItsOwnRefreshCookie(t *testing.T) {
	s := newRenewalStand(t)
	signedIn := time.Now().Add(-11 * time.Minute)
	other := func(rc auth.RefreshClaims) string {
		v, err := auth.NewEncryptedRefreshToken(rc)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		name    string
		refresh string
	}{
		{"another session's sign-in time", other(auth.RefreshClaims{IDPName: "kc", RefreshToken: "rt-1", SessionStart: signedIn.Unix() - 60, RevokeType: testRevokeType})},
		{"another session's revoke type", other(auth.RefreshClaims{IDPName: "kc", RefreshToken: "rt-1", SessionStart: signedIn.Unix(), RevokeType: "console-ffffffffffffffff"})},
		{"a cookie set before the binding", other(auth.RefreshClaims{IDPName: "kc", RefreshToken: "rt-1"})},
	} {
		t.Run(c.name, func(t *testing.T) {
			hits := s.idpHits.Load()
			w, seen := serve(t, sessionRequest(t, 11*time.Minute, 4*time.Minute, signedIn, c.refresh))
			if seen == nil || seen.STSAccessKeyID != "AK1" || s.idpHits.Load() != hits || responseCookie(w, "token") != nil {
				t.Errorf("renewed with a refresh cookie not of this session: %+v, %d IdP requests", seen, s.idpHits.Load()-hits)
			}
		})
	}

	t.Run("its own, renewed and still bound", func(t *testing.T) {
		w, seen := serve(t, sessionRequest(t, 11*time.Minute, 4*time.Minute, signedIn, ""))
		if seen == nil || seen.STSAccessKeyID != "AK2" {
			t.Fatalf("its own refresh cookie did not renew the session: %+v", seen)
		}
		rc, err := auth.DecryptRefreshToken(responseCookie(w, "idp-refresh-token").Value)
		if err != nil || !rc.BelongsTo(seen) || rc.SessionStart != signedIn.Unix() || rc.RevokeType != testRevokeType {
			t.Errorf("the renewed refresh cookie %+v, %v: want it bound to the session", rc, err)
		}
	})
}

// TestNoRenewalOnWebSocketOrLogout: a WebSocket upgrade, whose 101 answer
// drops the new cookies, and the logout do not renew (fork note 39).
func TestNoRenewalOnWebSocketOrLogout(t *testing.T) {
	s := newRenewalStand(t)
	signedIn := time.Now().Add(-11 * time.Minute)
	for _, c := range []struct {
		path  string
		renew bool
	}{
		{"/ws/objectManager", false},
		{"/ws/watch/bucket", false},
		{"/api/v1/logout", false},
		{"/api/v1/buckets", true},
		{"/wsx", true},
	} {
		t.Run(c.path, func(t *testing.T) {
			hits := s.idpHits.Load()
			r := sessionRequest(t, 11*time.Minute, 4*time.Minute, signedIn, "")
			r.URL.Path = c.path
			w, seen := serve(t, r)
			renewed := seen != nil && seen.STSAccessKeyID == "AK2" && responseCookie(w, "idp-refresh-token") != nil
			if renewed != c.renew || (s.idpHits.Load() != hits) != c.renew {
				t.Errorf("renewed %v (%d IdP requests), want %v", renewed, s.idpHits.Load()-hits, c.renew)
			}
		})
	}
}

// TestRenewalReusedForTheReplacedCookie: a request that still carries the
// cookies a renewal replaced gets that renewal's result, without offering
// the refresh token again, for renewalReuse (fork note 39).
func TestRenewalReusedForTheReplacedCookie(t *testing.T) {
	s := newRenewalStand(t)
	signedIn := time.Now().Add(-11 * time.Minute)
	old := boundRefresh(t, "rt-1", signedIn)
	hits := s.idpHits.Load()
	w1, first := serve(t, sessionRequest(t, 11*time.Minute, 4*time.Minute, signedIn, old))
	if first == nil || first.STSAccessKeyID != "AK2" || s.idpHits.Load()-hits != 1 {
		t.Fatalf("first renewal: %+v, %d IdP requests", first, s.idpHits.Load()-hits)
	}
	w2, again := serve(t, sessionRequest(t, 11*time.Minute, 4*time.Minute, signedIn, old))
	if s.idpHits.Load()-hits != 1 {
		t.Errorf("a request with the replaced cookie asked the IdP again: %d requests", s.idpHits.Load()-hits)
	}
	if again == nil || again.STSAccessKeyID != "AK2" {
		t.Errorf("a request with the replaced cookie saw %+v, want the renewed credentials", again)
	}
	for _, name := range []string{"token", "idp-refresh-token"} {
		c1, c2 := responseCookie(w1, name), responseCookie(w2, name)
		if c1 == nil || c2 == nil || c1.Value != c2.Value {
			t.Errorf("cookie %s: the second answer did not carry the renewal's", name)
		}
	}

	// Past renewalReuse the replaced cookie renews again.
	key := refreshCookieKey(old)
	recentRenewalsMu.Lock()
	r := recentRenewals[key]
	r.until = time.Now().Add(-time.Second)
	recentRenewals[key] = r
	recentRenewalsMu.Unlock()
	serve(t, sessionRequest(t, 11*time.Minute, 4*time.Minute, signedIn, old))
	if s.idpHits.Load()-hits != 2 {
		t.Errorf("past the reuse time the IdP was asked %d times in all, want 2", s.idpHits.Load()-hits)
	}
}

// TestRefreshCookieFits: a refresh token whose cookie would exceed what
// browsers keep makes the session not renewable (fork note 40).
func TestRefreshCookieFits(t *testing.T) {
	if !refreshCookieFits("kc", strings.Repeat("r", 1000), testRevokeType) {
		t.Error("a 1000-byte refresh token does not fit")
	}
	if refreshCookieFits("kc", strings.Repeat("r", 3500), testRevokeType) {
		t.Error("a 3500-byte refresh token fits: its encrypted cookie is over 4096 bytes")
	}
}
