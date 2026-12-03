-- Review existing violations before VALIDATE CONSTRAINT (no rows are changed):
-- SELECT id, code, sync_interval_seconds, history_months, modules
-- FROM core.plans
-- WHERE sync_interval_seconds NOT BETWEEN 10 AND 86400
--    OR history_months NOT BETWEEN 1 AND 12
--    OR (sync_interval_seconds <= 30 AND NOT ('realtime' = ANY(modules)));
-- +goose Up
ALTER TABLE core.plans
    ADD CONSTRAINT plans_sync_interval_bounds CHECK (sync_interval_seconds BETWEEN 10 AND 86400) NOT VALID,
    ADD CONSTRAINT plans_history_months_bounds CHECK (history_months BETWEEN 1 AND 12) NOT VALID,
    ADD CONSTRAINT plans_realtime_interval CHECK (sync_interval_seconds > 30 OR 'realtime' = ANY(modules)) NOT VALID;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'plan policy bounds require a preserving forward migration'; END $$;
-- +goose StatementEnd
