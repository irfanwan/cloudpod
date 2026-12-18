package payment_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/joho/godotenv"

	"clouddeck/api/internal/auth"
	"clouddeck/api/internal/config"
	"clouddeck/api/internal/database"
	"clouddeck/api/internal/payment"
	"clouddeck/api/internal/wallet"
)

func signSvix(secret, svixID, svixTimestamp string, rawBody []byte) string {
	rawSecret := secret
	if len(rawSecret) > 6 && rawSecret[:6] == "whsec_" {
		rawSecret = rawSecret[6:]
	}
	secretBytes, _ := base64.StdEncoding.DecodeString(rawSecret)
	mac := hmac.New(sha256.New, secretBytes)
	_, _ = mac.Write([]byte(fmt.Sprintf("%s.%s.%s", svixID, svixTimestamp, string(rawBody))))
	return "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func TestWebhookVerifier(t *testing.T) {
	secretBytes := []byte("super-secret-signing-key-32bytes")
	signingSecret := "whsec_" + base64.StdEncoding.EncodeToString(secretBytes)
	webhookToken := "whtok_test_token_123"
	rawBody := []byte(`{"event_type":"payment.test","data":{}}`)
	nowTs := strconv.FormatInt(time.Now().UTC().Unix(), 10)

	t.Run("accepts valid Svix HMAC signature including rotated signatures", func(t *testing.T) {
		v := payment.NewWebhookVerifier(signingSecret, "")
		sig := signSvix(signingSecret, "msg_123", nowTs, rawBody)
		err := v.Verify(payment.WebhookHeaders{
			SvixID:        "msg_123",
			SvixTimestamp: nowTs,
			SvixSignature: "v1,invalidsig " + sig,
		}, rawBody)
		if err != nil {
			t.Fatalf("expected valid Svix signature to pass, got %v", err)
		}
	})

	t.Run("rejects tampered body", func(t *testing.T) {
		v := payment.NewWebhookVerifier(signingSecret, "")
		sig := signSvix(signingSecret, "msg_123", nowTs, rawBody)
		tampered := []byte(`{"event_type":"payment.completed","data":{"amount":999999}}`)
		err := v.Verify(payment.WebhookHeaders{
			SvixID:        "msg_123",
			SvixTimestamp: nowTs,
			SvixSignature: sig,
		}, tampered)
		if !errors.Is(err, payment.ErrInvalidWebhookAuth) {
			t.Fatalf("expected ErrInvalidWebhookAuth, got %v", err)
		}
	})

	t.Run("rejects expired timestamp (replay protection)", func(t *testing.T) {
		v := payment.NewWebhookVerifier(signingSecret, "")
		oldTs := strconv.FormatInt(time.Now().UTC().Add(-10*time.Minute).Unix(), 10)
		sig := signSvix(signingSecret, "msg_old", oldTs, rawBody)
		err := v.Verify(payment.WebhookHeaders{
			SvixID:        "msg_old",
			SvixTimestamp: oldTs,
			SvixSignature: sig,
		}, rawBody)
		if !errors.Is(err, payment.ErrInvalidWebhookAuth) {
			t.Fatalf("expected ErrInvalidWebhookAuth for expired timestamp, got %v", err)
		}
	})

	t.Run("supports X-Webhook-Token fallback when only token is configured", func(t *testing.T) {
		v := payment.NewWebhookVerifier("", webhookToken)
		if err := v.Verify(payment.WebhookHeaders{WebhookToken: webhookToken}, rawBody); err != nil {
			t.Fatalf("expected valid token to pass, got %v", err)
		}
		if err := v.Verify(payment.WebhookHeaders{WebhookToken: "wrong"}, rawBody); !errors.Is(err, payment.ErrInvalidWebhookAuth) {
			t.Fatalf("expected ErrInvalidWebhookAuth for wrong token, got %v", err)
		}
	})

	t.Run("rejects when neither secret nor token is configured", func(t *testing.T) {
		v := payment.NewWebhookVerifier("", "")
		if err := v.Verify(payment.WebhookHeaders{}, rawBody); !errors.Is(err, payment.ErrWebhookNotConfigured) {
			t.Fatalf("expected ErrWebhookNotConfigured, got %v", err)
		}
	})
}

