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
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/minio/console/pkg/auth/token"
	"github.com/minio/console/pkg/auth/utils"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/minio/minio-go/v7/pkg/set"
	"golang.org/x/crypto/pbkdf2"
	"golang.org/x/oauth2"
	xoauth2 "golang.org/x/oauth2"
)

type Configuration interface {
	Exchange(ctx context.Context, code string, opts ...xoauth2.AuthCodeOption) (*xoauth2.Token, error)
	AuthCodeURL(state string, opts ...xoauth2.AuthCodeOption) string
	PasswordCredentialsToken(ctx context.Context, username, password string) (*xoauth2.Token, error)
	Client(ctx context.Context, t *xoauth2.Token) *http.Client
	TokenSource(ctx context.Context, t *xoauth2.Token) xoauth2.TokenSource
}

type Config struct {
	xoauth2.Config
}

// DiscoveryDoc - parses the output from openid-configuration
// for example https://accounts.google.com/.well-known/openid-configuration
type DiscoveryDoc struct {
	Issuer                           string   `json:"issuer,omitempty"`
	AuthEndpoint                     string   `json:"authorization_endpoint,omitempty"`
	TokenEndpoint                    string   `json:"token_endpoint,omitempty"`
	UserInfoEndpoint                 string   `json:"userinfo_endpoint,omitempty"`
	RevocationEndpoint               string   `json:"revocation_endpoint,omitempty"`
	JwksURI                          string   `json:"jwks_uri,omitempty"`
	ResponseTypesSupported           []string `json:"response_types_supported,omitempty"`
	SubjectTypesSupported            []string `json:"subject_types_supported,omitempty"`
	IDTokenSigningAlgValuesSupported []string `json:"id_token_signing_alg_values_supported,omitempty"`
	ScopesSupported                  []string `json:"scopes_supported,omitempty"`
	TokenEndpointAuthMethods         []string `json:"token_endpoint_auth_methods_supported,omitempty"`
	ClaimsSupported                  []string `json:"claims_supported,omitempty"`
	CodeChallengeMethodsSupported    []string `json:"code_challenge_methods_supported,omitempty"`
}

func (ac Config) Exchange(ctx context.Context, code string, opts ...xoauth2.AuthCodeOption) (*xoauth2.Token, error) {
	return ac.Config.Exchange(ctx, code, opts...)
}

func (ac Config) AuthCodeURL(state string, opts ...xoauth2.AuthCodeOption) string {
	return ac.Config.AuthCodeURL(state, opts...)
}

func (ac Config) PasswordCredentialsToken(ctx context.Context, username, password string) (*xoauth2.Token, error) {
	return ac.Config.PasswordCredentialsToken(ctx, username, password)
}

func (ac Config) Client(ctx context.Context, t *xoauth2.Token) *http.Client {
	return ac.Config.Client(ctx, t)
}

func (ac Config) TokenSource(ctx context.Context, t *xoauth2.Token) xoauth2.TokenSource {
	return ac.Config.TokenSource(ctx, t)
}

// Provider is a wrapper of the oauth2 configuration and the oidc provider
type Provider struct {
	// oauth2Config is an interface configuration that contains the following fields
	// Config{
	// 	 IDPName string
	//	 ClientSecret string
	//	 RedirectURL string
	//	 Endpoint oauth2.Endpoint
	//	 Scopes []string
	// }
	// - IDPName is the public identifier for this application
	// - ClientSecret is a shared secret between this application and the authorization server
	// - RedirectURL is the URL to redirect users going through
	//   the OAuth flow, after the resource owner's URLs.
	// - Endpoint contains the resource server's token endpoint
	//   URLs. These are constants specific to each server and are
	//   often available via site-specific packages, such as
	//   google.Endpoint or github.Endpoint.
	// - Scopes specifies optional requested permissions.
	IDPName string
	// if enabled means that we need extrace access_token as well
	UserInfo     bool
	RefreshToken string
	// RevokeType is the token revoke type the session's STS credentials
	// are issued with (fork note 33).
	RevokeType string
	// RefreshTokenFits tells whether a refresh token fits in the
	// session's refresh cookie; nil means it does (fork note 40).
	RefreshTokenFits func(refreshToken string) bool
	oauth2Config     Configuration
	client           *http.Client
}

