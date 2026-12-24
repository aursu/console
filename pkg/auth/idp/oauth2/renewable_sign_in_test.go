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

package oauth2

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	xoauth2 "golang.org/x/oauth2"
)

// TestRenewableAtSignIn: a session is renewable only when the IdP answers
// a refresh with an id_token and the refresh token fits in the cookie;
// the refreshed tokens are kept (fork note 40).
func TestRenewableAtSignIn(t *testing.T) {
	var answer atomic.Value // the token endpoint's JSON, or "" to refuse
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		w.Header().Set("Content-Type", "application/json")
		a, _ := answer.Load().(string)
		if a == "" || r.Form.Get("grant_type") != "refresh_token" || r.Form.Get("refresh_token") != "rt-1" {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":"invalid_grant"}`)
			return
		}
		fmt.Fprint(w, a)
	}))
	defer idp.Close()
	signIn := (&xoauth2.Token{AccessToken: "at-1", RefreshToken: "rt-1", Expiry: time.Now().Add(5 * time.Minute)}).
		WithExtra(map[string]any{"id_token": "idt-1"})
	const withIDToken = `{"access_token":"at-2","token_type":"Bearer","expires_in":300,"refresh_token":"rt-2","id_token":"idt-2"}`
	for _, c := range []struct {
		name      string
		answer    string
		fits      bool
		wantRT    string
		wantIDTok string
	}{
		{"id_token on refresh", withIDToken, true, "rt-2", "idt-2"},
		{"no id_token on refresh", `{"access_token":"at-2","token_type":"Bearer","expires_in":300,"refresh_token":"rt-2"}`, true, "", "idt-1"},
		{"refresh refused", "", true, "", "idt-1"},
		{"refresh cookie too large", withIDToken, false, "", "idt-1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			answer.Store(c.answer)
			client := &Provider{
				oauth2Config:     &xoauth2.Config{ClientID: "console", ClientSecret: "secret", Endpoint: xoauth2.Endpoint{TokenURL: idp.URL}},
				RefreshTokenFits: func(string) bool { return c.fits },
			}
			got := client.renewableAtSignIn(context.Background(), signIn)
			idTok, _ := got.Extra("id_token").(string)
			if got.RefreshToken != c.wantRT || idTok != c.wantIDTok {
				t.Errorf("refresh token %q, id_token %q; want %q, %q", got.RefreshToken, idTok, c.wantRT, c.wantIDTok)
			}
		})
	}
	if signIn.RefreshToken != "rt-1" {
		t.Errorf("the sign-in's token was changed: refresh token %q", signIn.RefreshToken)
	}
}
