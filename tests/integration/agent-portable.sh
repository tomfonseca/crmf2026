#!/usr/bin/env bash
# Portable agent regression only. No Compose, real ERP, host services or secrets.
set -euo pipefail
cd "$(dirname "$0")/../.."
go_bin=${GO_BIN:-go}
if [[ -z ${GO_BIN:-} && -f .tools/go/bin/go.exe ]]; then go_bin=.tools/go/bin/go.exe; fi
out=.tools/agent-portable
mkdir -p "$out"
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=off GOMAXPROCS=2
for pair in agent:./cmd/agent updater:./cmd/updater custody:./internal/agent/custody managed:./internal/agent/managed release:./internal/agent/release runlog:./internal/agent/runlog source:./internal/agent/source spool:./internal/agent/spool update:./internal/agent/update deviceclient:./internal/shared/deviceclient agentcontrol:./internal/shared/agentcontrol connector:./internal/agent/connector; do
 name=${pair%%:*}; package=${pair#*:}
 "$go_bin" test -p 1 -c -o "$out/$name.test" "$package"
done
# Current updater CLI might have no portable tests before the next increment.
# Do not claim absent binaries as executed suites.
# Recoverable registry digest: postgres:16-bookworm (PostgreSQL 16.16).
# docker run may pull this exact manifest when it is not cached locally.
image=postgres@sha256:cd0e9518bda5f2ea667ff84d22795d089720c883f288e215d97ce57437e8ef37
root=$(pwd)
if pwd -W >/dev/null 2>&1; then root=$(pwd -W); fi
MSYS_NO_PATHCONV=1 docker run --rm --network none --read-only --cap-drop ALL --security-opt no-new-privileges --user 999:999 --memory=768m --cpus=2 --pids-limit=128 \
 --tmpfs /tmp:rw,nosuid,nodev,noexec,size=192m,mode=1777 \
 --mount "type=bind,source=$root/$out,target=/tests,readonly" \
 --mount "type=bind,source=$root/connectors/linxbig/sold-subset/v1,target=/connectors/linxbig/sold-subset/v1,readonly" \
 --workdir /tests --entrypoint /bin/bash "$image" -c 'set -euo pipefail; for suite in /tests/*.test; do printf "%s\n" "$suite"; "$suite" -test.count=1 -test.timeout=180s; done'
