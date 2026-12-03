#!/usr/bin/env bash
# Synthetic socket/TLS tests only; no PostgreSQL, persistent volume or credentials.
set -euo pipefail
[[ $# == 1 && $(id -u) == 65532 ]] || exit 2
count=${CRMF_DEVICE_INGRESS_TEST_COUNT:-1}
[[ "$count" =~ ^([1-9]|1[0-9]|20)$ ]] || exit 2
exec "$1" -test.v -test.run '^TestDevice(Ingress|Server)' -test.count="$count" -test.timeout=3m
