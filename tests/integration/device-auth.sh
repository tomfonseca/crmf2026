#!/usr/bin/env bash
# Disposable PostgreSQL only; no Compose, production/DEV volumes, ERP or secrets.
# Args: compiled Linux test binary, synthetic role/database init, role grants.
set -euo pipefail
[[ $# == 3 ]] || { printf 'usage: device-auth.sh TEST_BINARY INIT_SQL ROLES_SQL\n' >&2; exit 2; }
base=$(mktemp -d /tmp/crmf-device-XXXXXXXX)
cleanup() { pg_ctl -D "$base/data" -m immediate -w -t 10 stop >/dev/null 2>&1 || true; rm -rf "$base"; }
trap cleanup EXIT
mkdir -m 700 "$base/socket"
initdb -D "$base/data" --auth-local=trust --auth-host=reject --no-locale -U postgres >/dev/null
pg_ctl -D "$base/data" -l "$base/server.log" -o "-k $base/socket -p 55432 -c listen_addresses='' -c cluster_name=crmf-device-fixture-v1 -c max_connections=30 -c shared_buffers=32MB -c statement_timeout=20000 -c lock_timeout=5000" -w -t 20 start >/dev/null
export PGHOST="$base/socket" PGPORT=55432 PGUSER=postgres PGDATABASE=postgres CRMF_DEVICE_TEST=1
psql -X -v ON_ERROR_STOP=1 -f "$2" >/dev/null
psql -X -v ON_ERROR_STOP=1 -f "$3" >/dev/null
count=${CRMF_DEVICE_TEST_COUNT:-1}
[[ "$count" =~ ^([1-9]|1[0-9]|20)$ ]] || { printf 'invalid fixture repetition count\n' >&2; exit 2; }
"$1" -test.v -test.count="$count" -test.timeout=5m
