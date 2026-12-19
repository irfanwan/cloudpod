DROP INDEX IF EXISTS idx_deployments_subdomain_unique;

ALTER TABLE deployments
    DROP COLUMN IF EXISTS subdomain;
