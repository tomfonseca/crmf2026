-- +goose Up
-- Raw conservation registry only. No processing queue, coverage or deletion permit.
CREATE TABLE core.raw_receptions (
    id uuid PRIMARY KEY,
    tenant_id uuid NOT NULL REFERENCES core.tenants(id),
    store_id uuid NOT NULL,
    device_id uuid NOT NULL REFERENCES core.devices(id),
    request_id uuid NOT NULL,
    announcement jsonb NOT NULL CHECK (jsonb_typeof(announcement)='object' AND octet_length(announcement::text)<=4096),
    size_bytes bigint NOT NULL CHECK(size_bytes BETWEEN 1 AND 4194304),
    sha256 text NOT NULL CHECK(sha256 ~ '^[0-9a-f]{64}$'),
    state text NOT NULL DEFAULT 'reserved' CHECK(state IN ('reserved','uploading','raw_received')),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE(device_id,request_id),
    FOREIGN KEY(tenant_id,store_id) REFERENCES core.stores(tenant_id,id)
);
CREATE INDEX raw_receptions_device_idx ON core.raw_receptions(device_id);
CREATE TABLE core.raw_reception_attempts (
    device_id uuid PRIMARY KEY REFERENCES core.devices(id),
    window_start timestamptz NOT NULL,
    attempts integer NOT NULL CHECK(attempts BETWEEN 1 AND 120)
);
-- +goose StatementBegin
CREATE FUNCTION core.preserve_raw_reception() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
    IF (NEW.id,NEW.tenant_id,NEW.store_id,NEW.device_id,NEW.request_id,NEW.announcement,NEW.size_bytes,NEW.sha256,NEW.created_at)
       IS DISTINCT FROM
       (OLD.id,OLD.tenant_id,OLD.store_id,OLD.device_id,OLD.request_id,OLD.announcement,OLD.size_bytes,OLD.sha256,OLD.created_at)
       OR NOT ((OLD.state='reserved' AND NEW.state='uploading') OR (OLD.state='uploading' AND NEW.state='raw_received')) THEN
        RAISE EXCEPTION 'immutable raw reception or invalid transition';
    END IF;
    RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER preserve_raw_reception BEFORE UPDATE ON core.raw_receptions FOR EACH ROW EXECUTE FUNCTION core.preserve_raw_reception();
GRANT SELECT,INSERT,UPDATE ON core.raw_receptions,core.raw_reception_attempts TO crmf_core;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'raw reception history is irreversible; use a forward migration'; END $$;
-- +goose StatementEnd
