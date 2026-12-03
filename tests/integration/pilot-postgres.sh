#!/usr/bin/env bash
set -euo pipefail
# Opt-in Docker integration; never targets an existing database/volume.
cd "$(dirname "$0")/../.."
mkdir -p .tools
bind_root=$(pwd -P)
if pwd -W >/dev/null 2>&1; then bind_root=$(pwd -W); fi
id=$(python -c 'import uuid;print(uuid.uuid4().hex)')
volume="crmf-pilot-pg-fixture-$id"
network="crmf-pilot-pg-net-$id"
container="crmf-pilot-pg-$id"
image=${CRMF_PILOT_PG_TEST_IMAGE:?Specify an explicitly built local fixture image}
cleanup() {
  if [ "$(docker inspect --format '{{index .Config.Labels "crmf.fixture"}}' "$container" 2>/dev/null)" = "$id" ]; then docker rm -fv "$container" >/dev/null; fi
  if [ "$(docker network inspect --format '{{index .Labels "crmf.fixture"}}' "$network" 2>/dev/null)" = "$id" ]; then docker network rm "$network" >/dev/null; fi
  if [ "$(docker volume inspect --format '{{index .Labels "crmf.fixture"}}' "$volume" 2>/dev/null)" = "$id" ]; then docker volume rm "$volume" >/dev/null; fi
}
trap cleanup EXIT
docker volume inspect "$volume" >/dev/null 2>&1 && exit 1
docker volume create --label "crmf.fixture=$id" "$volume" >/dev/null
docker network create --internal --subnet 10.224.57.0/28 --label "crmf.fixture=$id" "$network" >/dev/null
MSYS_NO_PATHCONV=1 docker run --rm --network none --read-only --cap-drop ALL --cap-add CHOWN --security-opt no-new-privileges:true --user 0:0 --mount "type=volume,source=$volume,target=/fixture" --mount "type=bind,source=$bind_root/tests/integration/fixtures/pilot-postgres.sql,target=/init-fixture.sql,readonly" --entrypoint /bin/sh "$image" -ec '
 umask 077
 mkdir -m 700 /fixture/pgroot /fixture/partial /fixture/partial/cluster /fixture/orphan /fixture/secrets
 for dir in pgroot partial orphan; do
  printf "crmf-pilot-postgres-v1:11111111-1111-4111-8111-111111111111\n" > /fixture/$dir/.crmf-prepared
  chmod 400 /fixture/$dir/.crmf-prepared
  chown 999:999 /fixture/$dir/.crmf-prepared
 done
 printf "crmf-pilot-postgres-v1:11111111-1111-4111-8111-111111111111\n" > /fixture/orphan/.crmf-ready
 chmod 400 /fixture/orphan/.crmf-ready
 chown 999:999 /fixture/orphan/.crmf-ready
 cp /init-fixture.sql /fixture/secrets/init.sql
 printf "synthetic_fixture_postgres_only\n" > /fixture/secrets/admin
 printf "10.224.57.2:5432:crmf_control:crmf_auth:synthetic_fixture_auth_only\n" > /fixture/secrets/api.pgpass
 chmod 400 /fixture/secrets/*
 chown 999:999 /fixture/secrets/admin /fixture/secrets/init.sql
 chown 65532:65532 /fixture/secrets/api.pgpass
 chown 999:999 /fixture/partial/cluster /fixture/partial /fixture/pgroot /fixture/orphan
'
root=$(docker volume inspect --format '{{.Mountpoint}}' "$volume")
start_args=(--network "$network" --ip 10.224.57.2 --read-only --cap-drop ALL --security-opt no-new-privileges:true --user 999:999 --memory 512m --pids-limit 96 --cpus .75 --tmpfs /run/postgresql:uid=999,gid=999,mode=0700,size=8m --tmpfs /tmp:uid=999,gid=999,mode=0700,size=16m --env CRMF_DB_NAMESPACE=11111111-1111-4111-8111-111111111111 --mount "type=bind,source=$root/secrets/admin,target=/run/secrets/postgres-admin-password,readonly" --mount "type=bind,source=$root/secrets/init.sql,target=/run/secrets/postgres-init.sql,readonly")
MSYS_NO_PATHCONV=1 docker run -d --name "$container" --label "crmf.fixture=$id" "${start_args[@]}" --mount "type=bind,source=$root/pgroot,target=/var/lib/postgresql/data" "$image" >/dev/null
ready() { for attempt in $(seq 1 30); do if MSYS_NO_PATHCONV=1 docker exec "$container" /bin/sh /opt/crmf/postgres/ready.sh >/dev/null 2>&1; then return; fi; if [ "$(docker inspect --format '{{.State.Status}}' "$container")" = exited ]; then break; fi; sleep 1; done; echo 'Private PostgreSQL not ready'; docker logs "$container"; exit 1; }
ready
client() {
 MSYS_NO_PATHCONV=1 docker run --rm --network "$network" --ip 10.224.57.3 --read-only --cap-drop ALL --security-opt no-new-privileges:true --user 65532:65532 --env PGPASSFILE=/run/secrets/api.pgpass --mount "type=bind,source=$root/secrets/api.pgpass,target=/run/secrets/api.pgpass,readonly" --entrypoint psql "$image" -X --no-password --host=10.224.57.2 --username=crmf_auth --dbname=crmf_control -At "$@"
}
[ "$(client -c 'SELECT current_user')" = crmf_auth ]
[ "$(client -c 'SELECT datctype FROM pg_database WHERE datname=current_database()')" = C.UTF-8 ]
# Unused upstream root/password-env entrypoint and its vulnerable gosu are absent.
MSYS_NO_PATHCONV=1 docker exec "$container" /bin/sh -ec 'test ! -e /usr/local/bin/gosu; test ! -e /usr/local/bin/docker-entrypoint.sh'
[ "$(client -c 'SELECT value FROM public.synthetic_probe')" = 'isolated synthetic proof' ]
if client -c 'CREATE ROLE forbidden_probe' >/dev/null 2>&1; then echo 'Role isolation failure'; exit 1; fi
# The network superuser is rejected before any password authentication.
if MSYS_NO_PATHCONV=1 docker run --rm --network "$network" --ip 10.224.57.3 --read-only --cap-drop ALL --security-opt no-new-privileges:true --user 65532:65532 --entrypoint psql "$image" -X --no-password --host=10.224.57.2 --username=postgres --dbname=postgres -c 'SELECT 1' > .tools/vps-compose-pg-superuser.log 2>&1; then echo 'Network superuser accepted'; exit 1; fi
grep -q 'pg_hba.conf rejects' .tools/vps-compose-pg-superuser.log
# Restart must preserve the original cluster and NOT rerun CREATE DATABASE SQL.
docker stop -t 30 "$container" >/dev/null
docker start "$container" >/dev/null
ready
[ "$(client -c 'SELECT value FROM public.synthetic_probe')" = 'isolated synthetic proof' ]
# Wrong namespace and incomplete data must fail without adopting/resetting data.
if MSYS_NO_PATHCONV=1 docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges:true --user 999:999 --env CRMF_DB_NAMESPACE=22222222-2222-4222-8222-222222222222 --mount "type=bind,source=$root/pgroot,target=/var/lib/postgresql/data" "$image" >/dev/null 2>&1; then echo 'Foreign namespace adopted'; exit 1; fi
if MSYS_NO_PATHCONV=1 docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges:true --user 999:999 --env CRMF_DB_NAMESPACE=11111111-1111-4111-8111-111111111111 --mount "type=bind,source=$root/partial,target=/var/lib/postgresql/data" "$image" >/dev/null 2>&1; then echo 'Incomplete data adopted'; exit 1; fi
[ "$(client -c 'SELECT value FROM public.synthetic_probe')" = 'isolated synthetic proof' ]
# Losing the cluster must NOT permit a replacement, even with its old marker.
if MSYS_NO_PATHCONV=1 docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges:true --user 999:999 --env CRMF_DB_NAMESPACE=11111111-1111-4111-8111-111111111111 --mount "type=bind,source=$root/orphan,target=/var/lib/postgresql/data" "$image" > .tools/vps-compose-pg-orphan.log 2>&1; then echo 'Lost cluster replaced'; exit 1; fi
grep -q 'at orphan_state' .tools/vps-compose-pg-orphan.log
# docker inspect reports paths/metadata only, not passwords in argv/env.
python - "$container" <<'PY'
import json,subprocess,sys
c=json.loads(subprocess.check_output(['docker','inspect',sys.argv[1]]))[0]
assert c['HostConfig']['PortBindings'] in ({},None)
assert c['HostConfig']['ReadonlyRootfs'] and c['Config']['User']=='999:999'
assert c['HostConfig']['CapDrop']==['ALL']
assert not any(s.startswith(('PGPASSWORD=','POSTGRES_PASSWORD=')) for s in c['Config']['Env'])
PY
printf '%s\n' 'PASS: private SCRAM login/role isolation, no network superuser/ports, read-only nonroot runtime, preserved restart, foreign/incomplete state refused. Synthetic cluster only.'
