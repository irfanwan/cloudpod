UPDATE ai_products
SET model = 'gemini-2.5-flash',
    name = 'Gemini 2.5 Flash (Sandbox Gratis)',
    updated_at = NOW()
WHERE slug = 'gemini-flash-sandbox';

UPDATE ai_products
SET model = 'gemini-2.5-flash',
    name = 'Gemini 2.5 Flash Assistant',
    updated_at = NOW()
WHERE slug = 'gemini-flash-standard';

UPDATE ai_products
SET model = 'gemini-2.5-pro',
    name = 'Gemini 2.5 Pro Reasoning',
    updated_at = NOW()
WHERE slug = 'gemini-pro-reasoning';
