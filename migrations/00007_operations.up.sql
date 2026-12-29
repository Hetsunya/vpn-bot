-- Empty legacy fields only after authenticated encryption in the operator command.
ALTER TABLE servers ADD COLUMN panel_credentials bytea;
ALTER TABLE servers ADD CONSTRAINT encrypted_panel_exclusive CHECK (
    panel_credentials IS NULL OR
    (panel_url = '' AND api_secret = '' AND panel_username = '' AND panel_password = '')
);

ALTER TABLE node_clients
    ADD COLUMN next_sync_at timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN consecutive_failures integer NOT NULL DEFAULT 0;
CREATE INDEX idx_node_clients_due ON node_clients(next_sync_at, id) WHERE status <> 'revoked';
CREATE INDEX idx_applications_subscription ON payment_applications(subscription_id);

-- Do not replay receipts for historical payments.
CREATE TABLE payment_receipts (
    payment_id uuid PRIMARY KEY REFERENCES payment_applications(payment_id),
    state text NOT NULL DEFAULT 'pending'
        CHECK (state IN ('pending','sending','sent','uncertain','failed')),
    attempts integer NOT NULL DEFAULT 0,
    available_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX idx_receipts_due ON payment_receipts(available_at) WHERE state='pending';
