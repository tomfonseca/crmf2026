-- +goose Up
-- Bounded per-store keyset pages, including retained revoked registrations.
CREATE INDEX devices_store_id_page_idx ON core.devices(store_id,id);
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'store devices index is irreversible; deploy a forward migration'; END $$;
-- +goose StatementEnd
