"""Validate resolved `docker compose config --format json` via stdin.

Structural gate only: does NOT inspect secrets, certify images, readiness or
capacity. Never print submitted environment values (even on validation errors).
"""
import argparse
import json
import re
import sys
import uuid
from urllib.parse import parse_qsl, urlsplit


class InvalidPilot(ValueError):
    pass


def require(condition, message):
    if not condition:
        raise InvalidPilot(message)


def validate(config, runtime=False, control=False):
    require(config.get('name') == 'crmf-pilot', 'wrong isolated project')
    services = config.get('services', {})
    require(set(services) == {'postgres', 'api', 'migrate', 'operator-root', 'admin'}, 'unexpected service set')
    for name, service in services.items():
        require(re.fullmatch(r'(?:[a-zA-Z0-9./:_-]+@)?sha256:[0-9a-f]{64}', service.get('image', '')) is not None, 'unpinned image')
        require(not any(service.get(k) for k in ('ports', 'build', 'privileged', 'network_mode', 'pid', 'ipc', 'devices')), 'unsafe host/service access')
        require(service.get('read_only') is True and service.get('cap_drop') == ['ALL'], 'missing runtime isolation')
        require('no-new-privileges:true' in service.get('security_opt', []), 'missing no-new-privileges')
        require(0 < float(service.get('cpus', 0)) <= .75 and 0 < int(service.get('pids_limit', 0)) <= 96, 'unbounded process budget')
        cap = {'postgres': 512, 'api': 384, 'admin': 192}.get(name, 256) * 1024**2
        require(0 < int(service.get('mem_limit', 0)) <= cap, 'unbounded memory budget')
        require(service.get('cap_add', []) == (['CHOWN'] if name == 'operator-root' else []), 'unexpected capability')
        require(service.get('user') == ('999:999' if name == 'postgres' else '0:0' if name == 'operator-root' else '65532:65532'), 'wrong runtime identity')
        if name != 'postgres':
            require(service.get('tmpfs') == ['/tmp:size=16m,mode=1777'], 'invalid runtime tmpfs')
        # Compose JSON omits zero-valued soft/hard fields, retaining core: {}.
        core = service.get('ulimits', {}).get('core')
        require(isinstance(core, dict) and set(core) <= {'soft', 'hard'} and core.get('soft', 0) == 0 and core.get('hard', 0) == 0, 'core dumps must be disabled')
        if name not in ('api', 'postgres'):
            require(service.get('profiles') == ['operator'] and service.get('restart') == 'no', 'operator must be explicit and one-shot')
        for key, value in service.get('environment', {}).items():
            require(key not in {'PGPASSWORD', 'POSTGRES_PASSWORD', 'AUTH_KEY_FILE', 'AUTH_KEYVAULT_SECRET_URL', 'BLOB_CONNECTION_STRING'} and not key.endswith(('_PASSWORD', '_TOKEN')), 'forbidden environment secret/source')
            if key.endswith('_DATABASE_URL'):
                parsed = urlsplit(value)
                require(parsed.scheme == 'postgres' and parsed.hostname == 'postgres' and parsed.port == 5432 and parsed.password is None, 'unsafe database connection')
                if name != 'api':
                    require(not any(k.startswith('pool_') for k, _ in parse_qsl(parsed.query)), 'pool-only parameter in SQL operator URL')
                require(parsed.username in ({'crmf_core', 'crmf_auth', 'crmf_platform_reader'} if name == 'api' else {'crmf_auth'} if name == 'admin' else {'crmf_migrator'}), 'wrong database capability')
        for mount in service.get('volumes', []):
            require(mount.get('type') == 'bind' and mount.get('bind', {}).get('create_host_path') is False, 'implicit/adopted host mount')
            source = mount.get('source', '')
            require(source.startswith('/') and '..' not in source.split('/'), 'host path must be explicit Linux absolute')
        require(service.get('logging', {}).get('options') == {'max-file': '3', 'max-size': '5m'}, 'unbounded logs')
    allowed_mounts = {
        'postgres': {'/var/lib/postgresql/data', '/run/secrets/postgres-admin-password', '/run/secrets/postgres-init.sql'},
        'api': {'/run/secrets/api.pgpass', '/run/secrets/auth-key.json', '/run/secrets/tenant-credentials.json'},
        'migrate': {'/run/secrets/operator.pgpass'},
        'operator-root': {'/run/secrets/root-operator.pgpass', '/custody'},
        'admin': {'/run/secrets/admin.pgpass'},
    }
    if control:
        allowed_mounts['api'].remove('/run/secrets/tenant-credentials.json')
    for name, service in services.items():
        mounts = service.get('volumes', [])
        require(len(mounts) == len(allowed_mounts[name]) and {m['target'] for m in mounts} == allowed_mounts[name], 'wrong service secret/mount scope')
        for mount in mounts:
            writable = (name, mount['target']) in {('postgres', '/var/lib/postgresql/data'), ('operator-root', '/custody')}
            require(bool(mount.get('read_only')) != writable, 'wrong mount write capability')
    require(services['migrate'].get('command') == ['version'], 'implicit migration command')
    require(all(services[n].get('command') == ['help'] for n in ('operator-root', 'admin')), 'implicit privileged action')
    api = services['api']
    require({m['target'] for m in api.get('volumes', [])} == allowed_mounts['api'], 'API global custody exposure')
    require(all(m.get('read_only') is True for m in api['volumes']), 'API writable secret mount')
    env = api['environment']
    require(env.get('APP_ENV') == 'production' and env.get('RUNTIME_PROFILE') == ('pilot-control' if control else 'pilot-dash') and env.get('AUTH_ENABLED') == 'true', 'wrong production profile')
    require(env.get('DASH_CREDENTIALS_FILE') == ('' if control else '/run/secrets/tenant-credentials.json'), 'wrong dashboard capability')
    require(not any(k.startswith(('PROVISION_', 'TENANT_VPS_')) for k in env), 'API privileged custody environment')
    require(env.get('AUTH_TRUSTED_PROXIES') == '10.224.58.2/32', 'overbroad trusted proxy')
    require(env.get('AUTH_TENANT_ORIGIN') == 'https://dash.crmfarma.app.br' and env.get('AUTH_PLATFORM_ORIGIN') == 'https://qg.crmfarma.app.br', 'wrong public origins')
    require(api.get('healthcheck', {}).get('test') == ['CMD', '/server', 'check-ready'], 'untruthful API healthcheck')
    for name, subnet in [('database', '10.224.57.0/28'), ('ingress', '10.224.58.0/28')]:
        network = config.get('networks', {}).get(name, {})
        require(network.get('internal') is True and not network.get('external'), 'network not private')
        require(network.get('ipam', {}).get('config') == [{'subnet': subnet}], 'unreviewed network range')
    require(set(services['postgres'].get('networks', {})) == {'database'}, 'PostgreSQL exposed to ingress')
    require(set(api.get('networks', {})) == {'database', 'ingress'}, 'wrong API network set')
    for name in ('migrate', 'operator-root', 'admin'):
        require(set(services[name].get('networks', {})) == {'database'}, 'operator exposed to ingress')
    if runtime:
        version = env.get('AUTH_KEY_VERSION', '')
        require(str(uuid.UUID(version)) == version and int(uuid.UUID(version)) != 0, 'missing native key version')
        require(re.fullmatch('[0-9a-f]{64}', env.get('AUTH_KEY_SHA256', '')) is not None, 'missing native key digest')


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--runtime', action='store_true')
    parser.add_argument('--control', action='store_true', help='Explicit pre-tenant control-only overlay')
    args = parser.parse_args()
    try:
        validate(json.load(sys.stdin), runtime=args.runtime, control=args.control)
    except (InvalidPilot, ValueError, TypeError, KeyError):
        print('Pilot Compose rejected; inspect structure without logging credentials.', file=sys.stderr)
        return 1
    print('Pilot Compose constraints OK (structure only; no readiness/capacity certification).')
    return 0


if __name__ == '__main__':
    raise SystemExit(main())
