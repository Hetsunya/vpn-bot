-- A subscription is now the user's entitlement. Legacy panel fields remain
-- during the transition so existing installations and payment history survive.
ALTER TABLE servers ADD COLUMN IF NOT EXISTS panel_username VARCHAR(255) NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN IF NOT EXISTS panel_password VARCHAR(255) NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN IF NOT EXISTS inbound_ids JSONB NOT NULL DEFAULT '[]'::jsonb;

-- Old installations stored only api_secret. Treat it as the panel password
-- until an operator explicitly configures a server username/password.
UPDATE servers SET panel_password = api_secret WHERE panel_password = '' AND api_secret <> '';

ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS subscription_token UUID DEFAULT gen_random_uuid();
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS status VARCHAR(32) NOT NULL DEFAULT 'active';
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS tariff_days INTEGER;
UPDATE subscriptions SET subscription_token = gen_random_uuid() WHERE subscription_token IS NULL;
ALTER TABLE subscriptions ALTER COLUMN subscription_token SET NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_subscriptions_token ON subscriptions(subscription_token);
CREATE INDEX IF NOT EXISTS idx_subscriptions_active ON subscriptions(status, expires_at);

CREATE TABLE node_clients (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subscription_id UUID NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
    server_id INTEGER NOT NULL REFERENCES servers(id),
    client_email VARCHAR(255) NOT NULL,
    panel_client_id UUID NOT NULL,
    status VARCHAR(32) NOT NULL DEFAULT 'pending',
    sync_attempts INTEGER NOT NULL DEFAULT 0,
    last_sync_error TEXT,
    config_uri TEXT,
    provisioned_at TIMESTAMP,
    revoked_at TIMESTAMP,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT node_clients_status CHECK (status IN ('pending','retry','provisioned','revoking','revoked')),
    CONSTRAINT node_clients_subscription_server UNIQUE (subscription_id, server_id),
    CONSTRAINT node_clients_server_email UNIQUE (server_id, client_email)
);
CREATE INDEX idx_node_clients_sync ON node_clients(status, updated_at);
CREATE INDEX idx_node_clients_subscription ON node_clients(subscription_id, status);

-- Backfill one node-client row for every provisionable legacy subscription.
INSERT INTO node_clients(subscription_id, server_id, client_email, panel_client_id, status, config_uri, provisioned_at)
SELECT id, server_id, client_email, panel_client_id::uuid,
       CASE WHEN is_active THEN 'provisioned' ELSE 'revoked' END,
       NULL, CASE WHEN is_active THEN CURRENT_TIMESTAMP ELSE NULL END
FROM subscriptions
WHERE server_id IS NOT NULL AND client_email <> '' AND panel_client_id IS NOT NULL
ON CONFLICT (subscription_id, server_id) DO NOTHING;
