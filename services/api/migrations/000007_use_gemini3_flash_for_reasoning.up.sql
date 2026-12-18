-- Use gemini-3-flash-preview (verified active on free tier) for the third AI product
-- because gemini-pro-latest returns 429 quota limit on Google AI Studio free tier.

UPDATE ai_products
SET model = 'gemini-3-flash-preview',
    name = 'Gemini 3 Flash Reasoning',
    updated_at = NOW()
WHERE slug = 'gemini-pro-reasoning';
