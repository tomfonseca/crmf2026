#!/usr/bin/env bash
# Keep approved routes and modules when replacing the edge executable.
set -euo pipefail
[[ $# -eq 2 ]] || exit 2
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
snapshot() {
  local image=$1 name=$2
  docker run --rm --network none --entrypoint /usr/bin/caddy "$image" list-modules \
    | LC_ALL=C sort > "$work/$name.modules"
  docker run --rm --network none --entrypoint /bin/sh "$image" \
    -c 'sha256sum /etc/caddy/Caddyfile' > "$work/$name.caddyfile"
  docker run --rm --network none --entrypoint /usr/bin/caddy "$image" \
    adapt --config /etc/caddy/Caddyfile --adapter caddyfile \
    | jq -eS 'select(type == "object")' > "$work/$name.json"
}
snapshot "$1" installed
snapshot "$2" candidate
for kind in modules caddyfile json; do
  if ! cmp -s "$work/installed.$kind" "$work/candidate.$kind"; then
    echo "Caddy $kind changed unexpectedly; publication blocked" >&2
    exit 1
  fi
done
echo 'Caddy modules, Caddyfile and adapted configuration preserved'