// DefaultDerivedKey is the key used to compute the HMAC for signing the oauth state parameter
// its derived using pbkdf on CONSOLE_IDP_HMAC_PASSPHRASE with CONSOLE_IDP_HMAC_SALT
var DefaultDerivedKey = func() []byte {
	return pbkdf2.Key([]byte(getPassphraseForIDPHmac()), []byte(getSaltForIDPHmac()), 4096, 32, sha1.New)
}

const (
	schemeHTTP  = "http"
	schemeHTTPS = "https"
)

func getLoginCallbackURL(r *http.Request) string {
	scheme := getSourceScheme(r)
	if scheme == "" {
		if r.TLS != nil {
			scheme = schemeHTTPS
		} else {
			scheme = schemeHTTP
		}
	}

	redirectURL := scheme + "://" + r.Host + "/oauth_callback"
	_, err := url.Parse(redirectURL)
	if err != nil {
		panic(err)
	}
	return redirectURL
}

var requiredResponseTypes = set.CreateStringSet("code")

// NewOauth2ProviderClient instantiates a new oauth2 client using the configured credentials
// it returns a *Provider object that contains the necessary configuration to initiate an
// oauth2 authentication flow.
//
// We only support Authentication with the Authorization Code Flow - spec:
// https://openid.net/specs/openid-connect-core-1_0.html#CodeFlowAuth
func NewOauth2ProviderClient(scopes []string, r *http.Request, httpClient *http.Client) (*Provider, error) {
	ddoc, err := parseDiscoveryDoc(r.Context(), GetIDPURL(), httpClient)
	if err != nil {
		return nil, err
	}

	supportedResponseTypes := set.NewStringSet()
	for _, responseType := range ddoc.ResponseTypesSupported {
		// FIXME: ResponseTypesSupported is a JSON array of strings - it
		// may not actually have strings with spaces inside them -
		// making the following code unnecessary.
		for _, s := range strings.Fields(responseType) {
			supportedResponseTypes.Add(s)
		}
	}
	isSupported := requiredResponseTypes.Difference(supportedResponseTypes).IsEmpty()

	if !isSupported {
		return nil, fmt.Errorf("expected 'code' response type - got %s, login not allowed", ddoc.ResponseTypesSupported)
	}

	// If provided scopes are empty we use a default list or the user configured list
	if len(scopes) == 0 {
		scopes = strings.Split(getIDPScopes(), ",")
	}

	redirectURL := GetIDPCallbackURL()

	if GetIDPCallbackURLDynamic() {
		// dynamic redirect if set, will generate redirect URLs
		// dynamically based on incoming requests.
		redirectURL = getLoginCallbackURL(r)
	}

	// add "openid" scope always.
	scopes = append(scopes, "openid")

	client := new(Provider)
	client.oauth2Config = &xoauth2.Config{
		ClientID:     GetIDPClientID(),
		ClientSecret: GetIDPSecret(),
		RedirectURL:  redirectURL,
		Endpoint: oauth2.Endpoint{
			AuthURL:  ddoc.AuthEndpoint,
			TokenURL: ddoc.TokenEndpoint,
		},
		Scopes: scopes,
	}

	client.IDPName = GetIDPClientID()
	client.UserInfo = GetIDPUserInfo()
	client.client = httpClient

	return client, nil
}

var defaultScopes = []string{"openid", "profile", "email"}

// NewOauth2ProviderClientByName returns a provider if present specified by the input name of the provider.
func (ois OpenIDPCfg) NewOauth2ProviderClientByName(name string, scopes []string, r *http.Request, clnt *http.Client) (provider *Provider, err error) {
	oi, ok := ois[name]
	if !ok {
		return nil, fmt.Errorf("%s IDP provider does not exist", name)
	}
	return oi.GetOauth2Provider(name, scopes, r, clnt)
}

// NewOauth2ProviderClient instantiates a new oauth2 client using the
// `OpenIDPCfg` configuration struct. It returns a *Provider object that
// contains the necessary configuration to initiate an oauth2 authentication
// flow.
//
// We only support Authentication with the Authorization Code Flow - spec:
// https://openid.net/specs/openid-connect-core-1_0.html#CodeFlowAuth
func (ois OpenIDPCfg) NewOauth2ProviderClient(scopes []string, r *http.Request, clnt *http.Client) (provider *Provider, providerCfg ProviderConfig, err error) {
	for name, oi := range ois {
		provider, err = oi.GetOauth2Provider(name, scopes, r, clnt)
		if err != nil {
			// Upon error look for the next IDP.
			continue
		}
		// Upon success return right away.
		providerCfg = oi
		break
	}
	return provider, providerCfg, err
}

