-- Seed safe, lightweight, version-pinned container templates (allowlist).
-- Users can ONLY deploy from active templates in this table.

INSERT INTO deployment_templates (slug, name, description, image, default_port, cpu_limit, memory_limit_mb, is_active)
VALUES
    (
        'whoami-demo',
        'HTTP Whoami Demo',
        'Server HTTP Go ultra-ringan (~6 MB) yang menampilkan info container dan request header. Cocok untuk demo cepat.',
        'traefik/whoami:v1.10.3',
        80,
        0.25,
        64,
        TRUE
    ),
    (
        'nginx-static',
        'Nginx Web Server (Unprivileged)',
        'Web server Nginx non-root ringan untuk melayani halaman statis pada port 8080.',
        'nginxinc/nginx-unprivileged:1.27-alpine',
        8080,
        0.25,
        64,
        TRUE
    )
ON CONFLICT (slug) DO NOTHING;
