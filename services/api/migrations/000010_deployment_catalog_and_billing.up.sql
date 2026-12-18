-- Upgrade deployment catalog (n8n active + Hermes, OpenClaw, OpenRouter coming soon)
-- and add region, plan, and monthly billing metadata to deployments.

ALTER TABLE deployment_templates
    ADD COLUMN IF NOT EXISTS coming_soon BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS starting_price_idr BIGINT NOT NULL DEFAULT 10000;

ALTER TABLE deployments
    ADD COLUMN IF NOT EXISTS region VARCHAR(32) NOT NULL DEFAULT 'id-jakarta',
    ADD COLUMN IF NOT EXISTS plan_slug VARCHAR(32) NOT NULL DEFAULT 'starter',
    ADD COLUMN IF NOT EXISTS plan_name VARCHAR(64) NOT NULL DEFAULT 'Starter',
    ADD COLUMN IF NOT EXISTS billing_cycle VARCHAR(32) NOT NULL DEFAULT 'monthly',
    ADD COLUMN IF NOT EXISTS price_idr BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS cpu_limit NUMERIC(6,2) NOT NULL DEFAULT 0.50,
    ADD COLUMN IF NOT EXISTS memory_limit_mb INTEGER NOT NULL DEFAULT 512,
    ADD COLUMN IF NOT EXISTS expires_at TIMESTAMPTZ;

-- Deactivate legacy demo templates from the public catalog while preserving FK history.
UPDATE deployment_templates
SET is_active = FALSE, updated_at = NOW()
WHERE slug IN ('whoami-demo', 'nginx-static');

-- Seed production-style app catalog: n8n active, AI agent apps coming soon.
INSERT INTO deployment_templates (
    slug, name, description, image, default_port,
    cpu_limit, memory_limit_mb, is_active, coming_soon, starting_price_idr
)
VALUES
    (
        'n8n',
        'n8n',
        'Workflow automation using n8n.',
        'n8nio/n8n:latest',
        5678,
        0.50,
        512,
        TRUE,
        FALSE,
        10000
    ),
    (
        'hermes',
        'Hermes',
        'Autonomous AI agent workspace.',
        'ghcr.io/nousresearch/hermes-agent:latest',
        8080,
        1.00,
        1024,
        TRUE,
        TRUE,
        20000
    ),
    (
        'openclaw',
        'OpenClaw',
        'Self-hosted AI assistant with web GUI.',
        'ghcr.io/openclaw/openclaw:latest',
        8080,
        1.00,
        1024,
        TRUE,
        TRUE,
        25000
    ),
    (
        'openrouter',
        'OpenRouter',
        'Self-hosted unified AI model routing gateway.',
        'ghcr.io/openrouter/gateway:latest',
        8080,
        0.50,
        512,
        TRUE,
        TRUE,
        15000
    )
ON CONFLICT (slug) DO UPDATE SET
    name = EXCLUDED.name,
    description = EXCLUDED.description,
    image = EXCLUDED.image,
    default_port = EXCLUDED.default_port,
    cpu_limit = EXCLUDED.cpu_limit,
    memory_limit_mb = EXCLUDED.memory_limit_mb,
    is_active = EXCLUDED.is_active,
    coming_soon = EXCLUDED.coming_soon,
    starting_price_idr = EXCLUDED.starting_price_idr,
    updated_at = NOW();
