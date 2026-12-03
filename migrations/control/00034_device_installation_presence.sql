-- +goose Up
-- Updater presence is NOT agent health. Receipts are immutable and retained so
-- an unknown POST outcome can be reconciled without replay, even after restart.
CREATE TABLE core.device_installations (
 device_id uuid PRIMARY KEY REFERENCES core.devices(id),
 installation_id uuid NOT NULL CHECK(installation_id<>'00000000-0000-0000-0000-000000000000'::uuid),
 observation_id uuid NOT NULL,
 sequence bigint NOT NULL CHECK(sequence>0 AND sequence<9007199254740992),
 revision bigint NOT NULL CHECK(revision>=0 AND revision<9007199254740992),
 stage text NOT NULL CHECK(stage IN ('awaiting_database','database_verified','agent_registered','complete')),
 state text NOT NULL CHECK(state IN ('installing','interrupted','complete')),
 updater_version text NOT NULL CHECK(length(updater_version) BETWEEN 1 AND 17),
 inventory jsonb NOT NULL CHECK(jsonb_typeof(inventory)='object' AND octet_length(inventory::text)<=8192),
 received_at timestamptz NOT NULL,
 minute_start timestamptz NOT NULL,
 samples_in_minute integer NOT NULL CHECK(samples_in_minute BETWEEN 1 AND 12),
 CHECK((stage='complete')=(state='complete'))
);
CREATE TABLE core.device_installation_receipts (
 device_id uuid NOT NULL REFERENCES core.devices(id),
 observation_id uuid NOT NULL CHECK(observation_id<>'00000000-0000-0000-0000-000000000000'::uuid),
 installation_id uuid NOT NULL,
 sequence bigint NOT NULL CHECK(sequence>0 AND sequence<9007199254740992),
 heartbeat_sha256 text NOT NULL CHECK(heartbeat_sha256 ~ '^[a-f0-9]{64}$'),
 received_at timestamptz NOT NULL,
 receipt jsonb NOT NULL CHECK(jsonb_typeof(receipt)='object' AND octet_length(receipt::text)<=4096),
 PRIMARY KEY(device_id,observation_id),
 UNIQUE(device_id,installation_id,sequence)
);
REVOKE ALL ON core.device_installations,core.device_installation_receipts FROM PUBLIC;
GRANT SELECT,INSERT,UPDATE ON core.device_installations TO crmf_core;
GRANT SELECT,INSERT ON core.device_installation_receipts TO crmf_core;
-- No receipt UPDATE/DELETE grant, pruning job or retention-based negative proof.

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'installation receipts require a preserving forward migration'; END $$;
-- +goose StatementEnd
