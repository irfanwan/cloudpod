package payment

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const maxWebhookClockSkew = 5 * time.Minute

// WebhookVerifier validates authenticity of incoming Sumopod webhooks.
type WebhookVerifier struct {
	signingSecret string
	webhookToken  string
	nowFn         func() time.Time
}

func NewWebhookVerifier(signingSecret, webhookToken string) *WebhookVerifier {
	return &WebhookVerifier{
		signingSecret: strings.TrimSpace(signingSecret),
		webhookToken:  strings.TrimSpace(webhookToken),
		nowFn:         func() time.Time { return time.Now().UTC() },
	}
}

// Verify checks either Svix HMAC-SHA256 signature (preferred when signingSecret is configured)
// or X-Webhook-Token constant-time equality. Rejects if neither secret is configured.
func (v *WebhookVerifier) Verify(headers WebhookHeaders, rawBody []byte) error {
	if v.signingSecret == "" && v.webhookToken == "" {
		return ErrWebhookNotConfigured
	}

	if v.signingSecret != "" {
		if err := v.verifySvixSignature(headers.SvixID, headers.SvixTimestamp, headers.SvixSignature, rawBody); err != nil {
			return err
		}
		// If webhookToken is also configured, require it to match as well if provided.
		if v.webhookToken != "" && headers.WebhookToken != "" {
			if subtle.ConstantTimeCompare([]byte(v.webhookToken), []byte(headers.WebhookToken)) != 1 {
				return ErrInvalidWebhookAuth
			}
		}
		return nil
	}

	// Fallback: token-only mode when only SUMOPOD_WEBHOOK_TOKEN is configured.
	if headers.WebhookToken == "" {
		return ErrInvalidWebhookAuth
	}
	if subtle.ConstantTimeCompare([]byte(v.webhookToken), []byte(headers.WebhookToken)) != 1 {
		return ErrInvalidWebhookAuth
	}
	return nil
}

func (v *WebhookVerifier) verifySvixSignature(svixID, svixTimestamp, svixSignature string, rawBody []byte) error {
	if svixID == "" || svixTimestamp == "" || svixSignature == "" {
		return ErrInvalidWebhookAuth
	}

	tsUnix, err := strconv.ParseInt(svixTimestamp, 10, 64)
	if err != nil {
		return ErrInvalidWebhookAuth
	}
	diff := v.nowFn().Sub(time.Unix(tsUnix, 0).UTC())
	if diff < 0 {
		diff = -diff
	}
	if diff > maxWebhookClockSkew {
		return ErrInvalidWebhookAuth
	}

	rawSecret := strings.TrimPrefix(v.signingSecret, "whsec_")
	secretBytes, err := base64.StdEncoding.DecodeString(rawSecret)
	if err != nil {
		return ErrInvalidWebhookAuth
	}

	signedContent := fmt.Sprintf("%s.%s.%s", svixID, svixTimestamp, string(rawBody))
	mac := hmac.New(sha256.New, secretBytes)
	_, _ = mac.Write([]byte(signedContent))
	expectedSig := base64.StdEncoding.EncodeToString(mac.Sum(nil))

	// svix-signature may contain multiple space-separated "v1,<sig>" values during secret rotation.
	for _, entry := range strings.Fields(svixSignature) {
		parts := strings.SplitN(entry, ",", 2)
		if len(parts) != 2 || parts[0] != "v1" {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(expectedSig), []byte(parts[1])) == 1 {
			return nil
		}
	}

	return ErrInvalidWebhookAuth
}