type User struct {
	AppMetadata       map[string]interface{} `json:"app_metadata"`
	Blocked           bool                   `json:"blocked"`
	CreatedAt         string                 `json:"created_at"`
	Email             string                 `json:"email"`
	EmailVerified     bool                   `json:"email_verified"`
	FamilyName        string                 `json:"family_name"`
	GivenName         string                 `json:"given_name"`
	Identities        []interface{}          `json:"identities"`
	LastIP            string                 `json:"last_ip"`
	LastLogin         string                 `json:"last_login"`
	LastPasswordReset string                 `json:"last_password_reset"`
	LoginsCount       int                    `json:"logins_count"`
	MultiFactor       string                 `json:"multifactor"`
	Name              string                 `json:"name"`
	Nickname          string                 `json:"nickname"`
	PhoneNumber       string                 `json:"phone_number"`
	PhoneVerified     bool                   `json:"phone_verified"`
	Picture           string                 `json:"picture"`
	UpdatedAt         string                 `json:"updated_at"`
	UserID            string                 `json:"user_id"`
	UserMetadata      map[string]interface{} `json:"user_metadata"`
	Username          string                 `json:"username"`
}

// StateKeyFunc - is a function that returns a key used in OAuth Authorization
// flow state generation and verification.
type StateKeyFunc func() []byte

// minSTSDuration is the shortest STS session the server issues.
const minSTSDuration = 15 * time.Minute

// stsDuration is the lifetime to ask for a session's STS credentials,
// given the expiry of the IdP's tokens. A session with a refresh token is
// renewed by the console (fork note 32): its credentials live as long as
// the IdP's tokens, so that the IdP's end of the session reaches the
// console within one lifetime, and longest bounds them. Without a refresh
// token, as before: CONSOLE_STS_DURATION if it is set, else the IdP's
// tokens, at most 12h.
func stsDuration(tokenExpiry, now time.Time, renewable bool, longest time.Duration) time.Duration {
	expiration := 12 * time.Hour
	if renewable {
		expiration = longest
	} else if d, ok := token.ConsoleSTSDurationFromEnv(); ok {
		return max(d, minSTSDuration)
	}
	if exp := tokenExpiry.Sub(now); exp < expiration {
		expiration = exp
	}
	// Minimum duration in S3 spec is 15 minutes, do not bother returning
	// an error to the user and force the minimum duration instead
	return max(expiration, minSTSDuration)
}

// webIdentityToken is the STS request's token for the IdP's tokens.
func (client *Provider) webIdentityToken(oauth2Token *xoauth2.Token, expiration time.Duration) (*credentials.WebIdentityToken, error) {
	idToken, ok := oauth2Token.Extra("id_token").(string)
	if !ok || idToken == "" {
		return nil, errors.New("missing id_token")
	}
	token := &credentials.WebIdentityToken{
		Token:  idToken,
		Expiry: int(expiration.Seconds()),
	}
	if client.UserInfo { // look for access_token only if userinfo is requested.
		accessToken := oauth2Token.Extra("access_token")
		if accessToken == nil {
			return nil, errors.New("missing access_token")
		}
		token.AccessToken = accessToken.(string)
		refreshToken := oauth2Token.Extra("refresh_token")
		if refreshToken != nil {
			token.RefreshToken = refreshToken.(string)
		} else { //nolint:revive,staticcheck
			// TODO in Nov 2026 : add an error when the refresh token is not found.
			// This is not done yet because users may not have access_offline scope
			// and this may break their deployments
		}
	}
	return token, nil
}

// stsCredentials asks the server for STS credentials with the IdP's tokens
// that getToken returns.
func (client *Provider) stsCredentials(roleARN string, getToken func() (*xoauth2.Token, error), longest time.Duration) *credentials.Credentials {
	getWebTokenExpiry := func() (*credentials.WebIdentityToken, error) {
		oauth2Token, err := getToken()
		if err != nil {
			return nil, err
		}
		if !oauth2Token.Valid() {
			return nil, errors.New("invalid token")
		}
		client.RefreshToken = oauth2Token.RefreshToken
		expiration := stsDuration(oauth2Token.Expiry, time.Now().UTC(), client.RefreshToken != "", longest)
		return client.webIdentityToken(oauth2Token, expiration)
	}
	return credentials.New(&credentials.STSWebIdentity{
		Client:              client.client,
		STSEndpoint:         GetSTSEndpoint(),
		GetWebIDTokenExpiry: getWebTokenExpiry,
		RoleARN:             roleARN,
		TokenRevokeType:     client.RevokeType,
	})
}

