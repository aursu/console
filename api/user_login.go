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

package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-openapi/runtime"
	"github.com/go-openapi/runtime/middleware"
	"github.com/minio/console/api/operations"
	authApi "github.com/minio/console/api/operations/auth"
	"github.com/minio/console/models"
	"github.com/minio/console/pkg/auth"
	"github.com/minio/console/pkg/auth/idp/oauth2"
	"github.com/minio/madmin-go/v3"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/minio/pkg/v3/env"
	xnet "github.com/minio/pkg/v3/net"
)

func registerLoginHandlers(api *operations.ConsoleAPI) {
	// GET login strategy
	api.AuthLoginDetailHandler = authApi.LoginDetailHandlerFunc(func(params authApi.LoginDetailParams) middleware.Responder {
		loginDetails, nonce, err := getLoginDetailsResponse(params, minIOConfig().OpenIDProviders)
		if err != nil {
			return authApi.NewLoginDetailDefault(err.Code).WithPayload(err.APIError)
		}
		if nonce == "" {
			return authApi.NewLoginDetailOK().WithPayload(loginDetails)
		}
		// The SSO states of the login URLs are bound to this cookie
		// (fork note 34).
		return middleware.ResponderFunc(func(w http.ResponseWriter, p runtime.Producer) {
			cookie := ssoStateCookie(nonce, oauth2.StateLifetime)
			http.SetCookie(w, &cookie)
			authApi.NewLoginDetailOK().WithPayload(loginDetails).WriteResponse(w, p)
		})
	})
	// POST login using user credentials
	api.AuthLoginHandler = authApi.LoginHandlerFunc(func(params authApi.LoginParams) middleware.Responder {
		loginResponse, err := getLoginResponse(params)
		if err != nil {
			return authApi.NewLoginDefault(err.Code).WithPayload(err.APIError)
		}
		// Custom response writer to set the session cookies
		return middleware.ResponderFunc(func(w http.ResponseWriter, p runtime.Producer) {
			cookie := NewSessionCookieForConsole(loginResponse.SessionID)
			http.SetCookie(w, &cookie)
			authApi.NewLoginNoContent().WriteResponse(w, p)
		})
	})
	// POST login using external IDP
	api.AuthLoginOauth2AuthHandler = authApi.LoginOauth2AuthHandlerFunc(func(params authApi.LoginOauth2AuthParams) middleware.Responder {
		loginResponse, err := getLoginOauth2AuthResponse(params, minIOConfig().OpenIDProviders)
		if err != nil {
			return authApi.NewLoginOauth2AuthDefault(err.Code).WithPayload(err.APIError)
		}
		// Custom response writer to set the session cookies
		return middleware.ResponderFunc(func(w http.ResponseWriter, p runtime.Producer) {
			cookie := NewSessionCookieForConsole(loginResponse.SessionID)
			http.SetCookie(w, &cookie)
			// The SSO state is used (fork note 34).
			expired := ssoStateCookie("", -1)
			http.SetCookie(w, &expired)
			// The refresh token, encrypted, for renewal and the IdP logout
			// (fork note 32); it lives as long as the session cookie.
			if loginResponse.IDPRefreshToken != "" {
				refresh := openIDSessionCookie("idp-refresh-token", loginResponse.IDPRefreshToken, cookie.Expires)
				http.SetCookie(w, &refresh)
			}
			authApi.NewLoginOauth2AuthNoContent().WriteResponse(w, p)
		})
	})
}

// login performs a check of ConsoleCredentials against MinIO, generates some claims and returns the jwt
// for subsequent authentication
func login(credentials ConsoleCredentialsI, sessionFeatures *auth.SessionFeatures) (*string, error) {
	// try to obtain consoleCredentials,
	tokens, err := credentials.Get()
	if err != nil {
		return nil, err
	}

	// if we made it here, the consoleCredentials work, generate a jwt with claims
	token, err := auth.NewEncryptedTokenForSession(&tokens, credentials.GetAccountAccessKey(), sessionFeatures, credentials.GetRevokeType())
	if err != nil {
		LogError("error authenticating user: %v", err)
		return nil, ErrInvalidLogin
	}
	return &token, nil
}