func TestSumopodClientCreatePayment(t *testing.T) {
	var capturedAPIKey string
	var capturedReq payment.CreatePaymentRequest

	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/payments" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		capturedAPIKey = r.Header.Get("X-Api-Key")
		if err := json.NewDecoder(r.Body).Decode(&capturedReq); err != nil {
			t.Errorf("failed to decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payment.CreatePaymentResponse{
			PaymentID:      "pay_test_uuid",
			OrderID:        capturedReq.OrderID,
			Amount:         capturedReq.Amount,
			Fee:            650,
			NetAmount:      capturedReq.Amount - 650,
			PaymentLinkURL: "https://pay.sumopod.com/pay/pay_test_uuid",
			Status:         "pending",
			ExpiresAt:      "2026-12-10T12:00:00Z",
		})
	}))
	defer mockServer.Close()

	client := payment.NewSumopodClient(mockServer.URL, "test_sandbox_key")
	resp, err := client.CreatePayment(context.Background(), payment.CreatePaymentRequest{
		OrderID:               "TOPUP-TEST-001",
		Amount:                50_000,
		Currency:              "IDR",
		PaymentMethodTypeCode: "QRIS",
	})
	if err != nil {
		t.Fatalf("CreatePayment failed: %v", err)
	}
	if capturedAPIKey != "test_sandbox_key" {
		t.Errorf("expected X-Api-Key header %q, got %q", "test_sandbox_key", capturedAPIKey)
	}
	if resp.PaymentID != "pay_test_uuid" || resp.PaymentLinkURL == "" {
		t.Errorf("unexpected response: %+v", resp)
	}
}

type fakeProvider struct{}

func (fakeProvider) Name() string { return payment.ProviderSumopodSandbox }
func (fakeProvider) Mode() string { return "sandbox" }
func (fakeProvider) CreatePayment(_ context.Context, req payment.CreatePaymentRequest) (payment.CreatePaymentResponse, error) {
	return payment.CreatePaymentResponse{
		PaymentID:      "pay_" + uuid.NewString()[:8],
		OrderID:        req.OrderID,
		Amount:         req.Amount,
		Fee:            650,
		NetAmount:      req.Amount - 650,
		PaymentLinkURL: "https://pay.sumopod.com/pay/" + req.OrderID,
		Status:         "pending",
		ExpiresAt:      time.Now().UTC().Add(time.Hour).Format(time.RFC3339),
	}, nil
}

