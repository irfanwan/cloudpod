package marketplace

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

const defaultGeminiBaseURL = "https://generativelanguage.googleapis.com"

// GeminiClient calls Google's Gemini generateContent REST API strictly from the backend.
// API keys are passed via the x-goog-api-key header (never in URLs, logs, or frontend bundles).
type GeminiClient struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func NewGeminiClient(baseURL, apiKey string) *GeminiClient {
	cleanBase := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if cleanBase == "" {
		cleanBase = defaultGeminiBaseURL
	}
	return &GeminiClient{
		baseURL: cleanBase,
		apiKey:  strings.TrimSpace(apiKey),
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

func (g *GeminiClient) Mode() string {
	return "live"
}

type geminiRequest struct {
	Contents         []geminiContent   `json:"contents"`
	GenerationConfig *geminiGenConfig  `json:"generationConfig,omitempty"`
}

type geminiContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []geminiPart `json:"parts"`
}

type geminiPart struct {
	Text string `json:"text"`
}

type geminiGenConfig struct {
	MaxOutputTokens int `json:"maxOutputTokens,omitempty"`
}

type geminiResponse struct {
	Candidates []struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
	} `json:"candidates"`
	UsageMetadata struct {
		TotalTokenCount int64 `json:"totalTokenCount"`
	} `json:"usageMetadata"`
	ResponseID string `json:"responseId"`
}

func (g *GeminiClient) Generate(ctx context.Context, model, prompt string) (GenerateResult, error) {
	return g.GenerateChat(ctx, model, []ChatTurn{{Role: "user", Text: prompt}})
}

func (g *GeminiClient) GenerateChat(ctx context.Context, model string, turns []ChatTurn) (GenerateResult, error) {
	if g.apiKey == "" {
		return GenerateResult{}, fmt.Errorf("%w: missing API key", ErrProviderFailed)
	}

	contents := make([]geminiContent, 0, len(turns))
	for _, t := range turns {
		role := "user"
		if t.Role == "assistant" || t.Role == "model" {
			role = "model"
		}
		contents = append(contents, geminiContent{
			Role:  role,
			Parts: []geminiPart{{Text: t.Text}},
		})
	}

	reqPayload := geminiRequest{
		Contents: contents,
		GenerationConfig: &geminiGenConfig{
			MaxOutputTokens: 1024,
		},
	}

	bodyBytes, err := json.Marshal(reqPayload)
	if err != nil {
		return GenerateResult{}, fmt.Errorf("marshal gemini request: %w", err)
	}

	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent", g.baseURL, model)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return GenerateResult{}, fmt.Errorf("build gemini request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("x-goog-api-key", g.apiKey)

	resp, err := g.httpClient.Do(httpReq)
	if err != nil {
		return GenerateResult{}, fmt.Errorf("%w: network error", ErrProviderFailed)
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return GenerateResult{}, fmt.Errorf("%w: failed reading response", ErrProviderFailed)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return GenerateResult{}, fmt.Errorf("%w: provider status=%d", ErrProviderFailed, resp.StatusCode)
	}

	var parsed geminiResponse
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return GenerateResult{}, fmt.Errorf("%w: invalid provider json", ErrProviderFailed)
	}

	var parts []string
	for _, cand := range parsed.Candidates {
		for _, p := range cand.Content.Parts {
			if strings.TrimSpace(p.Text) != "" {
				parts = append(parts, p.Text)
			}
		}
	}
	output := strings.TrimSpace(strings.Join(parts, "\n"))
	if output == "" {
		return GenerateResult{}, fmt.Errorf("%w: empty output from model", ErrProviderFailed)
	}

	units := parsed.UsageMetadata.TotalTokenCount
	if units <= 0 {
		units = 1
	}
	reqID := parsed.ResponseID
	if reqID == "" {
		reqID = "gem_" + uuid.NewString()[:12]
	}

	return GenerateResult{
		OutputText:        output,
		Units:             units,
		ProviderRequestID: reqID,
	}, nil
}

// MockAIProvider provides a clearly labeled demo fallback when AI_API_KEY is not configured.
type MockAIProvider struct{}

func NewMockAIProvider() *MockAIProvider {
	return &MockAIProvider{}
}

func (m *MockAIProvider) Mode() string {
	return "mock"
}

func (m *MockAIProvider) Generate(_ context.Context, model, prompt string) (GenerateResult, error) {
	return GenerateResult{
		OutputText:        fmt.Sprintf("[DEMO/MOCK — %s] Prompt diterima (%d karakter). Isi AI_API_KEY di .env backend untuk respons Gemini live.", model, len(prompt)),
		Units:             int64(len(strings.Fields(prompt)) + 10),
		ProviderRequestID: "mock_" + uuid.NewString()[:12],
	}, nil
}

func (m *MockAIProvider) GenerateChat(ctx context.Context, model string, turns []ChatTurn) (GenerateResult, error) {
	last := ""
	if len(turns) > 0 {
		last = turns[len(turns)-1].Text
	}
	return m.Generate(ctx, model, last)
}
