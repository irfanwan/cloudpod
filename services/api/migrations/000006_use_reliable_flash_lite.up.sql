-- Use gemini-flash-lite-latest for the paid Flash Assistant product as well
-- because gemini-flash-latest frequently returns 503 on Google AI Studio free tier.

UPDATE ai_products
SET model = 'gemini-flash-lite-latest',
    updated_at = NOW()
WHERE slug = 'gemini-flash-standard';
