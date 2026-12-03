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
for pair in processing:./internal/server/salesingest reception:./internal/server/deviceauth archive:./internal/rawbatch; do
 name=${pair%%:*}; package=${pair#*:}
 "$go_bin" test -p 1 -tags=integration -c -o "$out/$name.test" "$package"
done
root=$(pwd)
if pwd -W >/dev/null 2>&1; then root=$(pwd -W); fi
image=sha256:e1e9c270edcb6932a13b8daab656a14e939b1420dbe230a5bf9f6ee1149e82ea
MSYS_NO_PATHCONV=1 docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges --user 999:999 --memory=768m --cpus=2 --pids-limit=128 \
 --tmpfs /tmp:rw,nosuid,nodev,noexec,size=192m,mode=1777 \
 --mount "type=bind,source=$root/$out,target=/tests,readonly" \
 --mount "type=bind,source=$root/tests/integration/device-auth.sh,target=/harness,readonly" \
 --mount "type=bind,source=$root/deploy/postgres/00-init.sql,target=/init.sql,readonly" \
 --mount "type=bind,source=$root/deploy/postgres/10-app-roles.sql,target=/roles.sql,readonly" \
 --entrypoint /bin/bash "$image" -c 'set -euo pipefail; /tests/archive.test -test.v -test.timeout=120s; for suite in processing reception; do bash /harness "/tests/$suite.test" /init.sql /roles.sql; done'
