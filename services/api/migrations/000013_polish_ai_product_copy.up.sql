-- Polish AI product names and descriptions to clean English (remove sandbox/Indonesian wording).

UPDATE ai_products
SET name = 'Gemini Flash-Lite',
    description = 'Fast lightweight AI assistant for everyday chat and quick answers at no cost.',
    updated_at = NOW()
WHERE slug = 'gemini-flash-sandbox';

UPDATE ai_products
SET name = 'Gemini Flash Assistant',
    description = 'Fast model for summaries, Q&A, and coding assistance.',
    updated_at = NOW()
WHERE slug = 'gemini-flash-standard';

UPDATE ai_products
SET name = 'Gemini 3 Flash Reasoning',
    description = 'Advanced reasoning model for architecture analysis and complex debugging.',
    updated_at = NOW()
WHERE slug = 'gemini-pro-reasoning';
