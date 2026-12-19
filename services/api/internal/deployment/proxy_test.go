package deployment_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"clouddeck/api/internal/deployment"
)

type stubSubdomainRepo struct {
	dep deployment.Deployment
	err error
}

func (s *stubSubdomainRepo) ListActiveTemplates(context.Context) ([]deployment.Template, error) {
	return nil, nil
}
func (s *stubSubdomainRepo) FindActiveTemplateBySlug(context.Context, string) (deployment.Template, error) {
	return deployment.Template{}, deployment.ErrTemplateNotFound
}
func (s *stubSubdomainRepo) CountActiveDeploymentsByUser(context.Context, uuid.UUID) (int, error) {
	return 0, nil
}
func (s *stubSubdomainRepo) CreateDeployment(context.Context, deployment.CreateDeploymentParams) (deployment.Deployment, error) {
	return deployment.Deployment{}, nil
}
func (s *stubSubdomainRepo) UpdateDeploymentRuntime(context.Context, uuid.UUID, string, string, *int) (deployment.Deployment, error) {
	return deployment.Deployment{}, nil
}
func (s *stubSubdomainRepo) UpdateDeploymentStatus(context.Context, uuid.UUID, string, *time.Time) (deployment.Deployment, error) {
	return deployment.Deployment{}, nil
}
func (s *stubSubdomainRepo) ListDeploymentsByUser(context.Context, uuid.UUID) ([]deployment.Deployment, error) {
	return nil, nil
}
func (s *stubSubdomainRepo) FindDeploymentByIDForUser(context.Context, uuid.UUID, uuid.UUID) (deployment.Deployment, error) {
	return deployment.Deployment{}, deployment.ErrDeploymentNotFound
}
func (s *stubSubdomainRepo) FindDeploymentBySubdomain(_ context.Context, subdomain string) (deployment.Deployment, error) {
	if s.err != nil {
		return deployment.Deployment{}, s.err
	}
	if s.dep.Subdomain == subdomain {
		return s.dep, nil
	}
	return deployment.Deployment{}, deployment.ErrDeploymentNotFound
}
func (s *stubSubdomainRepo) DeleteDeploymentByIDForUser(context.Context, uuid.UUID, uuid.UUID) error {
	return nil
}

func TestCaddyAskAndSubdomainProxy(t *testing.T) {
	// Spin up a dummy backend server simulating a user container.
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello-from-n8n:" + r.Host))
	}))
	defer backend.Close()

	// Extract port from backend.URL ("http://127.0.0.1:<port>")
	var port int
	parts := strings.Split(backend.URL, ":")
	if len(parts) != 3 {
		t.Fatalf("unexpected backend url: %s", backend.URL)
	}
	for _, c := range parts[2] {
		port = port*10 + int(c-'0')
	}

	repo := &stubSubdomainRepo{
		dep: deployment.Deployment{
			ID:         uuid.New(),
			Subdomain:  "my-n8n-a1b2",
			Status:     deployment.StatusRunning,
			PublicPort: &port,
		},
	}

	svc := deployment.NewService(repo, nil, nil)
	svc.SetBaseDomain("cloudpod.my.id")
	svc.SetProbeHost("127.0.0.1")

	// 1. Caddy Ask endpoint approves valid running subdomain
	askHandler := deployment.CaddyAskHandler(svc)
	req := httptest.NewRequest(http.MethodGet, "/internal/caddy/ask?domain=my-n8n-a1b2.cloudpod.my.id", nil)
	rec := httptest.NewRecorder()
	askHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid subdomain, got %d", rec.Code)
	}

	// 2. Caddy Ask endpoint rejects unknown subdomain
	reqBad := httptest.NewRequest(http.MethodGet, "/internal/caddy/ask?domain=unknown.cloudpod.my.id", nil)
	recBad := httptest.NewRecorder()
	askHandler.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown subdomain, got %d", recBad.Code)
	}

	// 3. SubdomainProxyMiddleware proxies matching subdomain to backend container
	nextCalled := false
	mw := deployment.SubdomainProxyMiddleware(svc, "cloudpod.my.id")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusOK)
	}))

	proxyReq := httptest.NewRequest(http.MethodGet, "/setup", nil)
	proxyReq.Host = "my-n8n-a1b2.cloudpod.my.id"
	proxyRec := httptest.NewRecorder()
	mw.ServeHTTP(proxyRec, proxyReq)
	if nextCalled {
		t.Fatalf("expected proxy to handle subdomain request without calling next")
	}
	if proxyRec.Code != http.StatusOK || !strings.Contains(proxyRec.Body.String(), "hello-from-n8n:my-n8n-a1b2.cloudpod.my.id") {
		t.Fatalf("unexpected proxy response: %d %q", proxyRec.Code, proxyRec.Body.String())
	}

	// 4. Non-subdomain request passes through to main API router
	apiReq := httptest.NewRequest(http.MethodGet, "/health", nil)
	apiReq.Host = "cloudpod.my.id"
	apiRec := httptest.NewRecorder()
	mw.ServeHTTP(apiRec, apiReq)
	if !nextCalled || apiRec.Code != http.StatusOK {
		t.Fatalf("expected main domain request to pass through to next handler")
	}
}
