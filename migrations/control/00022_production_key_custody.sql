-- +goose Up
-- Metadata only. Key bytes never enter PostgreSQL. Existing environments are not
-- initialized/adopted automatically: the isolated operator must claim a FRESH DB.
CREATE TABLE auth.production_key_custody (
    singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
    key_version uuid NOT NULL CHECK(key_version<>'00000000-0000-0000-0000-000000000000'::uuid),
    key_sha256 text NOT NULL CHECK(key_sha256 ~ '^[0-9a-f]{64}$'),
    created_at timestamptz NOT NULL DEFAULT statement_timestamp()
);
REVOKE ALL ON auth.production_key_custody FROM PUBLIC;
GRANT SELECT ON auth.production_key_custody TO crmf_auth;

-- +goose StatementBegin
CREATE FUNCTION auth.guard_production_key_custody() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
    RAISE EXCEPTION 'production key custody requires explicit recovery/rekey migration' USING ERRCODE='42501';
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER guard_production_key_custody_rows BEFORE UPDATE OR DELETE ON auth.production_key_custody
FOR EACH ROW EXECUTE FUNCTION auth.guard_production_key_custody();
CREATE TRIGGER guard_production_key_custody_truncate BEFORE TRUNCATE ON auth.production_key_custody
FOR EACH STATEMENT EXECUTE FUNCTION auth.guard_production_key_custody();
REVOKE ALL ON FUNCTION auth.guard_production_key_custody() FROM PUBLIC;

-- +goose StatementBegin
CREATE FUNCTION auth.initialize_production_key(p_version uuid,p_digest text) RETURNS void
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
DECLARE
    relation_name text;
    occupied boolean;
BEGIN
    IF current_user<>'crmf_migrator' THEN
        RAISE EXCEPTION 'isolated migration role required' USING ERRCODE='42501';
    END IF;
    -- Same lock as the durable first-admin procedure. It never resets bootstrap.
    PERFORM pg_catalog.pg_advisory_xact_lock(1129467206,1);
    LOCK TABLE auth.production_key_custody IN EXCLUSIVE MODE NOWAIT;
    IF EXISTS(SELECT 1 FROM auth.production_key_custody) THEN
        RAISE EXCEPTION 'recover original production key' USING ERRCODE='23505';
    END IF;
    -- Include ALL current/future auth tables, including durable bootstrap,
    -- anonymous recovery payloads and throttles. Lock against concurrent DML.
    FOR relation_name IN
        SELECT c.relname FROM pg_catalog.pg_class c
        JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
        WHERE n.nspname='auth' AND c.relkind IN ('r','p')
        AND c.relname<>'production_key_custody' ORDER BY c.oid
    LOOP
        EXECUTE pg_catalog.format('LOCK TABLE auth.%I IN SHARE MODE NOWAIT',relation_name);
        EXECUTE pg_catalog.format('SELECT EXISTS(SELECT 1 FROM auth.%I)',relation_name) INTO occupied;
        IF occupied THEN
            RAISE EXCEPTION 'authentication state exists; recover original custody' USING ERRCODE='23514';
        END IF;
    END LOOP;
    INSERT INTO auth.production_key_custody(singleton,key_version,key_sha256) VALUES(true,p_version,p_digest);
    INSERT INTO core.audit_log(action,target,detail)
    VALUES('auth.production_key_initialized',p_version::text,'{"source":"isolated_operator"}'::jsonb);
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION auth.initialize_production_key(uuid,text) FROM PUBLIC,crmf_auth,crmf_core;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'production_key_custody is irreversible; deploy a forward migration'; END $$;
-- +goose StatementEnd
