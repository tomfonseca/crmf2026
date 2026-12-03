#!/bin/sh
set -eu
file=/var/lib/postgresql/data/.crmf-ready
[ -f "$file" ] && [ ! -L "$file" ] || exit 1
[ "$(stat -c '%a:%u:%g' "$file")" = '400:999:999' ] || exit 1
[ "$(stat -c %s "$file")" -le 128 ] || exit 1
[ "$(cat "$file")" = "crmf-pilot-postgres-v1:${CRMF_DB_NAMESPACE:-}" ] || exit 1
exec pg_isready --host=/run/postgresql --username=postgres --dbname=postgres
