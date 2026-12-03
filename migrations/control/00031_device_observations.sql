-- +goose Up
-- One CURRENT advisory snapshot per immutable device. No raw errors, paths,
-- secrets, stream/ERP values or history. It never authorizes health/admission.
CREATE TABLE core.device_observations (
 device_id uuid PRIMARY KEY REFERENCES core.devices(id),
 heartbeat_at timestamptz NOT NULL,
 schema_version smallint NOT NULL CHECK(schema_version IN (1,2)),
 telemetry jsonb,
 CHECK ((schema_version=1 AND telemetry IS NULL) OR
        (schema_version=2 AND telemetry IS NOT NULL AND jsonb_typeof(telemetry)='object'
         AND octet_length(telemetry::text)<=4096))
);
REVOKE ALL ON core.device_observations FROM PUBLIC;
GRANT SELECT,INSERT,UPDATE ON core.device_observations TO crmf_core;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'device observations require a forward migration; preserve current state'; END $$;
-- +goose StatementEnd
