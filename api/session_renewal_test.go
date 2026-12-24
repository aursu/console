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
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/minio/console/pkg/auth"
	"github.com/minio/console/pkg/auth/idp/oauth2"
)

func TestRenewalDue(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	claims := func(issuedAgo, expiresIn time.Duration) *auth.TokenClaims {
		return &auth.TokenClaims{
			STSIssuedAt:  now.Add(-issuedAgo).Unix(),
			STSExpiresAt: now.Add(expiresIn).Unix(),
			SessionStart: now.Add(-issuedAgo).Unix(),
		}
	}
	cases := []struct {
		name   string
		claims *auth.TokenClaims
		want   bool
	}{
		{"first two thirds", claims(9*time.Minute, 6*time.Minute), false},
		{"last third starts", claims(10*time.Minute, 5*time.Minute), true},
		{"last third", claims(14*time.Minute, time.Minute), true},
		{"expired", claims(20*time.Minute, -5*time.Minute), true},
		{"not an OpenID session", &auth.TokenClaims{STSAccessKeyID: "AK"}, false},
		{"no sign-in time", &auth.TokenClaims{STSIssuedAt: now.Add(-14 * time.Minute).Unix(), STSExpiresAt: now.Add(time.Minute).Unix()}, false},
	}
	for _, c := range cases {
		if got := renewalDue(c.claims, now); got != c.want {
			t.Errorf("%s: renewalDue = %v, want %v", c.name, got, c.want)
		}
	}
}

// renewalStand is an IdP and an STS endpoint for the renewal tests.
type renewalStand struct {
	idp, sts      *httptest.Server
	idpHits       atomic.Int32
	refuse        atomic.Bool
	idpDelay      atomic.Int64 // nanoseconds
	stsDurations  sync.Map     // DurationSeconds asked, by WebIdentityToken
	gotRefreshTok atomic.Value
	stsRevokeType atomic.Value // TokenRevokeType of the last STS request
}

