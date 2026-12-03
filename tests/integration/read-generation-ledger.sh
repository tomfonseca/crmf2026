#!/usr/bin/env bash
# Scratch PostgreSQL, fixed socket-only cluster, no persistent mounts or secrets.
set -euo pipefail
[[ $# == 2 && $1 == /suite && $2 == /fixture.sql ]] || { printf 'disposable ledger invocation required\n' >&2; exit 2; }
[[ $(id -u) == 999 && $(findmnt -n -o FSTYPE --target /tmp) == tmpfs ]] || exit 2
[[ $(awk '/^CapEff:/{print $2}' /proc/self/status) == 0000000000000000 ]] || exit 2
[[ $(awk '/^NoNewPrivs:/{print $2}' /proc/self/status) == 1 ]] || exit 2
awk '$2=="/" {if ($4 !~ /(^|,)ro(,|$)/) exit 1; found=1} END {if (!found) exit 1}' /proc/mounts
for net in /sys/class/net/*; do [[ ${net##*/} == lo ]] || exit 2; done
count=${CRMF_GENERATION_TEST_COUNT:-1}
[[ $count =~ ^([1-9]|1[0-9]|20)$ ]] || exit 2
unset PGPASSWORD PGPASSFILE PGSERVICE PGSERVICEFILE PGOPTIONS PGHOSTADDR
base=$(mktemp -d /tmp/crmf-generation-ledger-XXXXXXXX)
cleanup() {
 pg_ctl -D "$base/data" -m immediate -w -t 10 stop >/dev/null 2>&1 || true
 # This directory was exclusively created above on the disposable tmpfs.
 rm -rf -- "$base"
}
trap cleanup EXIT
mkdir -m 700 "$base/socket"
timeout 30s initdb -D "$base/data" --auth-local=trust --auth-host=reject --no-locale -U postgres >/dev/null
pg_ctl -D "$base/data" -l "$base/server.log" -o "-k $base/socket -p 55432 -c listen_addresses='' -c cluster_name=crmf-generation-ledger-fixture-v1 -c max_connections=15 -c shared_buffers=16MB -c statement_timeout=20000 -c lock_timeout=5000" -w -t 20 start >/dev/null
export PGHOST="$base/socket" PGPORT=55432 PGUSER=postgres PGDATABASE=postgres
timeout 15s createdb -w -T template0 crmf_generation_ledger_fixture
export PGDATABASE=crmf_generation_ledger_fixture
timeout 15s psql -X -w -v ON_ERROR_STOP=1 -f /fixture.sql >/dev/null
export CRMF_GENERATION_LEDGER_FIXTURE=1
/suite -test.v -test.count="$count" -test.timeout=3m
