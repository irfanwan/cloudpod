UPDATE ai_products
SET model = 'gemini-pro-latest',
    name = 'Gemini Pro Reasoning',
    updated_at = NOW()
WHERE slug = 'gemini-pro-reasoning';
