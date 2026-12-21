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
	"testing"
	"time"

	authApi "github.com/minio/console/api/operations/auth"
	"github.com/minio/console/models"
	"github.com/minio/console/pkg/auth"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// revokeStand is a MinIO server stub: AssumeRole answers with
// credentials, revoke-tokens records the type it was asked for.
type revokeStand struct {
	srv         *httptest.Server
	mu          sync.Mutex
	stsTypes    []string // TokenRevokeType of each AssumeRole
	revokeTypes []string // tokenRevokeType of each revoke-tokens
	revokeCode  int
}

func newRevokeStand(t *testing.T) *revokeStand {
	s := &revokeStand{revokeCode: http.StatusNoContent}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		switch {
		case strings.HasPrefix(r.URL.Path, "/minio/admin/v3/revoke-tokens/"):
			s.revokeTypes = append(s.revokeTypes, r.URL.Query().Get("tokenRevokeType"))
			w.WriteHeader(s.revokeCode)
		default:
			_ = r.ParseForm()
			if r.Form.Get("Action") != "AssumeRole" {
				http.Error(w, "unexpected request", http.StatusBadRequest)
				return
			}
			s.stsTypes = append(s.stsTypes, r.Form.Get("TokenRevokeType"))
			exp := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
			fmt.Fprintf(w, `<AssumeRoleResponse xmlns="https://sts.amazonaws.com/doc/2011-06-15/"><AssumeRoleResult><Credentials><AccessKeyId>AK</AccessKeyId><SecretAccessKey>SK</SecretAccessKey><SessionToken>ST</SessionToken><Expiration>%s</Expiration></Credentials></AssumeRoleResult></AssumeRoleResponse>`, exp)
		}
	}))
	t.Cleanup(s.srv.Close)
	t.Setenv("CONSOLE_MINIO_SERVER", s.srv.URL)
	return s
}

// TestSignInRevokeType: a key and secret sign-in asks for its STS
// credentials with a revoke type of its own (fork note 33).
func TestSignInRevokeType(t *testing.T) {
	s := newRevokeStand(t)
	var types []string
	for range 2 {
		creds, err := getConsoleCredentials("webuser1", "secret-123", s.srv.Client())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := creds.Get(); err != nil {
			t.Fatal(err)
		}
		types = append(types, creds.GetRevokeType())
	}
	if len(s.stsTypes) != 2 || s.stsTypes[0] != types[0] || s.stsTypes[1] != types[1] {
		t.Fatalf("AssumeRole types %q, sessions %q", s.stsTypes, types)
	}
	if !strings.HasPrefix(types[0], "console-") || types[0] == types[1] {
		t.Errorf("revoke types %q: want console-<16 hex>, one per session", types)
	}
}

// TestLogoutRevokesSessionCredentials: the logout revokes the session's
// own revoke type on the server, never anything for a session without
// one, and logs out even when the revocation fails (fork note 33).
func TestLogoutRevokesSessionCredentials(t *testing.T) {
	s := newRevokeStand(t)
	session := &models.Principal{STSAccessKeyID: "AK", STSSecretAccessKey: "SK", STSSessionToken: "ST"}
	logoutRequest := func(revokeType string) authApi.LogoutParams {
		v := credentials.Value{AccessKeyID: "AK", SecretAccessKey: "SK", SessionToken: "ST"}
		tok, err := auth.NewEncryptedTokenForSession(&v, "webuser1", nil, revokeType)
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "/api/v1/logout", nil)
		r.AddCookie(&http.Cookie{Name: "token", Value: tok})
		return authApi.LogoutParams{HTTPRequest: r, Body: &models.LogoutRequest{}}
	}

	if err := getLogoutResponse(session, logoutRequest("console-0123456789abcdef")); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if len(s.revokeTypes) != 1 || s.revokeTypes[0] != "console-0123456789abcdef" {
		t.Fatalf("revoke-tokens calls %q, want one for console-0123456789abcdef", s.revokeTypes)
	}

	if err := getLogoutResponse(session, logoutRequest("")); err != nil {
		t.Fatalf("logout without a type: %v", err)
	}
	if len(s.revokeTypes) != 1 {
		t.Errorf("a session without a revoke type revoked something: %q", s.revokeTypes)
	}

	s.mu.Lock()
	s.revokeCode = http.StatusForbidden // not retried by madmin
	s.mu.Unlock()
	if err := getLogoutResponse(session, logoutRequest("console-fedcba9876543210")); err != nil {
		t.Errorf("a failed revocation stopped the logout: %v", err)
	}
	if len(s.revokeTypes) < 2 || s.revokeTypes[1] != "console-fedcba9876543210" {
		t.Errorf("revoke-tokens calls %q", s.revokeTypes)
	}
}
