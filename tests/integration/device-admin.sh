#!/usr/bin/env bash
# This harness requires a disposable, network-isolated container; never a persistent database.
set -euo pipefail
base=$(mktemp -d /tmp/crmf-device-admin-XXXXXXXX)
cleanup() { pg_ctl -D "$base/data" -m immediate -w -t 10 stop >/dev/null 2>&1 || true; rm -rf "$base"; }
trap cleanup EXIT
mkdir -m 700 "$base/socket"
initdb -D "$base/data" --auth-local=trust --auth-host=trust --no-locale -U postgres >/dev/null
pg_ctl -D "$base/data" -l "$base/server.log" -o "-k $base/socket -p 55432 -c listen_addresses='127.0.0.1' -c cluster_name=crmf-device-admin-fixture -c max_connections=50 -c shared_buffers=32MB -c statement_timeout=20000 -c lock_timeout=5000" -w -t 20 start >/dev/null
export PGHOST="$base/socket" PGPORT=55432 PGUSER=postgres PGDATABASE=postgres CRMF_DEVICE_ADMIN_TEST=1
psql -X -v ON_ERROR_STOP=1 -f /init.sql >/dev/null
psql -X -v ON_ERROR_STOP=1 -f /roles.sql >/dev/null
/suite -test.v -test.timeout=4m -test.run '^TestDeviceAdministration'