// getAccountInfo will return the current user information
func getAccountInfo(ctx context.Context, client MinioAdmin) (*madmin.AccountInfo, error) {
	accountInfo, err := client.AccountInfo(ctx)
	if err != nil {
		return nil, err
	}
	return &accountInfo, nil
}

// getConsoleCredentials will return ConsoleCredentials interface. The STS
// credentials are issued with a token revoke type of the session's own,
// which the logout revokes (fork note 33).
func getConsoleCredentials(accessKey, secretKey string, client *http.Client) (*ConsoleCredentials, error) {
	revokeType, err := auth.NewSessionRevokeType()
	if err != nil {
		return nil, err
	}
	creds, err := NewConsoleCredentials(accessKey, secretKey, GetMinIORegion(), revokeType, client)
	if err != nil {
		return nil, err
	}
	return &ConsoleCredentials{
		ConsoleCredentials: creds,
		AccountAccessKey:   accessKey,
		CredContext: &credentials.CredContext{
			Client: client,
		},
		RevokeType: revokeType,
	}, nil
}

// getLoginResponse performs login() and serializes it to the handler's output
func getLoginResponse(params authApi.LoginParams) (*models.LoginResponse, *CodedAPIError) {
	ctx, cancel := context.WithCancel(params.HTTPRequest.Context())
	defer cancel()
	lr := params.Body
	// trim any leading and trailing whitespace from the login request
	lr.AccessKey = strings.TrimSpace(lr.AccessKey)
	lr.SecretKey = strings.TrimSpace(lr.SecretKey)
	lr.Sts = strings.TrimSpace(lr.Sts)

	clientIP := getClientIP(params.HTTPRequest)
	client := GetConsoleHTTPClient(clientIP)

	var err error
	var consoleCreds *ConsoleCredentials
	// if we receive an STS we use that instead of the credentials
	if lr.Sts != "" {
		consoleCreds = &ConsoleCredentials{
			ConsoleCredentials: credentials.NewStaticV4(lr.AccessKey, lr.SecretKey, lr.Sts),
			AccountAccessKey:   lr.AccessKey,
			CredContext: &credentials.CredContext{
				Client: client,
			},
		}
	} else {
		// prepare console credentials
		consoleCreds, err = getConsoleCredentials(lr.AccessKey, lr.SecretKey, client)
		if err != nil {
			return nil, ErrorWithContext(ctx, err, ErrInvalidLogin)
		}
	}

	sf := &auth.SessionFeatures{}
	if lr.Features != nil {
		sf.HideMenu = lr.Features.HideMenu
	}
	sessionID, err := login(consoleCreds, sf)
	if err != nil {
		if xnet.IsNetworkOrHostDown(err, true) {
			return nil, ErrorWithContext(ctx, ErrNetworkError)
		}
		return nil, ErrorWithContext(ctx, err, ErrInvalidLogin)
	}
	// serialize output
	loginResponse := &models.LoginResponse{
		SessionID: *sessionID,
	}
	return loginResponse, nil
}

// isKubernetes returns true if minio is running in kubernetes.
func isKubernetes() bool {
	// Kubernetes env used to validate if we are
	// indeed running inside a kubernetes pod
	// is KUBERNETES_SERVICE_HOST
	// https://github.com/kubernetes/kubernetes/blob/master/pkg/kubelet/kubelet_pods.go#L541
	return env.Get("KUBERNETES_SERVICE_HOST", "") != ""
}

// ssoStateCookieName is the cookie that binds the SSO states of the login
// URLs to the browser that asked for them (fork note 34).
const ssoStateCookieName = "sso-state"

