-- crmf-pilot-bootstrap-v1:11111111-1111-4111-8111-111111111111
-- SYNTHETIC TEST ONLY. Never install this fixture on the VPS.
CREATE ROLE crmf_migrator LOGIN CREATEROLE PASSWORD 'synthetic_fixture_migrator_only';
CREATE ROLE crmf_core LOGIN NOINHERIT PASSWORD 'synthetic_fixture_core_only';
CREATE ROLE crmf_auth LOGIN NOINHERIT PASSWORD 'synthetic_fixture_auth_only';
CREATE ROLE crmf_platform_reader LOGIN NOINHERIT PASSWORD 'synthetic_fixture_reader_only';
CREATE ROLE crmf_platform_writer LOGIN NOINHERIT PASSWORD 'synthetic_fixture_writer_only';
CREATE DATABASE crmf_control OWNER crmf_migrator;
CREATE DATABASE crmf_analytics OWNER crmf_migrator;
REVOKE ALL ON DATABASE crmf_control,crmf_analytics FROM PUBLIC;
GRANT CONNECT ON DATABASE crmf_control TO crmf_core,crmf_auth;
GRANT CONNECT ON DATABASE crmf_analytics TO crmf_platform_reader,crmf_platform_writer;
\connect crmf_control
CREATE TABLE public.synthetic_probe(value text);
INSERT INTO public.synthetic_probe VALUES ('isolated synthetic proof');
GRANT USAGE ON SCHEMA public TO crmf_auth;
GRANT SELECT ON public.synthetic_probe TO crmf_auth;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
\connect crmf_analytics
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