// VerifyIdentity will contact the configured IDP to the user identity based on the authorization code and state
// if the user is valid, then it will contact MinIO to get valid sts credentials based on the identity provided by the IDP
func (client *Provider) VerifyIdentity(ctx context.Context, code, state, nonce, roleARN string, keyFunc StateKeyFunc) (*credentials.Credentials, error) {
	// verify the provided state is valid (prevents CSRF attacks)
	if err := validateOauth2State(state, nonce, keyFunc, time.Now()); err != nil {
		return nil, err
	}
	exchange := func() (*xoauth2.Token, error) {
		customCtx := context.WithValue(ctx, oauth2.HTTPClient, client.client)
		signIn, err := client.oauth2Config.Exchange(customCtx, code)
		if err != nil || signIn.RefreshToken == "" {
			return signIn, err
		}
		return client.renewableAtSignIn(customCtx, signIn), nil
	}
	return client.stsCredentials(roleARN, exchange, token.GetConsoleSTSDuration()), nil
}

// renewableAtSignIn returns the tokens of a session the console can renew
// (fork note 40): the IdP answers a refresh with an id_token, which the
// renewal needs for its STS request, and the refresh token fits in the
// refresh cookie. It refreshes once now and returns the refreshed tokens,
// since an IdP that rotates refresh tokens has then revoked the first
// one. Otherwise it returns the sign-in's tokens without their refresh
// token: a session that is not renewed, as before fork note 32.
func (client *Provider) renewableAtSignIn(ctx context.Context, signIn *xoauth2.Token) *xoauth2.Token {
	notRenewable := *signIn
	notRenewable.RefreshToken = ""
	refreshed, err := client.oauth2Config.TokenSource(ctx, &xoauth2.Token{RefreshToken: signIn.RefreshToken}).Token()
	if err != nil {
		return &notRenewable
	}
	if idToken, _ := refreshed.Extra("id_token").(string); idToken == "" {
		return &notRenewable
	}
	if client.RefreshTokenFits != nil && !client.RefreshTokenFits(refreshed.RefreshToken) {
		return &notRenewable
	}
	return refreshed
}

// Renew exchanges the IdP's refresh token for new tokens and returns STS
// credentials for them that live at most longest (fork note 32). After
// the credentials are retrieved, client.RefreshToken holds the refresh
// token to keep: the IdP's new one, or the old one if it sent none.
func (client *Provider) Renew(ctx context.Context, refreshToken, roleARN string, longest time.Duration) *credentials.Credentials {
	refresh := func() (*xoauth2.Token, error) {
		customCtx := context.WithValue(ctx, oauth2.HTTPClient, client.client)
		return client.oauth2Config.TokenSource(customCtx, &xoauth2.Token{RefreshToken: refreshToken}).Token()
	}
	return client.stsCredentials(roleARN, refresh, longest)
}

func (client *Provider) VerifyIdentityForOperator(ctx context.Context, code, state, nonce string, keyFunc StateKeyFunc) (*xoauth2.Token, error) {
	// verify the provided state is valid (prevents CSRF attacks)
	if err := validateOauth2State(state, nonce, keyFunc, time.Now()); err != nil {
		return nil, err
	}
	customCtx := context.WithValue(ctx, oauth2.HTTPClient, client.client)
	oauth2Token, err := client.oauth2Config.Exchange(customCtx, code)
	if err != nil {
		return nil, err
	}
	if !oauth2Token.Valid() {
		return nil, errors.New("invalid token")
	}
	return oauth2Token, nil
}

// StateLifetime is how long an SSO state is accepted after it was issued:
// Keycloak's default Login timeout, the time the IdP gives a sign-in
// (fork note 34, D39).
const StateLifetime = 30 * time.Minute

// StateError is an SSO state the console refuses: the client's request is
// wrong, so it is answered 400 (fork note 41).
type StateError struct{ msg string }

func (e *StateError) Error() string { return e.msg }

// State errors. They name no secret: before fork note 34 the HMAC error
// gave the expected HMAC, which signed any state.
var (
	// ErrStateInvalid is also the error of a state that does not decode.
	ErrStateInvalid      = &StateError{"SSO state is invalid, sign in again"}
	errStateInvalid      = ErrStateInvalid
	errStateExpired      = &StateError{"SSO state has expired, sign in again"}
	errStateOtherBrowser = &StateError{"SSO state was issued to another browser, sign in again"}
)

