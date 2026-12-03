#!/usr/bin/env bash
# Run as UID999 in an owned, network-disabled disposable container. Root and
# UID65532 stages are invoked separately by the host runner, never via su/setuid.
set -euo pipefail
[[ $# == 2 && $(id -u) == 999 ]] || exit 2
base=/tmp/crmf-key-fixture
[[ ! -e "$base" ]] || exit 2
mkdir -m 711 "$base"
mkdir -m 777 "$base/socket"
cleanup() { pg_ctl -D "$base/data" -m immediate -w -t 10 stop >/dev/null 2>&1 || true; }
trap cleanup EXIT TERM INT
initdb -D "$base/data" --auth-local=trust --auth-host=reject --no-locale -U postgres >/dev/null
pg_ctl -D "$base/data" -l "$base/server.log" -o "-k $base/socket -p 55432 -c listen_addresses='' -c cluster_name=crmf-device-key-fixture -c max_connections=20 -c shared_buffers=32MB -c statement_timeout=20000 -c lock_timeout=5000" -w -t 20 start >/dev/null
export PGHOST="$base/socket" PGPORT=55432 PGUSER=postgres PGDATABASE=postgres
psql -X -v ON_ERROR_STOP=1 -f "$1" >/dev/null
psql -X -v ON_ERROR_STOP=1 -f "$2" >/dev/null
touch /tmp/crmf-key-ready
while [[ ! -e /tmp/crmf-key-stop ]]; do sleep 1; done