// ssoStateCookie holds the browser's SSO nonce for maxAge; a negative
// maxAge expires it.
func ssoStateCookie(nonce string, maxAge time.Duration) http.Cookie {
	c := http.Cookie{
		Path:     "/",
		Name:     ssoStateCookieName,
		Value:    nonce,
		MaxAge:   int(maxAge.Seconds()),
		HttpOnly: true,
		Secure:   len(GlobalPublicCerts) > 0,
		SameSite: http.SameSiteLaxMode,
	}
	if maxAge < 0 {
		c.MaxAge = -1
		c.Expires = time.Unix(0, 0)
	}
	return c
}

// ssoNonce returns the request's SSO nonce, or "" when it has none or one
// not made by newSSONonce.
func ssoNonce(r *http.Request) string {
	c, err := r.Cookie(ssoStateCookieName)
	if err != nil || len(c.Value) != 32 {
		return ""
	}
	if _, err := hex.DecodeString(c.Value); err != nil {
		return ""
	}
	return c.Value
}

// newSSONonce returns a new random SSO nonce.
func newSSONonce() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// getLoginDetailsResponse returns information regarding the Console
// authentication mechanism, and with SSO the nonce its login URLs are
// bound to: the browser's, so that several login tabs share it, or a new
// one (fork note 34).
func getLoginDetailsResponse(params authApi.LoginDetailParams, openIDProviders oauth2.OpenIDPCfg) (ld *models.LoginDetails, nonce string, apiErr *CodedAPIError) {
	loginStrategy := models.LoginDetailsLoginStrategyForm
	var redirectRules []*models.RedirectRule

	r := params.HTTPRequest
	if len(openIDProviders) > 0 {
		if nonce = ssoNonce(r); nonce == "" {
			var err error
			if nonce, err = newSSONonce(); err != nil {
				return nil, "", ErrorWithContext(r.Context(), err)
			}
		}
	}

	var loginDetails *models.LoginDetails
	if len(openIDProviders) > 0 {
		loginStrategy = models.LoginDetailsLoginStrategyRedirect
	}

	for name, provider := range openIDProviders {
		// initialize new oauth2 client

		oauth2Client, err := provider.GetOauth2Provider(name, nil, r, GetConsoleHTTPClient(getClientIP(params.HTTPRequest)))
		if err != nil {
			continue
		}

		// Validate user against IDP
		identityProvider := &auth.IdentityProvider{
			KeyFunc: provider.GetStateKeyFunc(),
			Client:  oauth2Client,
			Nonce:   nonce,
		}

		displayName := fmt.Sprintf("Login with SSO (%s)", name)
		serviceType := ""

		if provider.DisplayName != "" {
			displayName = provider.DisplayName
		}

		if provider.RoleArn != "" {
			splitRoleArn := strings.Split(provider.RoleArn, ":")

			if len(splitRoleArn) > 2 {
				serviceType = splitRoleArn[2]
			}
		}

		redirectRule := models.RedirectRule{
			Redirect:    identityProvider.GenerateLoginURL(),
			DisplayName: displayName,
			ServiceType: serviceType,
		}

		redirectRules = append(redirectRules, &redirectRule)
	}

	if len(openIDProviders) > 0 && len(redirectRules) == 0 {
		loginStrategy = models.LoginDetailsLoginStrategyForm
		// No IDP configured fallback to username/password
	}

	loginDetails = &models.LoginDetails{
		LoginStrategy: loginStrategy,
		RedirectRules: redirectRules,
		IsK8S:         isKubernetes(),
		AnimatedLogin: getConsoleAnimatedLogin(),
	}

	return loginDetails, nonce, nil
}

// verifyUserAgainstIDP will verify user identity against the configured IDP and return MinIO credentials
func verifyUserAgainstIDP(ctx context.Context, provider auth.IdentityProviderI, code, state string) (*credentials.Credentials, error) {
	userCredentials, err := provider.VerifyIdentity(ctx, code, state)
	if err != nil {
		LogError("error validating user identity against idp: %v", err)
		return nil, err
	}
	return userCredentials, nil
}

