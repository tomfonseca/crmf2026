-- +goose Up
-- A network is an organizational scope, not necessarily a fiscal establishment.
-- Preserve legacy network documents and immutable request snapshots.
ALTER TABLE core.tenants ALTER COLUMN cnpj DROP NOT NULL;
ALTER TABLE core.network_requests ALTER COLUMN cnpj DROP NOT NULL;
-- Do not fabricate documents or rewrite pre-existing stores. This constraint
-- checks every new INSERT/UPDATE while preserving legacy incomplete rows.
ALTER TABLE core.stores ADD CONSTRAINT stores_fiscal_identity_required
 CHECK (cnpj IS NOT NULL AND cnpj ~ '^[A-Z0-9]{12}[0-9]{2}$') NOT VALID;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 RAISE EXCEPTION 'store fiscal identity is forward-only; preserve existing identities';
END $$;
-- +goose StatementEnd
