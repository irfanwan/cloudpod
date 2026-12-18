package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultTurnstileVerifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// TurnstileVerifier validates Cloudflare Turnstile tokens server-side.
type TurnstileVerifier struct {
	siteKey    string
	secretKey  string
	verifyURL  string
	httpClient *http.Client
}

func NewTurnstileVerifier(siteKey, secretKey string) *TurnstileVerifier {
	return &TurnstileVerifier{
		siteKey:   strings.TrimSpace(siteKey),
		secretKey: strings.TrimSpace(secretKey),
		verifyURL: defaultTurnstileVerifyURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (v *TurnstileVerifier) Enabled() bool {
	return v != nil && v.siteKey != "" && v.secretKey != ""
}

func (v *TurnstileVerifier) SiteKey() string {
	if !v.Enabled() {
		return ""
	}
	return v.siteKey
}

type turnstileVerifyResponse struct {
	Success    bool     `json:"success"`
	ErrorCodes []string `json:"error-codes"`
}

func (v *TurnstileVerifier) Verify(ctx context.Context, token, remoteIP string) error {
	if !v.Enabled() {
		return nil
	}
	cleanToken := strings.TrimSpace(token)
	if cleanToken == "" {
		return ErrTurnstileFailed
	}

	form := url.Values{}
	form.Set("secret", v.secretKey)
	form.Set("response", cleanToken)
	if strings.TrimSpace(remoteIP) != "" {
		form.Set("remoteip", strings.TrimSpace(remoteIP))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, v.verifyURL, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("build turnstile request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := v.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: network error", ErrTurnstileFailed)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return fmt.Errorf("%w: read response", ErrTurnstileFailed)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: status=%d", ErrTurnstileFailed, resp.StatusCode)
	}

	var parsed turnstileVerifyResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fmt.Errorf("%w: parse json", ErrTurnstileFailed)
	}
	if !parsed.Success {
		return ErrTurnstileFailed
	}
	return nil
}
