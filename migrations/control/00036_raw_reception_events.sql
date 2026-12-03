-- +goose Up
-- Append-only operational metadata. Never store payloads or credentials here.
CREATE TABLE core.raw_reception_events (
    id bigserial PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    tenant_id uuid NOT NULL,
    store_id uuid NOT NULL,
    device_id uuid NOT NULL,
    request_id uuid NULL,
    reception_id uuid NULL,
    step text NOT NULL CHECK (step IN ('capture_authorization','reserve','upload','complete','inspect')),
    outcome text NOT NULL CHECK (outcome IN ('ok','refused','error')),
    code text NOT NULL CHECK (code ~ '^[a-z0-9_]{1,40}$'),
    duration_ms int NOT NULL CHECK (duration_ms >= 0)
);
CREATE INDEX raw_reception_events_device_idx ON core.raw_reception_events(device_id, occurred_at DESC);
CREATE INDEX raw_reception_events_store_idx ON core.raw_reception_events(tenant_id, store_id, occurred_at DESC);
GRANT SELECT, INSERT ON core.raw_reception_events TO crmf_core;
GRANT USAGE ON SEQUENCE core.raw_reception_events_id_seq TO crmf_core;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'raw reception event history is irreversible; use a forward migration'; END $$;
-- +goose StatementEnd