func newRenewalStand(t *testing.T) *renewalStand {
	s := &renewalStand{}
	s.idp = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			fmt.Fprintf(w, `{"issuer":%q,"authorization_endpoint":%q,"token_endpoint":%q,"response_types_supported":["code"]}`,
				s.idp.URL, s.idp.URL+"/auth", s.idp.URL+"/token")
		case "/token":
			s.idpHits.Add(1)
			time.Sleep(time.Duration(s.idpDelay.Load()))
			_ = r.ParseForm()
			s.gotRefreshTok.Store(r.Form.Get("refresh_token"))
			w.Header().Set("Content-Type", "application/json")
			if s.refuse.Load() || r.Form.Get("grant_type") != "refresh_token" {
				w.WriteHeader(http.StatusBadRequest)
				fmt.Fprint(w, `{"error":"invalid_grant"}`)
				return
			}
			fmt.Fprint(w, `{"access_token":"at-2","token_type":"Bearer","expires_in":300,"refresh_token":"rt-2","id_token":"idt-2"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	s.sts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("Action") != "AssumeRoleWithWebIdentity" {
			http.Error(w, "unexpected action", http.StatusBadRequest)
			return
		}
		s.stsDurations.Store(r.Form.Get("WebIdentityToken"), r.Form.Get("DurationSeconds"))
		s.stsRevokeType.Store(r.Form.Get("TokenRevokeType"))
		exp := time.Now().UTC().Add(15 * time.Minute).Format(time.RFC3339)
		fmt.Fprintf(w, `<AssumeRoleWithWebIdentityResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><AssumeRoleWithWebIdentityResult><Credentials><AccessKeyId>AK2</AccessKeyId><SecretAccessKey>SK2</SecretAccessKey><SessionToken>ST2</SessionToken><Expiration>%s</Expiration></Credentials></AssumeRoleWithWebIdentityResult></AssumeRoleWithWebIdentityResponse>`, exp)
	}))
	t.Cleanup(func() { s.idp.Close(); s.sts.Close() })
	t.Setenv("CONSOLE_MINIO_SERVER", s.sts.URL)
	prev := minIOConfig()
	SetMinIOConfig(MinIOConfig{OpenIDProviders: oauth2.OpenIDPCfg{
		"kc": {URL: s.idp.URL + "/.well-known/openid-configuration", ClientID: "console", ClientSecret: "secret"},
	}})
	t.Cleanup(func() { SetMinIOConfig(prev) })
	return s
}

// sessionRequest is a request with a session whose STS credentials were
// issued issuedAgo and expire in expiresIn, signed in at start.
func sessionRequest(t *testing.T, issuedAgo, expiresIn time.Duration, start time.Time, refreshCookie string) *http.Request {
	t.Helper()
	now := time.Now()
	session, err := auth.EncryptClaims(&auth.TokenClaims{
		STSAccessKeyID:     "AK1",
		STSSecretAccessKey: "SK1",
		STSSessionToken:    "ST1",
		HideMenu:           true,
		STSIssuedAt:        now.Add(-issuedAgo).Unix(),
		STSExpiresAt:       now.Add(expiresIn).Unix(),
		SessionStart:       start.Unix(),
		RevokeType:         testRevokeType,
	})
	if err != nil {
		t.Fatal(err)
	}
	if refreshCookie == "" {
		refreshCookie = boundRefresh(t, "rt-1", start)
	}
	r := httptest.NewRequest(http.MethodGet, "/api/v1/session", nil)
	r.AddCookie(&http.Cookie{Name: "token", Value: session})
	r.AddCookie(&http.Cookie{Name: "idp-refresh-token", Value: refreshCookie})
	return r
}

// testRevokeType is the revoke type of the sessions sessionRequest makes.
const testRevokeType = "console-0123456789abcdef"

// boundRefresh is a refresh cookie for refreshToken that belongs to the
// session sessionRequest makes with start (fork note 38).
func boundRefresh(t *testing.T, refreshToken string, start time.Time) string {
	t.Helper()
	v, err := auth.NewEncryptedRefreshToken(auth.RefreshClaims{
		IDPName: "kc", RefreshToken: refreshToken, SessionStart: start.Unix(), RevokeType: testRevokeType,
	})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// serve runs r through AuthenticationMiddleware and returns the response
// and the session claims the handler saw.
func serve(t *testing.T, r *http.Request) (*httptest.ResponseRecorder, *auth.TokenClaims) {
	t.Helper()
	var seen *auth.TokenClaims
	h := AuthenticationMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		bearer := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer"))
		c, err := auth.ParseClaimsFromToken(bearer)
		if err != nil {
			t.Errorf("handler: session claims: %v", err)
			return
		}
		seen = c
	}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w, seen
}

func responseCookie(w *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestRenewOpenIDSession(t *testing.T) {
	s := newRenewalStand(t)
	signedIn := time.Now().Add(-11 * time.Minute)

	t.Run("renewed in the last third", func(t *testing.T) {
		w, seen := serve(t, sessionRequest(t, 11*time.Minute, 4*time.Minute, signedIn, ""))
		if seen == nil || seen.STSAccessKeyID != "AK2" || seen.STSSessionToken != "ST2" {
			t.Fatalf("handler saw %+v, want the renewed credentials AK2", seen)
		}
		if !seen.HideMenu || seen.SessionStart != signedIn.Unix() {
			t.Errorf("renewed claims lost the session's features or sign-in time: %+v", seen)
		}
		if got := s.gotRefreshTok.Load(); got != "rt-1" {
			t.Errorf("IdP got refresh token %v, want rt-1", got)
		}
		if got := s.stsRevokeType.Load(); got != "console-0123456789abcdef" || seen.RevokeType != "console-0123456789abcdef" {
			t.Errorf("renewal STS revoke type %v, claims %q: want the session's console-0123456789abcdef (fork note 33)", got, seen.RevokeType)
		}
		if d, _ := s.stsDurations.Load("idt-2"); d != "900" {
			t.Errorf("STS DurationSeconds = %v, want 900 (IdP token 300s, raised to 15 min)", d)
		}
		tokenCookie := responseCookie(w, "token")
		if tokenCookie == nil {
			t.Fatal("no new session cookie")
		}
		plain, err := auth.DecryptToken(tokenCookie.Value)
		if err != nil {
			t.Fatal(err)
		}
		if c, _ := auth.ParseClaimsFromToken(string(plain)); c == nil || c.STSAccessKeyID != "AK2" {
			t.Errorf("new session cookie holds %s", plain)
		}
		wantUntil := signedIn.Add(12 * time.Hour)
		if d := tokenCookie.Expires.Sub(wantUntil); d < -2*time.Second || d > 2*time.Second {
			t.Errorf("session cookie expires %v, want the longest end %v", tokenCookie.Expires, wantUntil)
		}
		refreshCookie := responseCookie(w, "idp-refresh-token")
		if refreshCookie == nil {
			t.Fatal("no new refresh cookie")
		}
		rc, err := auth.DecryptRefreshToken(refreshCookie.Value)
		if err != nil || rc.RefreshToken != "rt-2" || rc.IDPName != "kc" {
			t.Errorf("new refresh cookie: %+v, %v; want rt-2 of kc", rc, err)
		}
	})

	t.Run("not due", func(t *testing.T) {
		hits := s.idpHits.Load()
		w, seen := serve(t, sessionRequest(t, time.Minute, 14*time.Minute, signedIn, ""))
		if seen == nil || seen.STSAccessKeyID != "AK1" || s.idpHits.Load() != hits || responseCookie(w, "token") != nil {
			t.Errorf("a session in its first two thirds was renewed: %+v", seen)
		}
	})

	t.Run("at the longest end", func(t *testing.T) {
		hits := s.idpHits.Load()
		start := time.Now().Add(-12*time.Hour + 10*time.Minute)
		_, seen := serve(t, sessionRequest(t, 11*time.Minute, 4*time.Minute, start, ""))
		if seen == nil || seen.STSAccessKeyID != "AK1" || s.idpHits.Load() != hits {
			t.Errorf("a session 10 min before its longest end was renewed: %+v", seen)
		}
	})

	t.Run("refresh cookie in clear", func(t *testing.T) {
		hits := s.idpHits.Load()
		_, seen := serve(t, sessionRequest(t, 11*time.Minute, 4*time.Minute, signedIn, "eyJhbGciOiJIUzI1NiJ9.e30.x"))
		if seen == nil || seen.STSAccessKeyID != "AK1" || s.idpHits.Load() != hits {
			t.Errorf("a clear-text refresh cookie was used: %+v", seen)
		}
	})

	t.Run("refused by the IdP, then paused", func(t *testing.T) {
		s.refuse.Store(true)
		defer s.refuse.Store(false)
		refresh := boundRefresh(t, "rt-ended", signedIn)
		hits := s.idpHits.Load()
		w, seen := serve(t, sessionRequest(t, 11*time.Minute, 4*time.Minute, signedIn, refresh))
		if seen == nil || seen.STSAccessKeyID != "AK1" || responseCookie(w, "token") != nil {
			t.Errorf("a refused renewal changed the session: %+v", seen)
		}
		// x/oauth2 asks twice on a refusal: client secret in the header,
		// then in the form.
		first := s.idpHits.Load() - hits
		if first == 0 {
			t.Fatal("the IdP was not asked")
		}
		serve(t, sessionRequest(t, 11*time.Minute, 4*time.Minute, signedIn, refresh))
		if got := s.idpHits.Load() - hits; got != first {
			t.Errorf("a refused refresh token was offered again at once: %d IdP requests, %d before", got, first)
		}
	})

	t.Run("concurrent requests share one renewal", func(t *testing.T) {
		s.idpDelay.Store(int64(200 * time.Millisecond))
		defer s.idpDelay.Store(0)
		refresh := boundRefresh(t, "rt-1", signedIn)
		hits := s.idpHits.Load()
		var wg sync.WaitGroup
		var renewed atomic.Int32
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, seen := serve(t, sessionRequest(t, 11*time.Minute, 4*time.Minute, signedIn, refresh)); seen != nil && seen.STSAccessKeyID == "AK2" {
					renewed.Add(1)
				}
			}()
		}
		wg.Wait()
		if got := s.idpHits.Load() - hits; got != 1 {
			t.Errorf("8 concurrent requests asked the IdP %d times, want 1", got)
		}
		if renewed.Load() != 8 {
			t.Errorf("%d of 8 requests saw the renewed credentials", renewed.Load())
		}
	})
}
