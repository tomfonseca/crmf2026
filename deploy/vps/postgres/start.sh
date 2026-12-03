#!/bin/sh
# Explicit native production bootstrap. No password expansion into argv/env.
# PGROOT must be NEW/prepared by the isolated operator; never adopt/repair data.
set -eu
umask 077
stage=validation
fail() { printf 'Private PostgreSQL unavailable at %s; preserve files and inspect original custody/state.\n' "$stage" >&2; exit 1; }
namespace=${CRMF_DB_NAMESPACE:-}
printf '%s\n' "$namespace" | grep -Eq '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' || fail
[ "$namespace" != '00000000-0000-0000-0000-000000000000' ] || fail
[ "$(id -u)" = 999 ] || fail
# Override the inherited official-image VOLUME exactly; keep cluster separate
# so an existing empty/incomplete cluster is still refused, never adopted.
PGROOT=/var/lib/postgresql/data
PGDATA=$PGROOT/cluster
export PGDATA
unset PGPASSWORD POSTGRES_PASSWORD PGOPTIONS PGSERVICE PGSERVICEFILE PGPASSFILE
private_file() {
 [ -f "$1" ] && [ ! -L "$1" ] && [ "$(stat -c '%a:%u:%g' "$1")" = '400:999:999' ] && [ "$(stat -c %s "$1")" -le "$2" ]
}
[ -d "$PGROOT" ] && [ ! -L "$PGROOT" ] && [ "$(stat -c '%a:%u:%g' "$PGROOT")" = '700:999:999' ] || fail
private_file "$PGROOT/.crmf-prepared" 128 || fail
[ "$(cat "$PGROOT/.crmf-prepared")" = "crmf-pilot-postgres-v1:$namespace" ] || fail
[ ! -L "$PGROOT/.crmf.lock" ] || fail
exec 9>"$PGROOT/.crmf.lock"
flock --exclusive --nonblock 9 || fail
if [ -e "$PGDATA" ] || [ -L "$PGDATA" ]; then
 stage=existing_state
 # PG_VERSION alone does NOT prove bootstrap completion or authorization.
 [ -d "$PGDATA" ] && [ ! -L "$PGDATA" ] && [ -f "$PGDATA/PG_VERSION" ] && [ ! -L "$PGDATA/PG_VERSION" ] || fail
 [ "$(cat "$PGDATA/PG_VERSION")" = 16 ] || fail
 private_file "$PGROOT/.crmf-ready" 128 || fail
 [ "$(cat "$PGROOT/.crmf-ready")" = "crmf-pilot-postgres-v1:$namespace" ] || fail
else
 # An old completion marker/log without its cluster is loss, NOT a fresh DB.
 stage=orphan_state
 for path in "$PGROOT"/* "$PGROOT"/.[!.]* "$PGROOT"/..?*; do
  if [ -e "$path" ] || [ -L "$path" ]; then
   case "$path" in "$PGROOT/.crmf-prepared"|"$PGROOT/.crmf.lock") ;; *) fail ;; esac
  fi
 done
 stage=bootstrap_files
 private_file /run/secrets/postgres-admin-password 256 || fail
 private_file /run/secrets/postgres-init.sql 32768 || fail
 IFS= read -r header < /run/secrets/postgres-init.sql || fail
 [ "$header" = "-- crmf-pilot-bootstrap-v1:$namespace" ] || fail
 stage=initdb
 initdb -D "$PGDATA" -U postgres --locale=C.UTF-8 --encoding=UTF8 --auth-local=peer --auth-host=scram-sha-256 --pwfile=/run/secrets/postgres-admin-password >/dev/null 2>&1 || fail
 booted=false
 cleanup() { if [ "$booted" = true ]; then pg_ctl -D "$PGDATA" -m fast -w -t 20 stop >/dev/null 2>&1 || true; fi; }
 trap cleanup EXIT
 trap 'exit 1' HUP INT TERM
 # Bootstrap has NO TCP listener. SQL is private; never echo its error context.
 stage=bootstrap_start
 pg_ctl -D "$PGDATA" -l "$PGROOT/bootstrap.log" -o "-c config_file=/opt/crmf/postgres/postgresql.conf -c listen_addresses=''" -w -t 20 start >/dev/null 2>&1 || fail
 booted=true
 stage=bootstrap_sql
 psql -X --no-password --host=/run/postgresql --username=postgres --dbname=postgres --quiet --set=ON_ERROR_STOP=1 --set=VERBOSITY=terse --set=SHOW_CONTEXT=never --file=/run/secrets/postgres-init.sql >/dev/null 2>&1 || fail
 stage=bootstrap_stop
 pg_ctl -D "$PGDATA" -m fast -w -t 20 stop >/dev/null 2>&1 || fail
 booted=false
 printf 'crmf-pilot-postgres-v1:%s\n' "$namespace" > "$PGROOT/.crmf-ready"
 chmod 400 "$PGROOT/.crmf-ready"
 sync -f "$PGROOT/.crmf-ready"
 sync -f "$PGROOT"
 trap - EXIT HUP INT TERM
fi
exec postgres -D "$PGDATA" -c config_file=/opt/crmf/postgres/postgresql.conf
