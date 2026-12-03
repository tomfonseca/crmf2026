-- +goose Up
-- Device credentials are separate from human sessions and MFA custody.
CREATE INDEX devices_public_key_idx ON core.devices(public_key);
CREATE TABLE core.device_attempts (
 purpose text NOT NULL CHECK(purpose IN ('pair','challenge','token')),
 kind text NOT NULL CHECK(kind IN ('global','ip','proof')),
 slot integer NOT NULL CHECK(slot BETWEEN 0 AND 4095),
 window_start timestamptz NOT NULL,
 attempts integer NOT NULL CHECK(attempts BETWEEN 1 AND 1000),
 PRIMARY KEY(purpose,kind,slot),
 CHECK(kind<>'global' OR slot=0)
);
CREATE TABLE core.device_challenges (
 id uuid PRIMARY KEY,
 device_id uuid NOT NULL REFERENCES core.devices,
 nonce_hash bytea UNIQUE NOT NULL CHECK(octet_length(nonce_hash)=32),
 issued_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL,
 consumed_at timestamptz,
 CHECK(expires_at>issued_at AND expires_at<=issued_at+interval '60 seconds')
);
CREATE INDEX device_challenges_device_idx ON core.device_challenges(device_id,expires_at);
CREATE TABLE core.device_sessions (
 id uuid PRIMARY KEY,
 device_id uuid NOT NULL REFERENCES core.devices,
 token_hash bytea UNIQUE NOT NULL CHECK(octet_length(token_hash)=32),
 issued_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL,
 CHECK(expires_at>issued_at AND expires_at<=issued_at+interval '15 minutes')
);
CREATE INDEX device_sessions_device_idx ON core.device_sessions(device_id,expires_at);
REVOKE ALL ON core.device_attempts,core.device_challenges,core.device_sessions FROM PUBLIC;
GRANT SELECT,INSERT,UPDATE ON core.device_attempts,core.device_challenges TO crmf_core;
GRANT SELECT,INSERT,DELETE ON core.device_sessions TO crmf_core;
GRANT DELETE ON core.device_challenges TO crmf_core;

-- +goose StatementBegin
CREATE FUNCTION core.preserve_device_binding() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF (NEW.id,NEW.tenant_id,NEW.store_id,NEW.public_key,NEW.paired_at,NEW.created_at)
  IS DISTINCT FROM (OLD.id,OLD.tenant_id,OLD.store_id,OLD.public_key,OLD.paired_at,OLD.created_at)
  OR (OLD.status='revoked' AND NEW.status<>'revoked')
  OR (OLD.revoked_at IS NOT NULL AND NEW.revoked_at IS DISTINCT FROM OLD.revoked_at) THEN
  RAISE EXCEPTION 'device binding and revocation are immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.preserve_device_binding() FROM PUBLIC;
CREATE TRIGGER preserve_device_binding BEFORE UPDATE ON core.devices FOR EACH ROW EXECUTE FUNCTION core.preserve_device_binding();
-- +goose StatementBegin
CREATE FUNCTION core.preserve_device_challenge() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF (NEW.id,NEW.device_id,NEW.nonce_hash,NEW.issued_at,NEW.expires_at)
  IS DISTINCT FROM (OLD.id,OLD.device_id,OLD.nonce_hash,OLD.issued_at,OLD.expires_at)
  OR (OLD.consumed_at IS NOT NULL AND NEW.consumed_at IS DISTINCT FROM OLD.consumed_at) THEN
  RAISE EXCEPTION 'device challenge binding is immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.preserve_device_challenge() FROM PUBLIC;
CREATE TRIGGER preserve_device_challenge BEFORE UPDATE ON core.device_challenges FOR EACH ROW EXECUTE FUNCTION core.preserve_device_challenge();
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'device authentication is irreversible; deploy a forward migration'; END $$;
-- +goose StatementEnd
