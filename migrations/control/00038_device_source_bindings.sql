-- +goose Up
-- Serialize the backfill with enrollment writers until the new guard is live.
LOCK TABLE core.device_enrollments IN SHARE ROW EXCLUSIVE MODE;
CREATE TABLE core.device_source_bindings (
 tenant_id uuid NOT NULL,
 source_store integer NOT NULL CHECK(source_store>0),
 store_id uuid NOT NULL,
 created_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 PRIMARY KEY(tenant_id,source_store),
 FOREIGN KEY(tenant_id,store_id) REFERENCES core.stores(tenant_id,id)
);
REVOKE ALL ON core.device_source_bindings FROM PUBLIC;
GRANT SELECT,INSERT ON core.device_source_bindings TO crmf_core;
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM core.device_enrollments WHERE source_store IS NOT NULL
           GROUP BY tenant_id,source_store HAVING count(DISTINCT store_id)>1) THEN
  RAISE EXCEPTION 'conflicting device source bindings: one ERP branch belongs to multiple stores in the same tenant';
 END IF;
END $$;
-- +goose StatementEnd
INSERT INTO core.device_source_bindings(tenant_id,source_store,store_id,created_at)
 SELECT tenant_id,source_store,store_id,min(created_at)
 FROM core.device_enrollments WHERE source_store IS NOT NULL
 GROUP BY tenant_id,source_store,store_id;

-- A branch belongs to a store forever, not to one particular installation.
-- +goose StatementBegin
CREATE FUNCTION core.require_device_source_binding() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.source_store IS NOT NULL THEN
  INSERT INTO core.device_source_bindings(tenant_id,source_store,store_id)
   VALUES(NEW.tenant_id,NEW.source_store,NEW.store_id)
   ON CONFLICT(tenant_id,source_store) DO NOTHING;
  IF NOT EXISTS(SELECT 1 FROM core.device_source_bindings
                WHERE tenant_id=NEW.tenant_id AND source_store=NEW.source_store AND store_id=NEW.store_id) THEN
   RAISE EXCEPTION 'ERP branch already belongs to another store in this tenant'
    USING ERRCODE='23514', CONSTRAINT='device_source_binding_store_match';
  END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.require_device_source_binding() FROM PUBLIC;
CREATE TRIGGER require_device_source_binding BEFORE INSERT ON core.device_enrollments FOR EACH ROW EXECUTE FUNCTION core.require_device_source_binding();
-- Keep 00033's enrollment UPDATE guard; the permanent registry cannot be edited
-- or erased, even after all corresponding enrollments have gone away.
-- +goose StatementBegin
CREATE FUNCTION core.preserve_device_source_registry() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 RAISE EXCEPTION 'preserve original device source bindings' USING ERRCODE='23514';
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.preserve_device_source_registry() FROM PUBLIC;
CREATE TRIGGER preserve_device_source_registry BEFORE UPDATE OR DELETE ON core.device_source_bindings FOR EACH ROW EXECUTE FUNCTION core.preserve_device_source_registry();
CREATE INDEX device_source_binding_history ON core.device_enrollments(tenant_id,source_store) WHERE source_store IS NOT NULL;
DROP INDEX core.device_source_binding_unique;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'preserve original device source bindings; deploy a forward migration'; END $$;
-- +goose StatementEnd
