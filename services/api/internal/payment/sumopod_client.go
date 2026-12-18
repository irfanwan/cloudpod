package payment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// SumopodClient calls the official Sumopod Managed Payment API.
type SumopodClient struct {
	baseURL    string
	apiKey     string
	mode       string
	httpClient *http.Client
}

func NewSumopodClient(baseURL, apiKey string) *SumopodClient {
	cleanBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if cleanBase == "" {
		cleanBase = "https://api-pay-sandbox.sumopod.com"
	}

	mode := "sandbox"
	if !strings.Contains(strings.ToLower(cleanBase), "sandbox") {
		mode = "live"
	}

	return &SumopodClient{
		baseURL: cleanBase,
		apiKey:  strings.TrimSpace(apiKey),
		mode:    mode,
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
	}
}

func (c *SumopodClient) Name() string {
	return ProviderSumopodSandbox
}

func (c *SumopodClient) Mode() string {
	return c.mode
}

// CreatePayment sends POST /api/v1/payments with X-Api-Key header per Sumopod documentation.
func (c *SumopodClient) CreatePayment(ctx context.Context, req CreatePaymentRequest) (CreatePaymentResponse, error) {
	if c.apiKey == "" {
		return CreatePaymentResponse{}, ErrProviderNotConfigured
	}

	bodyBytes, err := json.Marshal(req)
	if err != nil {
		return CreatePaymentResponse{}, fmt.Errorf("marshal sumopod create payment request: %w", err)
	}

	endpoint := c.baseURL + "/api/v1/payments"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return CreatePaymentResponse{}, fmt.Errorf("build sumopod request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("X-Api-Key", c.apiKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return CreatePaymentResponse{}, fmt.Errorf("%w: %v", ErrProviderRequestFailed, err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return CreatePaymentResponse{}, fmt.Errorf("%w: read body: %v", ErrProviderRequestFailed, err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return CreatePaymentResponse{}, fmt.Errorf("%w: status=%d", ErrProviderRequestFailed, resp.StatusCode)
	}

	var parsed CreatePaymentResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return CreatePaymentResponse{}, fmt.Errorf("%w: invalid json response: %v", ErrProviderRequestFailed, err)
	}
	if parsed.PaymentID == "" && parsed.PaymentLinkURL == "" {
		return CreatePaymentResponse{}, fmt.Errorf("%w: incomplete provider response", ErrProviderRequestFailed)
	}

	return parsed, nil
}