func TestPostgresTopupAndWebhookFlows(t *testing.T) {
	_ = godotenv.Load("../../../../.env")
	cfg, err := config.Load()
	if err != nil {
		t.Skipf("skipping postgres payment integration test: %v", err)
	}

	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Skipf("skipping postgres payment integration test (DB unreachable): %v", err)
	}
	defer pool.Close()

	signingSecret := "whsec_" + base64.StdEncoding.EncodeToString([]byte("integration-test-signing-key-32b"))

	authRepo := auth.NewPostgresRepository(pool)
	walletRepo := wallet.NewPostgresRepository(pool)
	walletSvc := wallet.NewService(walletRepo)
	paymentRepo := payment.NewPostgresRepository(pool)
	verifier := payment.NewWebhookVerifier(signingSecret, "")
	paymentSvc := payment.NewService(paymentRepo, walletSvc, fakeProvider{}, verifier, "http://localhost:5173")

	email := fmt.Sprintf("pay_test_%s@example.com", uuid.NewString()[:8])
	user, err := authRepo.CreateUser(ctx, "Payment Tester", email, "hashed_pw", "user")
	if err != nil {
		t.Fatalf("create user failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM payment_events WHERE transaction_id IN (SELECT id FROM wallet_transactions WHERE user_id = $1)`, user.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM payment_events WHERE provider_event_id LIKE 'msg_test_%'`)
		_, _ = pool.Exec(context.Background(), `DELETE FROM wallet_transactions WHERE user_id = $1`, user.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, user.ID)
	})

	sendWebhook := func(eventID string, payload payment.WebhookPayload) (payment.WebhookResult, error) {
		raw, _ := json.Marshal(payload)
		ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
		sig := signSvix(signingSecret, eventID, ts, raw)
		return paymentSvc.HandleSumopodWebhook(ctx, payment.WebhookHeaders{
			SvixID:        eventID,
			SvixTimestamp: ts,
			SvixSignature: sig,
		}, raw)
	}

	// 1. Amount below minimum (Rp 10.000) is rejected.
	if _, err := paymentSvc.CreateTopup(ctx, user.ID, payment.CreateTopupInput{
		AmountIDR:     5_000,
		PaymentMethod: "QRIS",
	}); !errors.Is(err, payment.ErrInvalidTopupAmount) {
		t.Fatalf("expected ErrInvalidTopupAmount, got %v", err)
	}

	// 2. Create top-up Rp 50.000 -> status is pending, balance MUST remain 0.
	topup1, err := paymentSvc.CreateTopup(ctx, user.ID, payment.CreateTopupInput{
		AmountIDR:     50_000,
		PaymentMethod: "QRIS",
	})
	if err != nil {
		t.Fatalf("CreateTopup failed: %v", err)
	}
	if topup1.Transaction.Status != wallet.TxStatusPending {
		t.Fatalf("expected pending status, got %s", topup1.Transaction.Status)
	}
	w, _ := walletSvc.GetWallet(ctx, user.ID)
	if w.BalanceIDR != 0 {
		t.Fatalf("balance must remain 0 before verified webhook, got %d", w.BalanceIDR)
	}

	// 3. Test event is acknowledged without crediting.
	testRes, err := sendWebhook("msg_test_ping_"+uuid.NewString()[:8], payment.WebhookPayload{
		EventType: payment.EventPaymentTest,
	})
	if err != nil || testRes.Credited {
		t.Fatalf("expected payment.test to succeed without credit, got res=%+v err=%v", testRes, err)
	}

	// 4. Amount mismatch MUST be rejected and NOT credit wallet.
	mismatchRes, err := sendWebhook("msg_test_mismatch_"+uuid.NewString()[:8], payment.WebhookPayload{
		EventType: payment.EventPaymentCompleted,
		Data: payment.WebhookPaymentData{
			PaymentID: "pay_mismatch",
			OrderID:   topup1.Transaction.Reference,
			Amount:    99_000, // mismatch!
			Status:    "completed",
		},
	})
	if err != nil || mismatchRes.Status != "rejected" || mismatchRes.Credited {
		t.Fatalf("expected amount mismatch rejection, got res=%+v err=%v", mismatchRes, err)
	}
	w, _ = walletSvc.GetWallet(ctx, user.ID)
	if w.BalanceIDR != 0 {
		t.Fatalf("balance must stay 0 on amount mismatch, got %d", w.BalanceIDR)
	}

	// 5. Unknown order_id MUST be ignored safely.
	unknownRes, err := sendWebhook("msg_test_unknown_"+uuid.NewString()[:8], payment.WebhookPayload{
		EventType: payment.EventPaymentCompleted,
		Data: payment.WebhookPaymentData{
			PaymentID: "pay_unknown",
			OrderID:   "TOPUP-DOES-NOT-EXIST",
			Amount:    50_000,
			Status:    "completed",
		},
	})
	if err != nil || unknownRes.Status != "ignored" || unknownRes.Credited {
		t.Fatalf("expected unknown order to be ignored, got res=%+v err=%v", unknownRes, err)
	}

	// 6. Valid payment.completed webhook credits wallet EXACTLY ONCE (+50.000).
	completedEventID := "msg_test_ok_" + uuid.NewString()[:8]
	okPayload := payment.WebhookPayload{
		EventType: payment.EventPaymentCompleted,
		Data: payment.WebhookPaymentData{
			PaymentID: "pay_verified_" + uuid.NewString()[:8],
			OrderID:   topup1.Transaction.Reference,
			Amount:    50_000,
			Status:    "completed",
		},
	}
	okRes, err := sendWebhook(completedEventID, okPayload)
	if err != nil || !okRes.Credited {
		t.Fatalf("expected valid webhook to credit wallet, got res=%+v err=%v", okRes, err)
	}
	w, _ = walletSvc.GetWallet(ctx, user.ID)
	if w.BalanceIDR != 50_000 {
		t.Fatalf("expected balance 50000, got %d", w.BalanceIDR)
	}

	// 7. Duplicate webhook (same svix-id AND new svix-id for same order) MUST NOT double-credit.
	dup1, err := sendWebhook(completedEventID, okPayload)
	if err != nil || dup1.Credited {
		t.Fatalf("expected duplicate svix-id not to credit, got res=%+v err=%v", dup1, err)
	}
	dup2, err := sendWebhook("msg_test_ok_retry_"+uuid.NewString()[:8], okPayload)
	if err != nil || dup2.Credited {
		t.Fatalf("expected duplicate order settlement not to credit, got res=%+v err=%v", dup2, err)
	}
	w, _ = walletSvc.GetWallet(ctx, user.ID)
	if w.BalanceIDR != 50_000 {
		t.Fatalf("balance must remain 50000 after duplicate webhooks, got %d", w.BalanceIDR)
	}

	// 8. payment.failed and payment.expired update status without crediting.
	topupFail, err := paymentSvc.CreateTopup(ctx, user.ID, payment.CreateTopupInput{AmountIDR: 25_000, PaymentMethod: "QRIS"})
	if err != nil {
		t.Fatalf("CreateTopup fail case error: %v", err)
	}
	failRes, err := sendWebhook("msg_test_fail_"+uuid.NewString()[:8], payment.WebhookPayload{
		EventType: payment.EventPaymentFailed,
		Data: payment.WebhookPaymentData{
			PaymentID: "pay_failed_" + uuid.NewString()[:8],
			OrderID:   topupFail.Transaction.Reference,
			Amount:    25_000,
			Status:    "failed",
		},
	})
	if err != nil || failRes.Credited || failRes.Status != "updated_failed" {
		t.Fatalf("expected updated_failed without credit, got res=%+v err=%v", failRes, err)
	}

	topupExp, err := paymentSvc.CreateTopup(ctx, user.ID, payment.CreateTopupInput{AmountIDR: 10_000, PaymentMethod: "QRIS"})
	if err != nil {
		t.Fatalf("CreateTopup expired case error: %v", err)
	}
	expRes, err := sendWebhook("msg_test_exp_"+uuid.NewString()[:8], payment.WebhookPayload{
		EventType: payment.EventPaymentExpired,
		Data: payment.WebhookPaymentData{
			PaymentID: "pay_expired_" + uuid.NewString()[:8],
			OrderID:   topupExp.Transaction.Reference,
			Amount:    10_000,
			Status:    "expired",
		},
	})
	if err != nil || expRes.Credited || expRes.Status != "updated_cancelled" {
		t.Fatalf("expected updated_cancelled without credit, got res=%+v err=%v", expRes, err)
	}

	w, _ = walletSvc.GetWallet(ctx, user.ID)
	if w.BalanceIDR != 50_000 {
		t.Fatalf("final balance must remain 50000, got %d", w.BalanceIDR)
	}
}