func getLoginOauth2AuthResponse(params authApi.LoginOauth2AuthParams, openIDProviders oauth2.OpenIDPCfg) (*models.LoginResponse, *CodedAPIError) {
	ctx, cancel := context.WithCancel(params.HTTPRequest.Context())
	defer cancel()
	r := params.HTTPRequest
	lr := params.Body

	client := GetConsoleHTTPClient(getClientIP(params.HTTPRequest))
	if len(openIDProviders) > 0 {
		// we read state
		rState := *lr.State

		// A state that does not decode, or names no configured IdP, is
		// refused as invalid (fork note 41).
		decodedRState, err := base64.StdEncoding.DecodeString(rState)
		if err != nil {
			return nil, ErrorWithContext(ctx, oauth2.ErrStateInvalid)
		}

		var requestItems oauth2.LoginURLParams
		if err = json.Unmarshal(decodedRState, &requestItems); err != nil {
			return nil, ErrorWithContext(ctx, oauth2.ErrStateInvalid)
		}

		IDPName := requestItems.IDPName
		state := requestItems.State

		providerCfg, ok := openIDProviders[IDPName]
		if !ok {
			return nil, ErrorWithContext(ctx, oauth2.ErrStateInvalid)
		}

		// Initialize new identity provider with new oauth2Client per IDPName
		oauth2Client, err := providerCfg.GetOauth2Provider(IDPName, nil, r, client)
		if err != nil {
			return nil, ErrorWithContext(ctx, err)
		}

		// The session's own token revoke type (fork note 33).
		revokeType, err := auth.NewSessionRevokeType()
		if err != nil {
			return nil, ErrorWithContext(ctx, err)
		}
		oauth2Client.RevokeType = revokeType
		oauth2Client.RefreshTokenFits = func(refreshToken string) bool {
			return refreshCookieFits(IDPName, refreshToken, revokeType)
		}
		identityProvider := auth.IdentityProvider{
			KeyFunc: providerCfg.GetStateKeyFunc(),
			Client:  oauth2Client,
			RoleARN: providerCfg.RoleArn,
			Nonce:   ssoNonce(r),
		}
		// Validate user against IDP
		userCredentials, err := verifyUserAgainstIDP(ctx, identityProvider, *lr.Code, state)
		if err != nil {
			return nil, ErrorWithContext(ctx, err)
		}
		consoleCredentials := &ConsoleCredentials{
			ConsoleCredentials: userCredentials,
			AccountAccessKey:   "",
			CredContext:        &credentials.CredContext{Client: client},
			RevokeType:         revokeType,
		}
		// Retrieving the credentials asks the IdP for its tokens, and
		// with them for the refresh token.
		tokens, err := consoleCredentials.Get()
		if err != nil {
			return nil, ErrorWithContext(ctx, err)
		}
		refreshToken := identityProvider.Client.RefreshToken
		if refreshToken == "" {
			// No refresh token: a session that cannot be renewed, as before.
			token, err := login(consoleCredentials, nil)
			if err != nil {
				return nil, ErrorWithContext(ctx, err)
			}
			return &models.LoginResponse{SessionID: *token}, nil
		}
		// A session the console renews with the refresh token (fork note 32).
		now := time.Now()
		_, session, err := auth.NewEncryptedTokenForOpenID(&tokens, now, now, revokeType)
		if err != nil {
			LogError("error authenticating user: %v", err)
			return nil, ErrorWithContext(ctx, ErrInvalidLogin)
		}
		refresh, err := auth.NewEncryptedRefreshToken(auth.RefreshClaims{
			IDPName: IDPName, RefreshToken: refreshToken, SessionStart: now.Unix(), RevokeType: revokeType,
		})
		if err != nil {
			return nil, ErrorWithContext(ctx, err)
		}
		return &models.LoginResponse{SessionID: session, IDPRefreshToken: refresh}, nil
	}
	return nil, ErrorWithContext(ctx, ErrDefault)
}
