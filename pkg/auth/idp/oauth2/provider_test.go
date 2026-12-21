// This file is part of MinIO Console Server
// Copyright (c) 2021 MinIO, Inc.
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
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/minio/console/pkg/auth/token"
	"github.com/minio/console/pkg/auth/utils"
	"github.com/stretchr/testify/assert"
	"golang.org/x/oauth2"
)

type Oauth2configMock struct{}

var (
	oauth2ConfigExchangeMock                 func(ctx context.Context, code string, opts ...oauth2.AuthCodeOption) (*oauth2.Token, error)
	oauth2ConfigAuthCodeURLMock              func(state string, opts ...oauth2.AuthCodeOption) string
	oauth2ConfigPasswordCredentialsTokenMock func(ctx context.Context, username, password string) (*oauth2.Token, error)
	oauth2ConfigClientMock                   func(ctx context.Context, t *oauth2.Token) *http.Client
	oauth2ConfigokenSourceMock               func(ctx context.Context, t *oauth2.Token) oauth2.TokenSource
)

func (ac Oauth2configMock) Exchange(ctx context.Context, code string, opts ...oauth2.AuthCodeOption) (*oauth2.Token, error) {
	return oauth2ConfigExchangeMock(ctx, code, opts...)
}

func (ac Oauth2configMock) AuthCodeURL(state string, opts ...oauth2.AuthCodeOption) string {
	return oauth2ConfigAuthCodeURLMock(state, opts...)
}

func (ac Oauth2configMock) PasswordCredentialsToken(ctx context.Context, username, password string) (*oauth2.Token, error) {
	return oauth2ConfigPasswordCredentialsTokenMock(ctx, username, password)
}

func (ac Oauth2configMock) Client(ctx context.Context, t *oauth2.Token) *http.Client {
	return oauth2ConfigClientMock(ctx, t)
}

func (ac Oauth2configMock) TokenSource(ctx context.Context, t *oauth2.Token) oauth2.TokenSource {
	return oauth2ConfigokenSourceMock(ctx, t)
}

func TestGenerateLoginURL(t *testing.T) {
	funcAssert := assert.New(t)
	oauth2Provider := Provider{
		oauth2Config: Oauth2configMock{},
	}
	// Test-1 : GenerateLoginURL() generates URL correctly with provided state
	oauth2ConfigAuthCodeURLMock = func(state string, _ ...oauth2.AuthCodeOption) string {
		// Internally we are testing the private method getRandomStateWithHMAC, this function should always returns
		// a non-empty string
		return state
	}
	url := oauth2Provider.GenerateLoginURL(DefaultDerivedKey, "testIDP", "0123456789abcdef0123456789abcdef")
	funcAssert.NotEqual("", url)
}

func TestSTSDuration(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	cases := []struct {
		name      string
		env       string
		token     time.Duration // the IdP token's remaining lifetime
		renewable bool
		longest   time.Duration
		want      time.Duration
	}{
		// With a refresh token (fork note 32): the IdP's lifetime, at
		// least 15 min, at most the longest session.
		{"renewable, short token", "", 5 * time.Minute, true, 12 * time.Hour, 15 * time.Minute},
		{"renewable, hour token", "", time.Hour, true, 12 * time.Hour, time.Hour},
		{"renewable, env ignored", "8h", 5 * time.Minute, true, 8 * time.Hour, 15 * time.Minute},
		{"renewable, near the longest end", "", time.Hour, true, 20 * time.Minute, 20 * time.Minute},
		// Without one, as before.
		{"not renewable, env", "8h", 5 * time.Minute, false, 8 * time.Hour, 8 * time.Hour},
		{"not renewable, env in days", "7d", 5 * time.Minute, false, 7 * 24 * time.Hour, 7 * 24 * time.Hour},
		{"not renewable, no env", "", time.Hour, false, 12 * time.Hour, time.Hour},
		{"not renewable, no env, short token", "", 5 * time.Minute, false, 12 * time.Hour, 15 * time.Minute},
		{"not renewable, no env, long token", "", 48 * time.Hour, false, 12 * time.Hour, 12 * time.Hour},
		{"not renewable, invalid env", "7days", time.Hour, false, 12 * time.Hour, time.Hour},
	}
	for _, c := range cases {
		t.Setenv(token.ConsoleSTSDuration, c.env)
		if got := stsDuration(now.Add(c.token), now, c.renewable, c.longest); got != c.want {
			t.Errorf("%s: stsDuration = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestValidateOauth2State: a state is accepted for StateLifetime, only with
// the nonce it was issued for, and its errors give no HMAC (fork note 34).
func TestValidateOauth2State(t *testing.T) {
	key := func() []byte { return []byte("state-key-for-the-test-32-bytes!") }
	now := time.Unix(1_800_000_000, 0)
	nonce := "0123456789abcdef0123456789abcdef"
	sign := func(msg string) string {
		return base64.StdEncoding.EncodeToString([]byte(msg + ":" + utils.ComputeHmac256(msg, key())))
	}
	good := GetRandomStateWithHMAC(25, key, nonce, now)
	cases := []struct {
		name  string
		state string
		nonce string
		at    time.Time
		want  error
	}{
		{"fresh, same browser", good, nonce, now, nil},
		{"URL-escaped", url.QueryEscape(good), nonce, now, nil},
		{"29 minutes later", good, nonce, now.Add(29 * time.Minute), nil},
		{"31 minutes later", good, nonce, now.Add(31 * time.Minute), errStateExpired},
		{"issued 31 minutes ahead", good, nonce, now.Add(-31 * time.Minute), errStateExpired},
		{"another browser", good, "fedcba9876543210fedcba9876543210", now, errStateOtherBrowser},
		{"no cookie", good, "", now, errStateOtherBrowser},
		{"state of the old form", sign("EXEC4AMKUGQ5JNDLJJLCDECQN"), nonce, now, errStateInvalid},
		{"wrong HMAC", base64.StdEncoding.EncodeToString([]byte("abc.1800000000." + NonceHash(nonce) + ":0000")), nonce, now, errStateInvalid},
		{"not base64", "%%%", nonce, now, errStateInvalid},
		{"time not a number", sign("abc.soon." + NonceHash(nonce)), nonce, now, errStateInvalid},
	}
	for _, c := range cases {
		if err := validateOauth2State(c.state, c.nonce, key, c.at); err != c.want {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
	// No error names the expected HMAC (before, it signed any state).
	forged := base64.StdEncoding.EncodeToString([]byte("chosen:0000"))
	err := validateOauth2State(forged, nonce, key, now)
	if err == nil || strings.Contains(err.Error(), utils.ComputeHmac256("chosen", key())) {
		t.Errorf("forged state: %v", err)
	}
}
