-- Provider IDs are only unique within a provider.  `processing` is a durable
-- lease/state used to prevent concurrent webhook deliveries from applying one
-- payment more than once.
ALTER TABLE payments ADD COLUMN IF NOT EXISTS provider VARCHAR(50) NOT NULL DEFAULT 'cryptobot';
ALTER TABLE payments DROP CONSTRAINT IF EXISTS payments_invoice_id_key;
CREATE UNIQUE INDEX IF NOT EXISTS idx_payments_provider_invoice_id
    ON payments(provider, invoice_id);
CREATE INDEX IF NOT EXISTS idx_payments_provider_status
    ON payments(provider, status);
