CREATE INDEX IF NOT EXISTS idx_matched_products_interest_created ON matched_products(user_id, interest_id, created_at DESC);
