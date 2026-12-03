-- +goose Up
-- A reservation identifies the device before its public key exists. Pairing
-- remains the only operation that may create an authenticated core.devices row.
CREATE TABLE core.device_enrollments (
 id uuid PRIMARY KEY CHECK(id<>'00000000-0000-0000-0000-000000000000'::uuid),
 store_id uuid NOT NULL REFERENCES core.stores(id),
 tenant_id uuid NOT NULL REFERENCES core.tenants(id),
 name text NOT NULL CHECK(length(name) BETWEEN 1 AND 100 AND name=btrim(name)),
 pairing_id uuid NOT NULL UNIQUE REFERENCES core.pairing_codes(id),
 status text NOT NULL DEFAULT 'pending' CHECK(status IN ('pending','paired','cancelled')),
 created_by uuid NOT NULL REFERENCES auth.users(id),
 created_at timestamptz NOT NULL DEFAULT statement_timestamp()
);
CREATE UNIQUE INDEX one_pending_enrollment_per_store ON core.device_enrollments(store_id) WHERE status='pending';
CREATE INDEX device_enrollments_store_page ON core.device_enrollments(store_id,id);
REVOKE ALL ON core.device_enrollments FROM PUBLIC;
GRANT SELECT,INSERT,UPDATE ON core.device_enrollments TO crmf_core;
-- +goose StatementBegin
CREATE FUNCTION core.preserve_device_enrollment() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF (NEW.id,NEW.store_id,NEW.tenant_id,NEW.name,NEW.created_by,NEW.created_at)
  IS DISTINCT FROM (OLD.id,OLD.store_id,OLD.tenant_id,OLD.name,OLD.created_by,OLD.created_at)
  OR (OLD.status<>'pending' AND NEW IS DISTINCT FROM OLD) THEN
  RAISE EXCEPTION 'preserve original enrollment identity' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.preserve_device_enrollment() FROM PUBLIC;
CREATE TRIGGER preserve_device_enrollment BEFORE UPDATE ON core.device_enrollments FOR EACH ROW EXECUTE FUNCTION core.preserve_device_enrollment();

-- V3 adds the approved server inventory without changing existing V1/V2 bytes.
ALTER TABLE core.device_observations DROP CONSTRAINT device_observations_schema_version_check;
ALTER TABLE core.device_observations DROP CONSTRAINT device_observations_check;
ALTER TABLE core.device_observations ADD CONSTRAINT device_observations_schema_version_check CHECK(schema_version IN (1,2,3));
ALTER TABLE core.device_observations ADD CONSTRAINT device_observations_check CHECK(
 (schema_version=1 AND telemetry IS NULL) OR
 (schema_version=2 AND telemetry IS NOT NULL AND jsonb_typeof(telemetry)='object' AND octet_length(telemetry::text)<=4096) OR
 (schema_version=3 AND telemetry IS NOT NULL AND jsonb_typeof(telemetry)='object' AND octet_length(telemetry::text)<=8192)
);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'device enrollment is irreversible; deploy a forward migration'; END $$;
-- +goose StatementEnd
