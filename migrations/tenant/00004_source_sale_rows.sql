-- +goose Up
CREATE TABLE source_sale_rows (
 store_id uuid NOT NULL,
 movement_id bigint NOT NULL,
 source_filial integer NOT NULL,
 cells jsonb NOT NULL CHECK (jsonb_typeof(cells)='array' AND jsonb_array_length(cells)=12
  AND NOT jsonb_path_exists(cells, '$[*] ? (@.type() != "string" && @.type() != "null")')),
 version_hash text NOT NULL CHECK (version_hash ~ '^[0-9a-f]{64}$'),
 business_date date,
 first_batch_id uuid NOT NULL,
 last_batch_id uuid NOT NULL,
 first_seen_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 PRIMARY KEY(store_id,movement_id)
);
CREATE INDEX source_sale_rows_store_date_idx ON source_sale_rows(store_id,business_date);

CREATE TABLE source_sale_row_changes (
 id bigserial PRIMARY KEY,
 store_id uuid NOT NULL,
 movement_id bigint NOT NULL,
 old_hash text CHECK (old_hash ~ '^[0-9a-f]{64}$'),
 new_hash text NOT NULL CHECK (new_hash ~ '^[0-9a-f]{64}$'),
 batch_id uuid NOT NULL,
 changed_at timestamptz NOT NULL DEFAULT statement_timestamp()
);
REVOKE UPDATE,DELETE,TRUNCATE ON source_sale_row_changes FROM PUBLIC;
-- Existing tenants may grant DML through the migrator's default privileges.
-- +goose StatementBegin
DO $$
DECLARE app_role text;
BEGIN
 FOR app_role IN
  SELECT DISTINCT r.rolname FROM pg_class c
  CROSS JOIN LATERAL aclexplode(c.relacl) a
  JOIN pg_roles r ON r.oid=a.grantee
  WHERE c.oid='source_sale_row_changes'::regclass AND a.grantee<>c.relowner
 LOOP
  EXECUTE format('REVOKE UPDATE,DELETE,TRUNCATE ON source_sale_row_changes FROM %I',app_role);
 END LOOP;
END $$;
-- +goose StatementEnd
-- Defense in depth against a later blanket grant. The application is not owner.
-- +goose StatementBegin
CREATE FUNCTION guard_source_sale_row_changes() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 RAISE EXCEPTION 'source sale row changes are append-only';
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION guard_source_sale_row_changes() FROM PUBLIC;
CREATE TRIGGER source_sale_row_changes_append_only
 BEFORE UPDATE OR DELETE OR TRUNCATE ON source_sale_row_changes
 FOR EACH STATEMENT EXECUTE FUNCTION guard_source_sale_row_changes();

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 RAISE EXCEPTION 'source sale rows are irreversible; deploy a forward migration';
END $$;
-- +goose StatementEnd
