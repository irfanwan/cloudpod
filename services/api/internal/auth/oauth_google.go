package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	OAuthStateCookieName = "cloudpod_oauth_state"

	googleAuthEndpoint     = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenEndpoint    = "https://oauth2.googleapis.com/token"
	googleUserInfoEndpoint = "https://www.googleapis.com/oauth2/v3/userinfo"
)

var (
	ErrOAuthNotConfigured = errors.New("google oauth is not configured on the server")
	ErrOAuthFailed        = errors.New("google oauth verification failed")
)

// GoogleUserProfile contains verified identity fields returned by Google OAuth.
type GoogleUserProfile struct {
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
}

// GoogleOAuthClient implements server-side Authorization Code flow for Google Sign-In.
type GoogleOAuthClient struct {
	clientID     string
	clientSecret string
	redirectURL  string
	httpClient   *http.Client
}

func NewGoogleOAuthClient(clientID, clientSecret, redirectURL string) *GoogleOAuthClient {
	return &GoogleOAuthClient{
		clientID:     strings.TrimSpace(clientID),
		clientSecret: strings.TrimSpace(clientSecret),
		redirectURL:  strings.TrimSpace(redirectURL),
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (g *GoogleOAuthClient) Enabled() bool {
	return g != nil && g.clientID != "" && g.clientSecret != "" && g.redirectURL != ""
}

func (g *GoogleOAuthClient) AuthURL(state string) string {
	params := url.Values{}
	params.Set("client_id", g.clientID)
	params.Set("redirect_uri", g.redirectURL)
	params.Set("response_type", "code")
	params.Set("scope", "openid email profile")
	params.Set("state", state)
	params.Set("prompt", "select_account")
	return googleAuthEndpoint + "?" + params.Encode()
}

func (g *GoogleOAuthClient) ExchangeAndFetchProfile(ctx context.Context, code string) (GoogleUserProfile, error) {
	if !g.Enabled() {
		return GoogleUserProfile{}, ErrOAuthNotConfigured
	}

	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", g.clientID)
	form.Set("client_secret", g.clientSecret)
	form.Set("redirect_uri", g.redirectURL)
	form.Set("grant_type", "authorization_code")

	tokenReq, err := http.NewRequestWithContext(ctx, http.MethodPost, googleTokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return GoogleUserProfile{}, fmt.Errorf("%w: build token request", ErrOAuthFailed)
	}
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	tokenResp, err := g.httpClient.Do(tokenReq)
	if err != nil {
		return GoogleUserProfile{}, fmt.Errorf("%w: token exchange failed", ErrOAuthFailed)
	}
	defer tokenResp.Body.Close()

	tokenBody, _ := io.ReadAll(io.LimitReader(tokenResp.Body, 1<<20))
	if tokenResp.StatusCode < 200 || tokenResp.StatusCode >= 300 {
		return GoogleUserProfile{}, fmt.Errorf("%w: token status=%d", ErrOAuthFailed, tokenResp.StatusCode)
	}

	var tokenData struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(tokenBody, &tokenData); err != nil || tokenData.AccessToken == "" {
		return GoogleUserProfile{}, fmt.Errorf("%w: invalid token payload", ErrOAuthFailed)
	}

	userReq, err := http.NewRequestWithContext(ctx, http.MethodGet, googleUserInfoEndpoint, nil)
	if err != nil {
		return GoogleUserProfile{}, fmt.Errorf("%w: build userinfo request", ErrOAuthFailed)
	}
	userReq.Header.Set("Authorization", "Bearer "+tokenData.AccessToken)

	userResp, err := g.httpClient.Do(userReq)
	if err != nil {
		return GoogleUserProfile{}, fmt.Errorf("%w: userinfo request failed", ErrOAuthFailed)
	}
	defer userResp.Body.Close()

	userBody, _ := io.ReadAll(io.LimitReader(userResp.Body, 1<<20))
	if userResp.StatusCode < 200 || userResp.StatusCode >= 300 {
		return GoogleUserProfile{}, fmt.Errorf("%w: userinfo status=%d", ErrOAuthFailed, userResp.StatusCode)
	}

	var profile GoogleUserProfile
	if err := json.Unmarshal(userBody, &profile); err != nil {
		return GoogleUserProfile{}, fmt.Errorf("%w: invalid userinfo json", ErrOAuthFailed)
	}
	if profile.Sub == "" || profile.Email == "" || !profile.EmailVerified {
		return GoogleUserProfile{}, fmt.Errorf("%w: unverified google email", ErrOAuthFailed)
	}

	return profile, nil
}
