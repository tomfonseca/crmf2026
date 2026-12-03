-- +goose Up
-- Optional explicit platform assertion; NULL preserves legacy reservations and
-- grants no source authorization. Never derive this ERP key from store.code.
ALTER TABLE core.device_enrollments ADD COLUMN source_store integer CHECK(source_store>0);
-- One historical source-to-store assignment per network. Reassignment requires
-- a separately designed lifecycle; cancellation/revocation do not erase history.
CREATE UNIQUE INDEX device_source_binding_unique ON core.device_enrollments(tenant_id,source_store) WHERE source_store IS NOT NULL;
-- +goose StatementBegin
CREATE FUNCTION core.preserve_device_source_binding() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.source_store IS DISTINCT FROM OLD.source_store THEN
  RAISE EXCEPTION 'preserve original device source binding' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.preserve_device_source_binding() FROM PUBLIC;
CREATE TRIGGER preserve_device_source_binding BEFORE UPDATE ON core.device_enrollments FOR EACH ROW EXECUTE FUNCTION core.preserve_device_source_binding();

-- +goose Down
-- Removing a binding is not a safe rollback.
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'preserve original device source bindings'; END $$;
-- +goose StatementEnd