// NonceHash is the form of a browser's SSO nonce the state carries.
func NonceHash(nonce string) string {
	sum := sha256.Sum256([]byte(nonce))
	return hex.EncodeToString(sum[:])
}

// validateOauth2State validates the provided state was originated using the same
// instance (or one configured using the same secrets) of Console, this is basically used to prevent CSRF attacks
// https://security.stackexchange.com/questions/20187/oauth2-cross-site-request-forgery-and-state-parameter
//
// The signed part also holds when the state was issued and the hash of
// the nonce of the browser it was issued to (fork note 34): the state is
// accepted for StateLifetime, and only with that browser's sso-state
// cookie, so that a code and state obtained in one browser do not sign
// another one in (login CSRF).
func validateOauth2State(state, nonce string, keyFunc StateKeyFunc, now time.Time) error {
	// state contains a base64 encoded string that may ends with "==", the browser encodes that to "%3D%3D"
	// query unescape is need it before trying to decode the base64 string
	encodedMessage, err := url.QueryUnescape(state)
	if err != nil {
		return errStateInvalid
	}
	// decode the state parameter value
	message, err := base64.StdEncoding.DecodeString(encodedMessage)
	if err != nil {
		return errStateInvalid
	}
	s := strings.Split(string(message), ":")
	// Validate that the decoded message has the right format "message:hmac"
	if len(s) != 2 {
		return errStateInvalid
	}
	// extract the state and hmac
	incomingState, incomingHmac := s[0], s[1]
	// validate that hmac(incomingState + pbkdf2(secret, salt)) == incomingHmac
	calculatedHmac := utils.ComputeHmac256(incomingState, keyFunc())
	if !hmac.Equal([]byte(calculatedHmac), []byte(incomingHmac)) {
		return errStateInvalid
	}
	// random.issued.nonce-hash
	parts := strings.Split(incomingState, ".")
	if len(parts) != 3 {
		return errStateInvalid
	}
	issued, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return errStateInvalid
	}
	if age := now.Sub(time.Unix(issued, 0)); age > StateLifetime || age < -StateLifetime {
		return errStateExpired
	}
	if nonce == "" || !hmac.Equal([]byte(NonceHash(nonce)), []byte(parts[2])) {
		return errStateOtherBrowser
	}
	return nil
}

func parseDiscoveryDoc(ctx context.Context, ustr string, httpClient *http.Client) (DiscoveryDoc, error) {
	d := DiscoveryDoc{}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ustr, nil)
	if err != nil {
		return d, err
	}
	clnt := http.Client{
		Transport: httpClient.Transport,
	}
	resp, err := clnt.Do(req)
	if err != nil {
		return d, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return d, err
	}
	dec := json.NewDecoder(resp.Body)
	if err = dec.Decode(&d); err != nil {
		return d, err
	}
	return d, nil
}

// GetRandomStateWithHMAC computes message + hmac(message, pbkdf2(key, salt)) to be used as state during the oauth authorization.
// The message is random.issued.hash(nonce): the state expires and is bound
// to the browser holding the nonce (fork note 34).
func GetRandomStateWithHMAC(length int, keyFunc StateKeyFunc, nonce string, now time.Time) string {
	state := fmt.Sprintf("%s.%d.%s", utils.RandomCharString(length), now.Unix(), NonceHash(nonce))
	mac := utils.ComputeHmac256(state, keyFunc())
	return base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", state, mac)))
}

type LoginURLParams struct {
	State   string `json:"state"`
	IDPName string `json:"idp_name"`
}

// GenerateLoginURL returns a new login URL based on the configured IDP
func (client *Provider) GenerateLoginURL(keyFunc StateKeyFunc, iDPName, nonce string) string {
	// generates random state and sign it using HMAC256
	state := GetRandomStateWithHMAC(25, keyFunc, nonce, time.Now())

	configureID := "_"

	if iDPName != "" {
		configureID = iDPName
	}

	lgParams := LoginURLParams{
		State:   state,
		IDPName: configureID,
	}

	jsonEnc, err := json.Marshal(lgParams)
	if err != nil {
		return ""
	}

	stEncode := base64.StdEncoding.EncodeToString(jsonEnc)
	loginURL := client.oauth2Config.AuthCodeURL(stEncode)

	return strings.TrimSpace(loginURL)
}
