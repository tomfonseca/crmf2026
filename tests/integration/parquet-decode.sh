#!/usr/bin/env bash
# Decoder experiment ONLY: no ERP, database, source mounts or production keys.
set -euo pipefail
[[ $# == 1 && $1 == /suite ]] || { printf 'isolated decoder invocation required\n' >&2; exit 2; }
[[ $(id -u) == 65532 && $(findmnt -n -o FSTYPE --target /tmp) == tmpfs ]] || exit 2
[[ $(awk '/^CapEff:/{print $2}' /proc/self/status) == 0000000000000000 ]] || exit 2
[[ $(awk '/^NoNewPrivs:/{print $2}' /proc/self/status) == 1 ]] || exit 2
awk '$2=="/" {if ($4 !~ /(^|,)ro(,|$)/) exit 1; found=1} END {if (!found) exit 1}' /proc/mounts
for net in /sys/class/net/*; do [[ ${net##*/} == lo ]] || exit 2; done
count=${CRMF_PARQUET_DECODE_TEST_COUNT:-1}
[[ $count =~ ^([1-9]|1[0-9]|20)$ ]] || exit 2
export CRMF_PARQUET_DECODE_EXPERIMENT=1 GOMEMLIMIT=96MiB
# GOMEMLIMIT is soft; the actual memory/CPU/pid cgroup limits are checked in Go.
# Fatal/OOM/timeout is failure, never an empty successful decode. Parent preserves
# original inputs; only the binary/harness and disposable tmpfs are accessible.
timeout --signal=TERM --kill-after=2s 120s /suite -test.v -test.count="$count" -test.timeout=110s
