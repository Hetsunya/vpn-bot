ALTER TABLE payments ADD COLUMN provider_account text NOT NULL DEFAULT '',
 ADD COLUMN order_version smallint NOT NULL DEFAULT 0,
 ADD COLUMN check_after timestamptz NOT NULL DEFAULT now(),
 ADD COLUMN lookup_failures int NOT NULL DEFAULT 0;
CREATE INDEX settlement_due ON payments(provider,check_after,id) WHERE status IN ('active','expired');
CREATE TABLE settlement_cursor(
 provider text NOT NULL, account text NOT NULL, page_offset bigint NOT NULL DEFAULT 0,
 PRIMARY KEY(provider,account)
);
CREATE TABLE settlement_review(
 provider text NOT NULL, account text NOT NULL, invoice text NOT NULL,
 reason text NOT NULL, payment_id uuid REFERENCES payments(id), owner_role text NOT NULL DEFAULT 'owner',
 reported_at timestamptz NOT NULL DEFAULT now(), resolved_at timestamptz,
 PRIMARY KEY(provider,account,invoice,reason)
);
-- Snapshot the verified terms and resulting deadline, independent of subsequent renewals.
CREATE TABLE settlement_evidence(
 payment_id uuid PRIMARY KEY REFERENCES payment_applications(payment_id),
 provider text NOT NULL, account text NOT NULL, invoice text NOT NULL,
 user_tg_id bigint NOT NULL, amount numeric NOT NULL, asset text NOT NULL,
 term_days integer NOT NULL CHECK(term_days>0), paid_through timestamptz NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT now(), order_version smallint NOT NULL,
 UNIQUE(provider,account,invoice)
);
CREATE FUNCTION protect_evidence() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_TABLE_NAME='payments' THEN
   IF (OLD.id,OLD.provider,OLD.user_tg_id,OLD.amount,OLD.asset,OLD.duration_days,OLD.order_version)
      IS NOT DISTINCT FROM (NEW.id,NEW.provider,NEW.user_tg_id,NEW.amount,NEW.asset,NEW.duration_days,NEW.order_version)
      AND (OLD.invoice_id=NEW.invoice_id OR (OLD.status='creating' AND OLD.invoice_id='order:'||OLD.id::text))
      AND (OLD.provider_account=NEW.provider_account OR (OLD.order_version=0 AND OLD.provider_account='' AND OLD.status IN ('active','expired')))
      THEN RETURN NEW; END IF;
 END IF;
 RAISE EXCEPTION 'immutable settlement evidence';
END $$;
CREATE TRIGGER keep_order BEFORE UPDATE ON payments FOR EACH ROW EXECUTE FUNCTION protect_evidence();
CREATE TRIGGER keep_evidence BEFORE UPDATE OR DELETE ON settlement_evidence FOR EACH ROW EXECUTE FUNCTION protect_evidence();
CREATE INDEX unresolved_creation ON payments(provider,created_at) WHERE status IN ('uncertain','creating');
CREATE INDEX review_by_payment ON settlement_review(payment_id);
