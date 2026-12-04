-- +goose Up
CREATE TABLE cold_applied_days (
 store_id uuid NOT NULL,
 business_date date NOT NULL,
 generation uuid NOT NULL,
 device_id uuid NOT NULL,
 applied_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 PRIMARY KEY(store_id,business_date)
);
CREATE TABLE cold_day_archives (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 store_id uuid NOT NULL,
 business_date date NOT NULL,
 replaced_by uuid NOT NULL,
 raw_rows jsonb NOT NULL,
 facts jsonb NOT NULL,
 aggregate jsonb NOT NULL,
 coverage jsonb NOT NULL,
 retained_until timestamptz NOT NULL DEFAULT statement_timestamp()+interval '7 days'
);
CREATE INDEX cold_archives_expiry_idx ON cold_day_archives(retained_until);
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'cold history is forward-only'; END $$;
-- +goose StatementEnd
