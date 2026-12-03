"""Structural production Compose checks; no containers or production secrets."""
import copy
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

from scripts.check_pilot_compose import InvalidPilot, validate

ROOT = Path(__file__).resolve().parents[1]


class PilotComposeTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        if not shutil.which('docker'):
            raise unittest.SkipTest('Docker Compose CLI is required; no daemon/containers needed')
        env = dict(os.environ)
        for key in ('CRMF_PGROOT', 'CRMF_PG_ADMIN_FILE', 'CRMF_PG_INIT_FILE',
                    'CRMF_API_PGPASS_FILE', 'CRMF_AUTH_PROJECTION_FILE',
                    'CRMF_TENANT_PROJECTION_FILE', 'CRMF_OPERATOR_PGPASS_FILE',
                    'CRMF_ROOT_OPERATOR_PGPASS_FILE', 'CRMF_CUSTODY_ROOT', 'CRMF_ADMIN_PGPASS_FILE'):
            env[key] = '/fixture/' + key.lower()
        env.update(CRMF_API_IMAGE='crmf-api@sha256:' + 'a'*64,
                   CRMF_PG_IMAGE='crmf-pg@sha256:' + 'b'*64,
                   CRMF_DB_NAMESPACE='11111111-1111-4111-8111-111111111111',
                   AUTH_KEY_VERSION='22222222-2222-4222-8222-222222222222',
                   AUTH_KEY_SHA256='c'*64, TENANT_VPS_CUSTODY_DIR='', TENANT_VPS_CUSTODY_ID='')
        with tempfile.TemporaryDirectory() as temporary:
            empty = Path(temporary) / 'empty.env'
            empty.write_text('', encoding='utf-8')
            cls.environment = env
            result = subprocess.run(['docker', 'compose', '--env-file', str(empty),
                '-f', str(ROOT/'deploy/vps/compose.pilot.yaml'), '--profile', 'operator',
                'config', '--no-path-resolution', '--format', 'json'], cwd=ROOT,
                env=env, capture_output=True, check=False)
        if result.returncode:
            raise AssertionError('Pilot Compose failed to resolve synthetic configuration')
        cls.config = json.loads(result.stdout)

    def test_real_compose_definition_is_private_and_bounded(self):
        validate(self.config, runtime=True)

    def test_explicit_control_overlay_has_no_tenant_projection(self):
        result = subprocess.run(['docker', 'compose', '--env-file', os.devnull,
            '-f', str(ROOT/'deploy/vps/compose.pilot.yaml'),
            '-f', str(ROOT/'deploy/vps/compose.control.yaml'), '--profile', 'operator',
            'config', '--no-path-resolution', '--format', 'json'],
            cwd=ROOT, env=self.environment, capture_output=True, check=False)
        self.assertEqual(result.returncode, 0, 'control overlay resolution failed')
        control = json.loads(result.stdout)
        validate(control, runtime=True, control=True)
        with self.assertRaises(InvalidPilot):
            validate(control, runtime=True)
        with self.assertRaises(InvalidPilot):
            validate(self.config, runtime=True, control=True)
        control['services']['api']['environment']['DASH_CREDENTIALS_FILE'] = '/forbidden'
        with self.assertRaises(InvalidPilot):
            validate(control, runtime=True, control=True)

    def test_rejects_weakened_boundaries(self):
        mutations = [
            lambda c: c['services']['postgres'].update(ports=['5432:5432']),
            lambda c: c['services']['api'].update(user='0:0'),
            lambda c: c['services']['api'].update(privileged=True),
            lambda c: c['services']['api'].update(image='crmf-api:latest'),
            lambda c: c['services']['api']['environment'].update(PGPASSWORD='never-echo-secret'),
            lambda c: c['services']['api']['environment'].update(PROVISION_CONTROL_DATABASE_URL='postgres://crmf_migrator@postgres:5432/crmf_control'),
            lambda c: c['services']['api']['environment'].update(CONTROL_DATABASE_URL='postgres://crmf_core:never-echo-secret@postgres:5432/crmf_control'),
            lambda c: c['services']['api']['environment'].update(AUTH_TRUSTED_PROXIES='0.0.0.0/0'),
            lambda c: c['services']['api']['volumes'][0].update(read_only=False),
            lambda c: c['services']['api']['volumes'][0].update(target='/custody'),
            lambda c: c['services']['migrate'].update(profiles=[]),
            lambda c: c['services']['migrate'].update(command=['migrate', '--scope', 'control']),
            lambda c: c['services']['migrate']['volumes'][0].update(target='/custody'),
            lambda c: c['services']['postgres']['networks'].update(ingress={}),
            lambda c: c['networks']['database'].update(internal=False),
            lambda c: c['services']['api'].update(mem_limit=2**30),
            lambda c: c['services']['migrate'].update(tmpfs=['/tmp:size=16m', 'mode=1777']),
            lambda c: c['services']['api'].update(ulimits={}),
            lambda c: c['services']['migrate']['environment'].update(CONTROL_DATABASE_URL='postgres://crmf_migrator@postgres:5432/crmf_control?pool_max_conns=2'),
        ]
        for mutation in mutations:
            config = copy.deepcopy(self.config)
            mutation(config)
            with self.assertRaises(InvalidPilot) as error:
                validate(config, runtime=True)
            self.assertNotIn('never-echo', str(error.exception))

    def test_staging_pins_are_not_runtime_readiness(self):
        config = copy.deepcopy(self.config)
        config['services']['api']['environment']['AUTH_KEY_VERSION'] = ''
        validate(config)
        with self.assertRaises(ValueError):
            validate(config, runtime=True)

    def test_postgres_image_never_expands_password_into_environment(self):
        start = (ROOT/'deploy/vps/postgres/start.sh').read_text(encoding='utf-8')
        hba = (ROOT/'deploy/vps/postgres/pg_hba.conf').read_text(encoding='utf-8')
        settings = (ROOT/'deploy/vps/postgres/postgresql.conf').read_text(encoding='utf-8')
        self.assertIn('--pwfile=/run/secrets/postgres-admin-password', start)
        self.assertNotIn('export POSTGRES_PASSWORD', start)
        self.assertIn('.crmf-prepared', start)
        self.assertIn('.crmf-ready', start)
        self.assertIn('PGDATA=$PGROOT/cluster', start)
        self.assertIn('host all postgres all reject', hba)
        self.assertIn('scram-sha-256', hba)
        for line in ('fsync = on', 'synchronous_commit = on', 'full_page_writes = on', 'max_connections = 32'):
            self.assertIn(line, settings)


if __name__ == '__main__':
    unittest.main()
