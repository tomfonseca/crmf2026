-- +goose Up
ALTER TABLE core.device_challenges ADD COLUMN purpose text NOT NULL DEFAULT 'session'
 CHECK(purpose IN ('session','pair_state'));
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION core.preserve_device_challenge() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF (NEW.id,NEW.device_id,NEW.nonce_hash,NEW.issued_at,NEW.expires_at,NEW.purpose)
  IS DISTINCT FROM (OLD.id,OLD.device_id,OLD.nonce_hash,OLD.issued_at,OLD.expires_at,OLD.purpose)
  OR (OLD.consumed_at IS NOT NULL AND NEW.consumed_at IS DISTINCT FROM OLD.consumed_at) THEN
  RAISE EXCEPTION 'device challenge binding is immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.preserve_device_challenge() FROM PUBLIC;
-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'device challenge purpose is irreversible; deploy a forward migration'; END $$;
-- +goose StatementEnd
