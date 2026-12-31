-- Reject ambiguous historical installations rather than choosing an identity.
CREATE UNIQUE INDEX one_controller ON servers ((true));
CREATE UNIQUE INDEX one_delivery ON node_clients(subscription_id);
CREATE UNIQUE INDEX one_current_grant ON subscriptions(user_tg_id) WHERE is_active;
ALTER TABLE subscriptions ADD COLUMN suspended boolean NOT NULL DEFAULT false,
    ADD COLUMN period_start timestamptz;
ALTER TABLE node_clients ADD COLUMN desired_revision bigint NOT NULL DEFAULT 1,
    ADD COLUMN delivered_revision bigint NOT NULL DEFAULT 0,
    ADD COLUMN native_id text,
    ADD COLUMN lease_owner uuid,
    ADD COLUMN lease_until timestamptz,
    ADD COLUMN validated_at timestamptz,
    ADD COLUMN delivered_until timestamptz,
    ADD COLUMN catalog_id text,
    ADD COLUMN pending_since timestamptz DEFAULT now();
CREATE TABLE subscription_actions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    subscription_id uuid NOT NULL REFERENCES subscriptions(id),
    action text NOT NULL CHECK(action IN ('suspend','restore','rotate-url','replace-credentials')),
    actor bigint NOT NULL, reason text NOT NULL, occurred_at timestamptz NOT NULL DEFAULT now()
);

DO $$
BEGIN
 IF EXISTS(SELECT FROM node_clients n JOIN subscriptions s ON s.id=n.subscription_id
           WHERE s.panel_client_id<>n.panel_client_id OR (n.status IN ('revoking','revoked') AND s.is_active))
 OR EXISTS(SELECT FROM subscriptions s WHERE is_active AND
    (status<>'active' OR NOT EXISTS(SELECT FROM node_clients n JOIN servers v ON n.server_id=v.id WHERE v.is_active AND n.subscription_id=s.id))) THEN
    RAISE EXCEPTION 'Conflicting subscription identities or pending revocations. Review native upgrade first';
 END IF;
END $$;

-- Never infer an existing email from the subscription UUID.
UPDATE node_clients SET status='revoking' WHERE status NOT IN ('revoking','revoked')
 AND subscription_id IN (SELECT id FROM subscriptions WHERE NOT is_active);
UPDATE node_clients SET next_sync_at=now() WHERE status<>'revoked';
UPDATE node_clients SET config_uri=NULL,pending_since=CASE WHEN status='revoking' THEN now() END WHERE status IN ('revoked','revoking');

-- Intent and work commit together. Never reset a running lease on renewal.
CREATE FUNCTION schedule_entitlement() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE controller int;
BEGIN
 SELECT id INTO STRICT controller FROM servers WHERE is_active;
 INSERT INTO node_clients AS n(subscription_id,server_id,client_email,panel_client_id,status)
 VALUES(NEW.id,controller,'sub_'||NEW.id::text||'_n'||controller,NEW.panel_client_id,
        CASE WHEN NEW.is_active AND NOT NEW.suspended THEN 'pending' ELSE 'revoking' END)
 ON CONFLICT(subscription_id) DO UPDATE SET
   desired_revision=n.desired_revision+1, next_sync_at=now(),updated_at=now(),
   pending_since=coalesce(n.pending_since,now()),consecutive_failures=0,
   status=CASE WHEN n.panel_client_id<>NEW.panel_client_id THEN 'revoking' ELSE excluded.status END,
   config_uri=CASE WHEN excluded.status='pending' AND n.panel_client_id=NEW.panel_client_id THEN n.config_uri END;
 RETURN NEW;
END $$;
CREATE TRIGGER subscription_delivery AFTER INSERT OR UPDATE OF is_active,status,expires_at,suspended,panel_client_id
 ON subscriptions FOR EACH ROW EXECUTE FUNCTION schedule_entitlement();

CREATE INDEX delivery_due ON node_clients(next_sync_at,id);
CREATE INDEX delivery_pending ON node_clients(pending_since) WHERE pending_since IS NOT NULL;
