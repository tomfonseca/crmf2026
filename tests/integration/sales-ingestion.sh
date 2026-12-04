#!/usr/bin/env bash
# Synthetic, disposable reception -> processing -> PostgreSQL acceptance.
# Does not open the restored ERP, published central, host services or credentials.
set -euo pipefail
cd "$(dirname "$0")/../.."
go_bin=${GO_BIN:-go}
if [[ -z ${GO_BIN:-} && -f .tools/go/bin/go.exe ]]; then go_bin=.tools/go/bin/go.exe; fi
out=.tools/sales-ingestion
mkdir -p "$out"
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=off GOMAXPROCS=2
for pair in processing:./internal/server/salesingest reception:./internal/server/deviceauth archive:./internal/rawbatch administration:./internal/server/httpapi; do
 name=${pair%%:*}; package=${pair#*:}
 "$go_bin" test -p 1 -tags=integration -c -o "$out/$name.test" "$package"
done
root=$(pwd)
if pwd -W >/dev/null 2>&1; then root=$(pwd -W); fi
# Recoverable registry digest: postgres:16-bookworm (PostgreSQL 16.16).
# docker run may pull this exact manifest when it is not cached locally.
image=postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37
MSYS_NO_PATHCONV=1 docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges --user 999:999 --memory=768m --cpus=2 --pids-limit=128 \
 --tmpfs /tmp:rw,nosuid,nodev,noexec,size=192m,mode=1777 \
 --mount "type=bind,source=$root/$out,target=/tests,readonly" \
 --mount "type=bind,source=$root/tests/integration/device-auth.sh,target=/harness,readonly" \
 --mount "type=bind,source=$root/tests/integration/device-admin.sh,target=/admin-harness,readonly" \
 --mount "type=bind,source=$root/$out/administration.test,target=/suite,readonly" \
 --mount "type=bind,source=$root/deploy/postgres/00-init.sql,target=/init.sql,readonly" \
 --mount "type=bind,source=$root/deploy/postgres/10-app-roles.sql,target=/roles.sql,readonly" \
 --entrypoint /bin/bash "$image" -c 'set -euo pipefail; /tests/archive.test -test.v -test.timeout=120s; for suite in processing reception; do bash /harness "/tests/$suite.test" /init.sql /roles.sql; done; bash /admin-harness'
