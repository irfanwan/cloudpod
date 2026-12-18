package marketplace_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/joho/godotenv"

	"clouddeck/api/internal/auth"
	"clouddeck/api/internal/config"
	"clouddeck/api/internal/database"
	"clouddeck/api/internal/marketplace"
	"clouddeck/api/internal/wallet"
)

type failingAIProvider struct{}

func (failingAIProvider) Mode() string { return "mock" }
func (failingAIProvider) Generate(_ context.Context, _, _ string) (marketplace.GenerateResult, error) {
	return marketplace.GenerateResult{}, marketplace.ErrProviderFailed
}
func (failingAIProvider) GenerateChat(_ context.Context, _ string, _ []marketplace.ChatTurn) (marketplace.GenerateResult, error) {
	return marketplace.GenerateResult{}, marketplace.ErrProviderFailed
}

func TestGeminiClientRequestAndResponse(t *testing.T) {
	var capturedKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1beta/models/gemini-2.5-flash:generateContent" {
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		capturedKey = r.Header.Get("x-goog-api-key")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"responseId": "resp_123",
			"candidates": []map[string]any{
				{
					"content": map[string]any{
						"parts": []map[string]any{{"text": "Halo dari Gemini!"}},
					},
				},
			},
			"usageMetadata": map[string]any{
				"totalTokenCount": 42,
			},
		})
	}))
	defer srv.Close()

	client := marketplace.NewGeminiClient(srv.URL, "secret-test-key")
	res, err := client.Generate(context.Background(), "gemini-2.5-flash", "Halo")
	if err != nil {
		t.Fatalf("GeminiClient.Generate failed: %v", err)
	}
	if capturedKey != "secret-test-key" {
		t.Errorf("expected x-goog-api-key header, got %q", capturedKey)
	}
	if res.OutputText != "Halo dari Gemini!" || res.Units != 42 {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestPostgresAIMarketplaceBillingAndFailureSafety(t *testing.T) {
	_ = godotenv.Load("../../../../.env")
	cfg, err := config.Load()
	if err != nil {
		t.Skipf("skipping postgres ai marketplace test: %v", err)
	}

	ctx := context.Background()
	pool, err := database.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		t.Skipf("skipping postgres ai marketplace test (DB unreachable): %v", err)
	}
	defer pool.Close()

	authRepo := auth.NewPostgresRepository(pool)
	walletRepo := wallet.NewPostgresRepository(pool)
	walletSvc := wallet.NewService(walletRepo)
	aiRepo := marketplace.NewPostgresRepository(pool)
	mockSvc := marketplace.NewService(aiRepo, walletSvc, marketplace.NewMockAIProvider())

	email := fmt.Sprintf("ai_test_%s@example.com", uuid.NewString()[:8])
	user, err := authRepo.CreateUser(ctx, "AI Tester", email, "hashed_pw", "user")
	if err != nil {
		t.Fatalf("create user failed: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM ai_usages WHERE user_id = $1`, user.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM wallet_transactions WHERE user_id = $1`, user.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, user.ID)
	})

	// 1. Free product succeeds even with Rp 0 balance.
	freeRes, err := mockSvc.ExecuteUsage(ctx, user.ID, marketplace.ExecuteUsageInput{
		ProductSlug: "gemini-flash-sandbox",
		Prompt:      "Halo sandbox",
	})
	if err != nil {
		t.Fatalf("free AI usage failed: %v", err)
	}
	if freeRes.ChargedAmountIDR != 0 || freeRes.Usage.Status != marketplace.UsageStatusSucceeded {
		t.Fatalf("unexpected free usage result: %+v", freeRes)
	}

	// 2. Paid product (Rp 500) is rejected when wallet balance is 0.
	if _, err := mockSvc.ExecuteUsage(ctx, user.ID, marketplace.ExecuteUsageInput{
		ProductSlug: "gemini-flash-standard",
		Prompt:      "Ini berbayar",
	}); !errors.Is(err, marketplace.ErrInsufficientBalance) {
		t.Fatalf("expected ErrInsufficientBalance, got %v", err)
	}

	// Credit wallet Rp 1.000 so user can afford Rp 500 product.
	if _, err := walletSvc.Credit(ctx, wallet.LedgerMutationInput{
		UserID:    user.ID,
		Type:      wallet.TxTypeTopup,
		AmountIDR: 1_000,
		Reference: "TOPUP-AI-TEST-" + uuid.NewString()[:8],
	}); err != nil {
		t.Fatalf("credit wallet failed: %v", err)
	}

	// 3. Failed AI provider call MUST NOT deduct balance!
	failSvc := marketplace.NewService(aiRepo, walletSvc, failingAIProvider{})
	if _, err := failSvc.ExecuteUsage(ctx, user.ID, marketplace.ExecuteUsageInput{
		ProductSlug: "gemini-flash-standard",
		Prompt:      "Trigger failure",
	}); !errors.Is(err, marketplace.ErrProviderFailed) {
		t.Fatalf("expected ErrProviderFailed, got %v", err)
	}
	w, _ := walletSvc.GetWallet(ctx, user.ID)
	if w.BalanceIDR != 1_000 {
		t.Fatalf("balance must remain 1000 after failed AI call, got %d", w.BalanceIDR)
	}

	// 4. Successful paid AI call deducts exactly Rp 500 atomically.
	paidRes, err := mockSvc.ExecuteUsage(ctx, user.ID, marketplace.ExecuteUsageInput{
		ProductSlug: "gemini-flash-standard",
		Prompt:      "Jelaskan CloudDeck secara singkat",
	})
	if err != nil {
		t.Fatalf("paid AI usage failed: %v", err)
	}
	if paidRes.ChargedAmountIDR != 500 {
		t.Fatalf("expected charged 500, got %d", paidRes.ChargedAmountIDR)
	}
	w, _ = walletSvc.GetWallet(ctx, user.ID)
	if w.BalanceIDR != 500 {
		t.Fatalf("expected remaining balance 500, got %d", w.BalanceIDR)
	}

	// 5. Usage history records all 3 attempts (1 free ok, 1 failed, 1 paid ok).
	usages, err := mockSvc.ListUsages(ctx, user.ID, 20)
	if err != nil {
		t.Fatalf("list usages failed: %v", err)
	}
	if len(usages) != 3 {
		t.Fatalf("expected 3 usage records, got %d", len(usages))
	}
}
