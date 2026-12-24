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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	authApi "github.com/minio/console/api/operations/auth"
	"github.com/minio/console/models"
)

// TestSSOStateRefusedAs400: a callback whose state does not decode, names
// no configured IdP, or fails the state check is the client's error, 400
// (fork note 41).
func TestSSOStateRefusedAs400(t *testing.T) {
	newRenewalStand(t) // a stub IdP configured as "kc"
	providers := minIOConfig().OpenIDProviders
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	for _, c := range []struct{ name, state string }{
		{"not base64", "%%%"},
		{"not JSON", b64("not json")},
		{"unknown IdP", b64(`{"state":"x","idp_name":"nope"}`)},
		{"state check fails", b64(`{"state":"` + b64("abc.1.def:0000") + `","idp_name":"kc"}`)},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/api/v1/login/oauth2/auth", nil)
			code, state := "code-1", c.state
			_, err := getLoginOauth2AuthResponse(authApi.LoginOauth2AuthParams{
				HTTPRequest: r, Body: &models.LoginOauth2AuthRequest{Code: &code, State: &state},
			}, providers)
			if err == nil || err.Code != http.StatusBadRequest || !strings.Contains(err.APIError.Message, "SSO state") {
				t.Errorf("answer %+v, want 400 with an SSO state message", err)
			}
		})
	}
}
