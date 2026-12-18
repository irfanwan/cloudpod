-- Revert AI product copy changes.

UPDATE ai_products
SET name = 'Gemini Flash-Lite (Sandbox Gratis)',
    description = 'Asisten AI cepat untuk pengujian prompt tanpa memotong saldo wallet.',
    updated_at = NOW()
WHERE slug = 'gemini-flash-sandbox';

UPDATE ai_products
SET name = 'Gemini Flash Assistant',
    description = 'Model cepat untuk ringkasan, Q&A, dan bantuan coding. Saldo dipotong Rp 500 hanya jika eksekusi sukses.',
    updated_at = NOW()
WHERE slug = 'gemini-flash-standard';

UPDATE ai_products
SET name = 'Gemini 3 Flash Reasoning',
    description = 'Model penalaran mendalam untuk analisis arsitektur dan debugging kompleks. Rp 1.500 per eksekusi sukses.',
    updated_at = NOW()
WHERE slug = 'gemini-pro-reasoning';
