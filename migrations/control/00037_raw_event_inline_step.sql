-- +goose Up
ALTER TABLE core.raw_reception_events DROP CONSTRAINT raw_reception_events_step_check;
ALTER TABLE core.raw_reception_events ADD CONSTRAINT raw_reception_events_step_check
 CHECK (step IN ('capture_authorization','reserve','upload','complete','inspect','inline'));

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'raw reception event history is irreversible; use a forward migration'; END $$;
-- +goose StatementEnd
