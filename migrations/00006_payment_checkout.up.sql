-- Keep the existing unique (provider, invoice_id) index and historical IDs.
ALTER TABLE payments
    ALTER COLUMN invoice_id TYPE text USING invoice_id::text,
    ALTER COLUMN provider DROP DEFAULT,
    ADD COLUMN duration_days integer CHECK (duration_days > 0),
    ADD COLUMN pay_url text,
    ADD COLUMN expires_at timestamptz,
    ADD COLUMN invoice_message_id bigint;
CREATE INDEX idx_payments_open ON payments (user_tg_id, provider, created_at DESC)
    WHERE status='active';
