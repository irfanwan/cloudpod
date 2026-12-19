-- Add unique subdomain per deployment for automatic HTTPS routing via Caddy.

ALTER TABLE deployments
    ADD COLUMN IF NOT EXISTS subdomain VARCHAR(80);

UPDATE deployments
SET subdomain = 'app-' || LEFT(id::text, 8)
WHERE subdomain IS NULL;

CREATE UNIQUE INDEX IF NOT EXISTS idx_deployments_subdomain_unique
    ON deployments (subdomain)
    WHERE subdomain IS NOT NULL;
