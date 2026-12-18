-- CloudDeck Initial Schema (PostgreSQL 16+)
-- Menggunakan BIGINT untuk semua nilai rupiah (tanpa floating point)
-- dan constraint unik untuk mencegah pemrosesan ganda (idempotency).

CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(120) NOT NULL,
    email VARCHAR(255) NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role VARCHAR(32) NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'admin')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS wallets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    balance_idr BIGINT NOT NULL DEFAULT 0 CHECK (balance_idr >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS wallet_transactions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    wallet_id UUID NOT NULL REFERENCES wallets(id) ON DELETE RESTRICT,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    type VARCHAR(32) NOT NULL CHECK (type IN ('topup', 'purchase', 'refund', 'adjustment')),
    status VARCHAR(32) NOT NULL CHECK (status IN ('pending', 'succeeded', 'failed', 'cancelled')),
    amount_idr BIGINT NOT NULL CHECK (amount_idr > 0),
    reference VARCHAR(128) NOT NULL UNIQUE,
    provider VARCHAR(64),
    provider_reference VARCHAR(128),
    description TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_wallet_tx_provider_ref_unique
    ON wallet_transactions (provider, provider_reference)
    WHERE provider IS NOT NULL AND provider_reference IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_wallet_tx_wallet_created
    ON wallet_transactions (wallet_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_wallet_tx_user_created
    ON wallet_transactions (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS payment_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider VARCHAR(64) NOT NULL,
    provider_event_id VARCHAR(128),
    transaction_id UUID REFERENCES wallet_transactions(id) ON DELETE SET NULL,
    event_type VARCHAR(64) NOT NULL,
    processing_status VARCHAR(32) NOT NULL CHECK (processing_status IN ('received', 'processed', 'ignored', 'failed')),
    received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    processed_at TIMESTAMPTZ,
    payload_redacted JSONB
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_payment_events_provider_event_unique
    ON payment_events (provider, provider_event_id)
    WHERE provider_event_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_payment_events_transaction_id
    ON payment_events (transaction_id);

CREATE TABLE IF NOT EXISTS deployment_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug VARCHAR(64) NOT NULL UNIQUE,
    name VARCHAR(120) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    image VARCHAR(255) NOT NULL,
    default_port INTEGER CHECK (default_port IS NULL OR (default_port > 0 AND default_port <= 65535)),
    cpu_limit NUMERIC(4,2) NOT NULL DEFAULT 0.50 CHECK (cpu_limit > 0),
    memory_limit_mb INTEGER NOT NULL DEFAULT 128 CHECK (memory_limit_mb > 0),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS deployments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    template_id UUID NOT NULL REFERENCES deployment_templates(id) ON DELETE RESTRICT,
    runtime_id VARCHAR(128),
    name VARCHAR(120) NOT NULL,
    status VARCHAR(32) NOT NULL CHECK (status IN ('queued', 'creating', 'running', 'stopped', 'failed')),
    internal_port INTEGER CHECK (internal_port IS NULL OR (internal_port > 0 AND internal_port <= 65535)),
    public_port INTEGER CHECK (public_port IS NULL OR (public_port > 0 AND public_port <= 65535)),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    stopped_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_deployments_user_created
    ON deployments (user_id, created_at DESC);

CREATE TABLE IF NOT EXISTS ai_products (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug VARCHAR(64) NOT NULL UNIQUE,
    name VARCHAR(120) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    provider VARCHAR(64) NOT NULL,
    model VARCHAR(120) NOT NULL,
    price_per_unit_idr BIGINT CHECK (price_per_unit_idr IS NULL OR price_per_unit_idr >= 0),
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ai_usages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    product_id UUID NOT NULL REFERENCES ai_products(id) ON DELETE RESTRICT,
    status VARCHAR(32) NOT NULL CHECK (status IN ('pending', 'succeeded', 'failed')),
    units BIGINT CHECK (units IS NULL OR units >= 0),
    charged_amount_idr BIGINT CHECK (charged_amount_idr IS NULL OR charged_amount_idr >= 0),
    provider_request_id VARCHAR(128),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ai_usages_user_created
    ON ai_usages (user_id, created_at DESC);
