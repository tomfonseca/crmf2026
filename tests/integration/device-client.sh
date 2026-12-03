#!/usr/bin/env bash
# Synthetic client socket/TLS tests; no PG, real credentials or persistent volumes.
set -euo pipefail
[[ $# == 1 && $(id -u) == 65532 ]] || exit 2
count=${CRMF_DEVICE_CLIENT_TEST_COUNT:-1}
[[ "$count" =~ ^([1-9]|1[0-9]|20)$ ]] || exit 2
exec "$1" -test.v -test.run '^TestDeviceClient' -test.count="$count" -test.timeout=3m
