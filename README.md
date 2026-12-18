# CloudPod

A self-service cloud platform for deploying managed containerized applications, managing prepaid wallet billing, and accessing AI chat & APIs.

## Key Features

- **Authentication & Security:** Passwordless 6-digit Email OTP (SMTP), Google OAuth 2.0, Cloudflare Turnstile bot protection, HTTP-only session cookies, and 30-minute idle auto-logout.
- **Billing & Wallet:** Prepaid IDR ledger with atomic `SELECT ... FOR UPDATE` balance updates, idempotent QRIS top-up via Sumopod Managed Payment Sandbox, and verified webhook settlement (Svix HMAC-SHA256 / `X-Webhook-Token`).
- **Container Deployments:** One-click managed **n8n** deployment powered by Docker Engine SDK with server-enforced CPU/RAM/PID limits, monthly & yearly plans, HTTP readiness probing (`starting` → `running`), and full Start / Stop / Delete lifecycle.
- **AI Chat & API:** Multi-turn persistent AI Chat (Google Gemini) and user-managed API keys (`cp_live_...`, stored as SHA-256 hashes) with a Bearer-authenticated external endpoint and usage history.
- **Admin Console:** Dedicated admin dashboard for platform metrics, user management (search, filter, sort, pagination, activate/deactivate, delete), and new-user notifications.

## Tech Stack

- **Frontend:** React, TypeScript, Vite, Tailwind CSS v4, shadcn/ui, Lucide Icons (`apps/web`)
- **Backend:** Go, `chi/v5`, `pgx/v5`, `golang-migrate/v4`, Docker Go SDK (`services/api`)
- **Database & Cache:** PostgreSQL 16, Redis 7 (`infra/docker-compose.yml`)
- **Integrations:** Sumopod Managed Payment Sandbox, Google Gemini API, Google OAuth 2.0, Cloudflare Turnstile, SMTP

## Quick Start (Local Development)

### Prerequisites
- Go `>= 1.22`
- Node.js `>= 20` & npm
- Docker Desktop

### 1. Configure Environment
```bash
cp .env.example .env
cp apps/web/.env.example apps/web/.env
```
Fill in your credentials in `.env` (PostgreSQL, Sumopod Sandbox keys, Gemini API key, SMTP, Google OAuth, and Cloudflare Turnstile).

### 2. Start PostgreSQL & Redis
```bash
docker compose -f infra/docker-compose.yml up -d
```

### 3. Run Database Migrations & Backend API
```bash
cd services/api
go run ./cmd/migrate up
go run ./cmd/api
```
Backend runs on `http://localhost:8080`.

### 4. Start Frontend
```bash
cd apps/web
npm install
npm run dev
```
Frontend runs on `http://localhost:5173`.

## Testing

```bash
# Backend unit & integration tests
cd services/api
go test -count=1 ./...

# Frontend typecheck & production build
cd apps/web
npm run typecheck
npm run build
```
