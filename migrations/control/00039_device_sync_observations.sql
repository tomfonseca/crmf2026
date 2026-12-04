-- +goose Up
ALTER TABLE core.device_observations DROP CONSTRAINT device_observations_schema_version_check;
ALTER TABLE core.device_observations DROP CONSTRAINT device_observations_check;
ALTER TABLE core.device_observations ADD CONSTRAINT device_observations_schema_version_check CHECK(schema_version IN (1,2,3,4));
ALTER TABLE core.device_observations ADD CONSTRAINT device_observations_check CHECK(
 (schema_version=1 AND telemetry IS NULL) OR
 (schema_version=2 AND telemetry IS NOT NULL AND jsonb_typeof(telemetry)='object' AND octet_length(telemetry::text)<=4096) OR
 (schema_version IN (3,4) AND telemetry IS NOT NULL AND jsonb_typeof(telemetry)='object' AND octet_length(telemetry::text)<=8192)
);
CREATE INDEX raw_receptions_device_created ON core.raw_receptions(device_id,created_at DESC,id DESC);
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'preserve device observations; use a forward migration'; END $$;
-- +goose StatementEnd
