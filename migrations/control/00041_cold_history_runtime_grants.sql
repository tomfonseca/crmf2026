-- +goose Up
-- 00040 created the durable queue without runtime ACLs. Keep that migration
-- immutable and repair both existing and fresh installations forward-only.
REVOKE ALL ON core.cold_generations,core.cold_parts,
 core.cold_reception_events,core.cold_reception_attempts FROM PUBLIC;
GRANT SELECT,INSERT,UPDATE ON core.cold_generations,core.cold_reception_attempts TO crmf_core;
GRANT SELECT,INSERT ON core.cold_parts,core.cold_reception_events TO crmf_core;
REVOKE ALL ON SEQUENCE core.cold_reception_events_id_seq FROM PUBLIC;
GRANT USAGE,SELECT ON SEQUENCE core.cold_reception_events_id_seq TO crmf_core;
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'cold runtime grants are forward-only'; END $$;
-- +goose StatementEnd
