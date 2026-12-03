-- +goose Up
CREATE TABLE core.device_signing_custody (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 key_version uuid NOT NULL CHECK(key_version<>'00000000-0000-0000-0000-000000000000'::uuid),
 public_key bytea NOT NULL CHECK(octet_length(public_key)=32),
 created_at timestamptz NOT NULL DEFAULT statement_timestamp()
);
REVOKE ALL ON core.device_signing_custody FROM PUBLIC;
GRANT SELECT ON core.device_signing_custody TO crmf_core;
-- +goose StatementBegin
CREATE FUNCTION core.guard_device_signing_custody() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN RAISE EXCEPTION 'recover original device signing custody; explicit rekey migration required' USING ERRCODE='42501'; END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.guard_device_signing_custody() FROM PUBLIC;
CREATE TRIGGER guard_device_signing_rows BEFORE UPDATE OR DELETE ON core.device_signing_custody FOR EACH ROW EXECUTE FUNCTION core.guard_device_signing_custody();
CREATE TRIGGER guard_device_signing_truncate BEFORE TRUNCATE ON core.device_signing_custody FOR EACH STATEMENT EXECUTE FUNCTION core.guard_device_signing_custody();
-- +goose StatementBegin
CREATE FUNCTION core.initialize_device_signing(p_version uuid,p_public bytea) RETURNS void LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF current_user<>'crmf_migrator' THEN RAISE EXCEPTION 'isolated migration role required' USING ERRCODE='42501'; END IF;
 LOCK TABLE core.device_signing_custody IN EXCLUSIVE MODE NOWAIT;
 IF EXISTS(SELECT 1 FROM core.device_signing_custody) THEN RAISE EXCEPTION 'recover original device signing custody' USING ERRCODE='23505'; END IF;
 -- Lock device state only; human authentication/tenant custody is independent.
 LOCK TABLE core.device_attempts,core.devices,core.pairing_codes,core.device_challenges,core.device_sessions IN SHARE MODE NOWAIT;
 IF EXISTS(SELECT 1 FROM core.devices) OR EXISTS(SELECT 1 FROM core.device_attempts)
 OR EXISTS(SELECT 1 FROM core.device_challenges) OR EXISTS(SELECT 1 FROM core.device_sessions)
 OR EXISTS(SELECT 1 FROM core.pairing_codes WHERE used_at IS NOT NULL)
 OR EXISTS(SELECT 1 FROM core.audit_log WHERE action LIKE 'device.%' OR action='hq.device_revoked') THEN
  RAISE EXCEPTION 'device state exists; explicit recovery migration required' USING ERRCODE='23514';
 END IF;
 INSERT INTO core.device_signing_custody(singleton,key_version,public_key)VALUES(true,p_version,p_public);
 INSERT INTO core.audit_log(action,target,detail)VALUES('device_signing.initialized',p_version::text,'{}'::jsonb);
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.initialize_device_signing(uuid,bytea) FROM PUBLIC,crmf_core,crmf_auth;
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'device signing custody is irreversible; deploy a forward migration'; END $$;
-- +goose StatementEnd
