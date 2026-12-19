package deployment

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

const unavailableHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>CloudPod — Application Unavailable</title>
<style>
  body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; background: #f8fafc; color: #0f172a; display: flex; align-items: center; justify-content: center; min-height: 100vh; margin: 0; }
  .card { background: #fff; border: 1px solid #e2e8f0; border-radius: 14px; padding: 32px; max-width: 440px; text-align: center; box-shadow: 0 4px 20px rgba(15,23,42,.05); }
  h1 { font-size: 18px; margin: 0 0 8px; }
  p { font-size: 14px; color: #475569; margin: 0; line-height: 1.5; }
</style>
</head>
<body>
  <div class="card">
    <h1>Application Unavailable</h1>
    <p>This CloudPod deployment is currently stopped, starting up, or does not exist. Please check its status in your CloudPod dashboard.</p>
  </div>
</body>
</html>`

// CaddyAskHandler validates subdomain hostnames for Caddy On-Demand TLS.
// Caddy sends GET /internal/caddy/ask?domain=<host> before issuing an HTTPS certificate.
func CaddyAskHandler(svc *Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if svc == nil {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		domain := strings.TrimSpace(r.URL.Query().Get("domain"))
		if domain == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if _, ok := svc.ResolveSubdomainTarget(r.Context(), domain); !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	}
}

// SubdomainProxyMiddleware routes incoming requests matching *.<baseDomain>
// directly to the corresponding user container via reverse proxy (HTTP + WebSockets).
func SubdomainProxyMiddleware(svc *Service, baseDomain string) func(http.Handler) http.Handler {
	cleanBase := NormalizeBaseDomain(baseDomain)
	if svc == nil || cleanBase == "" {
		return func(next http.Handler) http.Handler {
			return next
		}
	}
	suffix := "." + cleanBase

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			host := stripHostPort(strings.ToLower(strings.TrimSpace(r.Host)))
			if !strings.HasSuffix(host, suffix) {
				next.ServeHTTP(w, r)
				return
			}

			targetStr, ok := svc.ResolveSubdomainTarget(r.Context(), host)
			if !ok {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(unavailableHTML))
				return
			}

			targetURL, err := url.Parse(targetStr)
			if err != nil {
				w.WriteHeader(http.StatusBadGateway)
				return
			}

			proxy := httputil.NewSingleHostReverseProxy(targetURL)
			origDirector := proxy.Director
			proxy.Director = func(req *http.Request) {
				origDirector(req)
				req.Host = r.Host
				if req.Header.Get("X-Forwarded-Proto") == "" {
					req.Header.Set("X-Forwarded-Proto", "https")
				}
			}
			proxy.ErrorHandler = func(rw http.ResponseWriter, _ *http.Request, _ error) {
				rw.Header().Set("Content-Type", "text/html; charset=utf-8")
				rw.WriteHeader(http.StatusBadGateway)
				_, _ = rw.Write([]byte(unavailableHTML))
			}
			proxy.ServeHTTP(w, r)
		})
	}
}
