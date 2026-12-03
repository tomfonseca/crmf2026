-- +goose Up
-- A narrowly bound assisted admission, NOT the DEV invitation delivery queue.
CREATE TABLE auth.first_network_admin_admissions (
 tenant_id uuid PRIMARY KEY REFERENCES core.tenants(id),
 user_id uuid NOT NULL UNIQUE REFERENCES auth.users(id),
 proof_hash bytea NOT NULL UNIQUE CHECK (octet_length(proof_hash)=32),
 revision integer NOT NULL DEFAULT 1 CHECK (revision>0),
 issued_at timestamptz NOT NULL,
 expires_at timestamptz NOT NULL,
 consumed_at timestamptz,
 CHECK (expires_at>issued_at AND expires_at<=issued_at+interval '72 hours')
);
REVOKE ALL ON auth.first_network_admin_admissions FROM PUBLIC, crmf_core, crmf_auth;
GRANT SELECT, INSERT ON auth.first_network_admin_admissions TO crmf_auth;
GRANT UPDATE (proof_hash,revision,issued_at,expires_at,consumed_at)
 ON auth.first_network_admin_admissions TO crmf_auth;

-- +goose StatementBegin
CREATE FUNCTION auth.preserve_first_admin_binding() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 IF NEW.tenant_id IS DISTINCT FROM OLD.tenant_id OR NEW.user_id IS DISTINCT FROM OLD.user_id
    OR OLD.consumed_at IS NOT NULL THEN
  RAISE EXCEPTION 'first administrator admission binding is immutable';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER first_admin_binding BEFORE UPDATE ON auth.first_network_admin_admissions
 FOR EACH ROW EXECUTE FUNCTION auth.preserve_first_admin_binding();
REVOKE ALL ON FUNCTION auth.preserve_first_admin_binding() FROM PUBLIC;

CREATE FUNCTION core.first_admin_tenant_ready(network uuid) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog AS $$
 SELECT EXISTS(SELECT 1 FROM core.tenants t JOIN core.tenant_provisioning p ON p.tenant_id=t.id
 WHERE t.id=network AND t.status IN ('trial','active') AND t.schema_version>0
 AND p.state='ready' AND p.secret_version<>'')
$$;
REVOKE ALL ON FUNCTION core.first_admin_tenant_ready(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION core.first_admin_tenant_ready(uuid) TO crmf_auth;

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 RAISE EXCEPTION 'first_network_admin is irreversible; deploy a forward migration';
END $$;
-- +goose StatementEnd
