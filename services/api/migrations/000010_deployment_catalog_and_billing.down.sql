DELETE FROM deployment_templates
WHERE slug IN ('n8n', 'hermes', 'openclaw', 'openrouter');

UPDATE deployment_templates
SET is_active = TRUE, updated_at = NOW()
WHERE slug IN ('whoami-demo', 'nginx-static');

ALTER TABLE deployments
    DROP COLUMN IF EXISTS expires_at,
    DROP COLUMN IF EXISTS memory_limit_mb,
    DROP COLUMN IF EXISTS cpu_limit,
    DROP COLUMN IF EXISTS price_idr,
    DROP COLUMN IF EXISTS billing_cycle,
    DROP COLUMN IF EXISTS plan_name,
    DROP COLUMN IF EXISTS plan_slug,
    DROP COLUMN IF EXISTS region;

ALTER TABLE deployment_templates
    DROP COLUMN IF EXISTS starting_price_idr,
    DROP COLUMN IF EXISTS coming_soon;
