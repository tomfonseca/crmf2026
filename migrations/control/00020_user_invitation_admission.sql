-- +goose Up
-- The auth role may read only the commercial policy needed for admission.
GRANT SELECT (tenant_id,status,plan_id,overrides) ON core.subscriptions TO crmf_auth;
GRANT SELECT (id,sync_interval_seconds,max_stores,max_users,history_months,modules) ON core.plans TO crmf_auth;

-- Narrow locking capability: no metadata update/ownership is granted to auth.
-- +goose StatementBegin
CREATE FUNCTION core.lock_user_admission(network uuid) RETURNS boolean
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
BEGIN
    PERFORM t.id FROM core.tenants t WHERE t.id=network FOR UPDATE;
    IF NOT FOUND THEN RETURN false; END IF;
    PERFORM s.id FROM core.subscriptions s JOIN core.plans p ON p.id=s.plan_id
    WHERE s.tenant_id=network FOR SHARE OF s,p;
    RETURN FOUND;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.lock_user_admission(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION core.lock_user_admission(uuid) TO crmf_auth;

ALTER TABLE auth.user_tokens ADD CONSTRAINT bounded_user_invitation CHECK (
 kind<>'invite' OR used_at IS NOT NULL OR
 (realm IS NOT NULL AND expires_at<=created_at+interval '72 hours')
);
CREATE UNIQUE INDEX user_tokens_one_invite_idx ON auth.user_tokens(user_id,realm)
WHERE kind='invite' AND used_at IS NULL;

CREATE TABLE auth.invitation_deliveries (
 id uuid PRIMARY KEY,
 user_id uuid NOT NULL REFERENCES auth.users ON DELETE CASCADE,
 tenant_id uuid REFERENCES core.tenants,
 realm text NOT NULL CHECK (realm IN ('tenant','platform')),
 CHECK ((realm='tenant' AND tenant_id IS NOT NULL) OR (realm='platform' AND tenant_id IS NULL)),
 custody_id bytea NOT NULL CHECK (octet_length(custody_id)=32),
 payload_enc bytea,
 state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','claimed','finished')),
 created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 expires_at timestamptz NOT NULL DEFAULT statement_timestamp()+interval '15 minutes',
 claimed_at timestamptz,
 finished_at timestamptz,
 CHECK (expires_at=created_at+interval '15 minutes'),
 CHECK ((state='pending' AND claimed_at IS NULL AND finished_at IS NULL AND payload_enc IS NOT NULL)
 OR (state='claimed' AND claimed_at IS NOT NULL AND finished_at IS NULL AND payload_enc IS NOT NULL)
 OR (state='finished' AND finished_at IS NOT NULL AND payload_enc IS NULL))
);
CREATE INDEX invitation_deliveries_pending_idx ON auth.invitation_deliveries(custody_id,created_at)
WHERE state='pending';
GRANT SELECT,INSERT,UPDATE,DELETE ON auth.invitation_deliveries TO crmf_auth;
REVOKE ALL ON auth.invitation_deliveries FROM PUBLIC,crmf_core;

-- +goose StatementBegin
CREATE FUNCTION auth.guard_invitation_delivery() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF (NEW.id,NEW.user_id,NEW.tenant_id,NEW.realm,NEW.custody_id,NEW.created_at,NEW.expires_at)
 IS DISTINCT FROM (OLD.id,OLD.user_id,OLD.tenant_id,OLD.realm,OLD.custody_id,OLD.created_at,OLD.expires_at)
 OR (OLD.state='finished')
 OR (OLD.state='claimed' AND NEW.state<>'finished')
 OR (OLD.state='pending' AND NEW.state NOT IN ('claimed','finished'))
 OR (NEW.state<>'finished' AND NEW.payload_enc IS DISTINCT FROM OLD.payload_enc)
 OR (OLD.claimed_at IS NOT NULL AND NEW.claimed_at IS DISTINCT FROM OLD.claimed_at)
 THEN RAISE EXCEPTION 'invitation delivery is immutable and terminal' USING ERRCODE='23514'; END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER guard_invitation_delivery BEFORE UPDATE ON auth.invitation_deliveries
FOR EACH ROW EXECUTE FUNCTION auth.guard_invitation_delivery();
REVOKE ALL ON FUNCTION auth.guard_invitation_delivery() FROM PUBLIC;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 RAISE EXCEPTION 'user_invitation_admission is irreversible; deploy a forward migration';
END $$;
-- +goose StatementEnd
