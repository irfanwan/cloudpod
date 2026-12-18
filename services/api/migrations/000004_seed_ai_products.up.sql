-- Seed AI Marketplace products catalog.
-- Price is stored in integer IDR (BIGINT); 0 means free sandbox tier.

INSERT INTO ai_products (slug, name, description, provider, model, price_per_unit_idr, is_active)
VALUES
    (
        'gemini-flash-sandbox',
        'Gemini 2.5 Flash (Sandbox Gratis)',
        'Asisten AI cepat untuk pengujian prompt tanpa memotong saldo wallet.',
        'gemini',
        'gemini-2.5-flash',
        0,
        TRUE
    ),
    (
        'gemini-flash-standard',
        'Gemini 2.5 Flash Assistant',
        'Model cepat untuk ringkasan, Q&A, dan bantuan coding. Saldo dipotong Rp 500 hanya jika eksekusi sukses.',
        'gemini',
        'gemini-2.5-flash',
        500,
        TRUE
    ),
    (
        'gemini-pro-reasoning',
        'Gemini 2.5 Pro Reasoning',
        'Model penalaran mendalam untuk analisis arsitektur dan debugging kompleks. Rp 1.500 per eksekusi sukses.',
        'gemini',
        'gemini-2.5-pro',
        1500,
        TRUE
    )
ON CONFLICT (slug) DO NOTHING;
