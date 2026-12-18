UPDATE ai_products
SET model = 'gemini-flash-latest',
    updated_at = NOW()
WHERE slug = 'gemini-flash-standard';
