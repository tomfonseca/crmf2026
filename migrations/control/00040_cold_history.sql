-- +goose Up
-- Independent durable cold queue; no hot reservation budgets are consumed.
CREATE TABLE core.cold_generations (
 device_id uuid NOT NULL REFERENCES core.devices(id),
 tenant_id uuid NOT NULL REFERENCES core.tenants(id),
 store_id uuid NOT NULL REFERENCES core.stores(id),
 day date NOT NULL,
 generation uuid NOT NULL,
 announcement jsonb NOT NULL,
 state text NOT NULL DEFAULT 'pending' CHECK(state IN ('pending','applied','rejected')),
 reason text CHECK(reason IN ('checksum_mismatch','day_still_hot','superseded','invalid')),
 created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 finished_at timestamptz,
 attempts integer NOT NULL DEFAULT 0,
 next_attempt_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 PRIMARY KEY(device_id,day,generation),
 CHECK ((state='rejected')=(reason IS NOT NULL))
);
CREATE INDEX cold_pending_idx ON core.cold_generations(created_at) WHERE state='pending';
CREATE TABLE core.cold_parts (
 device_id uuid NOT NULL,
 day date NOT NULL,
 generation uuid NOT NULL,
 part integer NOT NULL CHECK(part>0),
 batch_id uuid NOT NULL UNIQUE,
 request_id uuid NOT NULL,
 announcement jsonb NOT NULL,
 PRIMARY KEY(device_id,day,generation,part),
 UNIQUE(device_id,request_id),
 FOREIGN KEY(device_id,day,generation) REFERENCES core.cold_generations(device_id,day,generation)
);
CREATE TABLE core.cold_reception_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 device_id uuid NOT NULL REFERENCES core.devices(id),
 generation uuid NOT NULL,
 outcome text NOT NULL CHECK(outcome IN ('received','conflict','invalid','error','applied','rejected')),
 created_at timestamptz NOT NULL DEFAULT statement_timestamp()
);
CREATE TABLE core.cold_reception_attempts (
 device_id uuid PRIMARY KEY REFERENCES core.devices(id),
 window_start timestamptz NOT NULL,
 attempts integer NOT NULL CHECK(attempts>0)
);
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'cold history is forward-only'; END $$;
-- +goose StatementEnd
