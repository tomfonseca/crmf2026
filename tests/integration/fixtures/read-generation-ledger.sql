-- Synthetic scratch fixture ONLY. Not a production/control/tenant migration.
DO $$ BEGIN
 IF current_database() <> 'crmf_generation_ledger_fixture'
 OR current_setting('cluster_name') <> 'crmf-generation-ledger-fixture-v1'
 OR session_user <> 'postgres' OR current_user <> 'postgres' THEN
  RAISE EXCEPTION 'disposable generation ledger fixture required';
 END IF;
END $$;
CREATE ROLE crmf_generation_lab_runtime LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOINHERIT NOREPLICATION NOBYPASSRLS;
CREATE SCHEMA generation_lab;
REVOKE ALL ON SCHEMA generation_lab FROM PUBLIC;
CREATE TABLE generation_lab.authorities (
 tenant_id uuid NOT NULL, store_id uuid NOT NULL, device_id uuid NOT NULL,
 lock_token boolean NOT NULL DEFAULT false,
 PRIMARY KEY (tenant_id, store_id)
);
CREATE TABLE generation_lab.heads (
 tenant_id uuid NOT NULL, store_id uuid NOT NULL, device_id uuid NOT NULL,
 sequence bigint NOT NULL CHECK (sequence > 0),
 PRIMARY KEY (tenant_id, store_id),
 FOREIGN KEY (tenant_id, store_id) REFERENCES generation_lab.authorities
);
CREATE TABLE generation_lab.records (
 tenant_id uuid NOT NULL, store_id uuid NOT NULL, device_id uuid NOT NULL,
 generation_id uuid NOT NULL, sequence bigint NOT NULL CHECK (sequence > 0),
 digest bytea NOT NULL CHECK (octet_length(digest) = 32),
 PRIMARY KEY (tenant_id, store_id, generation_id),
 UNIQUE (tenant_id, store_id, device_id, sequence),
 FOREIGN KEY (tenant_id, store_id) REFERENCES generation_lab.authorities
);
-- Observable work of a SYNTHETIC consumer, not analytical/business facts.
CREATE TABLE generation_lab.synthetic_effects (
 tenant_id uuid NOT NULL, store_id uuid NOT NULL, value text NOT NULL,
 PRIMARY KEY (tenant_id, store_id)
);
GRANT USAGE ON SCHEMA generation_lab TO crmf_generation_lab_runtime;
GRANT SELECT, UPDATE(lock_token) ON generation_lab.authorities TO crmf_generation_lab_runtime;
GRANT SELECT, INSERT, UPDATE ON generation_lab.heads TO crmf_generation_lab_runtime;
GRANT SELECT, INSERT ON generation_lab.records TO crmf_generation_lab_runtime;
GRANT SELECT, INSERT, UPDATE ON generation_lab.synthetic_effects TO crmf_generation_lab_runtime;
