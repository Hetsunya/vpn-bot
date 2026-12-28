-- A payment may grant access exactly once. Provisioning is deliberately kept
-- outside the transaction and its retry state is durable.
CREATE TABLE payment_applications (
    payment_id UUID PRIMARY KEY REFERENCES payments(id),
    subscription_id UUID NOT NULL REFERENCES subscriptions(id),
    create_client BOOLEAN NOT NULL DEFAULT FALSE,
    sync_status VARCHAR(32) NOT NULL DEFAULT 'pending',
    sync_attempts INTEGER NOT NULL DEFAULT 0,
    last_sync_error TEXT,
    applied_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    synced_at TIMESTAMP
);

CREATE INDEX idx_payment_applications_pending_sync
    ON payment_applications(sync_status, applied_at);
