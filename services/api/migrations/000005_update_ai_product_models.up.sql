-- Align seeded AI product model names with verified Google Gemini latest aliases.

UPDATE ai_products
SET model = 'gemini-flash-lite-latest',
    name = 'Gemini Flash-Lite (Sandbox Gratis)',
    updated_at = NOW()
WHERE slug = 'gemini-flash-sandbox';

UPDATE ai_products
SET model = 'gemini-flash-latest',
    name = 'Gemini Flash Assistant',
    updated_at = NOW()
WHERE slug = 'gemini-flash-standard';

UPDATE ai_products
SET model = 'gemini-pro-latest',
    name = 'Gemini Pro Reasoning',
    updated_at = NOW()
WHERE slug = 'gemini-pro-reasoning';
