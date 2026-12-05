-- +goose Up
ALTER TABLE core.cold_generations ADD COLUMN validation jsonb;
ALTER TABLE core.cold_generations ADD CONSTRAINT cold_validation_object CHECK (validation IS NULL OR (reason='invalid' AND jsonb_typeof(validation)='object'));
-- +goose Down
ALTER TABLE core.cold_generations DROP COLUMN validation;
