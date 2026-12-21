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
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	authApi "github.com/minio/console/api/operations/auth"
	"github.com/minio/console/models"
	"github.com/minio/console/pkg/auth/idp/oauth2"
)

// loginState is the state of the first login URL of login details.
func loginState(t *testing.T, ld *models.LoginDetails) string {
	t.Helper()
	if ld == nil || len(ld.RedirectRules) == 0 {
		t.Fatalf("no login URL: %+v", ld)
	}
	u, err := url.Parse(ld.RedirectRules[0].Redirect)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("state")
}

// TestSSOStateBinding: login details bind their states to the browser's
// sso-state nonce, reused across login tabs; the callback accepts a state
// only with that browser's cookie (fork note 34).
func TestSSOStateBinding(t *testing.T) {
	s := newRenewalStand(t) // a stub IdP configured as "kc"
	providers := minIOConfig().OpenIDProviders
	details := func(cookie string) (*models.LoginDetails, string) {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/login", nil)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: ssoStateCookieName, Value: cookie})
		}
		ld, nonce, err := getLoginDetailsResponse(authApi.LoginDetailParams{HTTPRequest: r}, providers)
		if err != nil {
			t.Fatalf("login details: %v", err.APIError)
		}
		return ld, nonce
	}

	ld, nonce := details("")
	if len(nonce) != 32 {
		t.Fatalf("nonce %q, want 32 hex", nonce)
	}
	outer, _ := base64.StdEncoding.DecodeString(loginState(t, ld))
	var params oauth2.LoginURLParams
	if err := json.Unmarshal(outer, &params); err != nil {
		t.Fatal(err)
	}
	inner, _ := base64.StdEncoding.DecodeString(params.State)
	if !strings.Contains(string(inner), "."+oauth2.NonceHash(nonce)+":") {
		t.Errorf("state %q does not carry the nonce's hash", inner)
	}
	if _, again := details(nonce); again != nonce {
		t.Errorf("a second login tab got nonce %q, want the browser's %q", again, nonce)
	}
	if _, other := details("not-a-nonce"); other == nonce || len(other) != 32 {
		t.Errorf("a malformed cookie gave nonce %q", other)
	}

	callback := func(cookie string) *CodedAPIError {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/login/oauth2/auth", nil)
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: ssoStateCookieName, Value: cookie})
		}
		code, state := "code-1", loginState(t, ld)
		_, err := getLoginOauth2AuthResponse(authApi.LoginOauth2AuthParams{
			HTTPRequest: r, Body: &models.LoginOauth2AuthRequest{Code: &code, State: &state},
		}, providers)
		return err
	}
	stateErr := func(err *CodedAPIError) bool {
		return err != nil && strings.Contains(err.APIError.DetailedMessage, "SSO state")
	}
	if err := callback(""); !stateErr(err) {
		t.Errorf("callback without the cookie: %+v, want a state error", err)
	}
	if err := callback("fedcba9876543210fedcba9876543210"); !stateErr(err) {
		t.Errorf("callback with another browser's cookie: %+v, want a state error", err)
	}
	// With the browser's cookie the state passes, and the stub IdP then
	// refuses the code: the error is past the state check.
	hits := s.idpHits.Load()
	if err := callback(nonce); err == nil || stateErr(err) {
		t.Errorf("callback with the browser's cookie: %+v, want the code exchange's error", err)
	}
	if s.idpHits.Load() == hits {
		t.Error("the code was not exchanged at the IdP")
	}
}
