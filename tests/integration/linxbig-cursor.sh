#!/usr/bin/env bash
# Disposable synthetic MariaDB ONLY: no network, ports, host database or credentials.
set -euo pipefail
[[ $# == 1 && "$1" == /suite && $(id -u) == 999 ]] || exit 2
[[ $(stat -f -c %T /var/lib/mysql) == tmpfs && $(stat -f -c %T /run/mysqld) == tmpfs ]] || exit 2
[[ -z $(find /var/lib/mysql -mindepth 1 -print -quit) ]] || exit 2
[[ $(find /sys/class/net -mindepth 1 -maxdepth 1 -printf '%f\n') == lo ]] || exit 2
[[ $(awk '$1=="CapEff:"{print $2}' /proc/self/status) == 0000000000000000 ]] || exit 2
[[ $(awk '$1=="NoNewPrivs:"{print $2}' /proc/self/status) == 1 ]] || exit 2
awk '$2=="/" && $4 ~ /(^|,)ro(,|$)/ {found=1} END{exit !found}' /proc/mounts || exit 2
count=${CRMF_LINX_CURSOR_TEST_COUNT:-1}
[[ "$count" =~ ^([1-9]|1[0-9]|20)$ ]] || exit 2
pid=''
cleanup() {
  status=$?
  trap - EXIT
  if [[ -n "$pid" ]]; then
    kill -TERM "$pid" 2>/dev/null || true
    for ((n=0; n<50; n++)); do
      kill -0 "$pid" 2>/dev/null || break
      sleep 0.1
    done
    if kill -0 "$pid" 2>/dev/null; then
      # Only our disposable child, never a source/original instance.
      kill -KILL "$pid" 2>/dev/null || true
      status=1
    fi
    wait "$pid" || { [[ $status != 0 ]] || status=1; }
  fi
  if [[ $status != 0 && -f /tmp/linx-fixture.log ]]; then tail -n 60 /tmp/linx-fixture.log; fi
  exit "$status"
}
trap cleanup EXIT
# Root/grants are bypassed only in this volatile, socket-only fixture. This is
# an isolation/cursor experiment, NOT a reader-role or production security test.
timeout 30s mysql_install_db --no-defaults --datadir=/var/lib/mysql --auth-root-authentication-method=normal --skip-test-db > /tmp/linx-fixture.log 2>&1
mysqld --no-defaults --datadir=/var/lib/mysql --skip-networking --skip-grant-tables \
  --socket=/run/mysqld/linx-cursor-fixture.sock --pid-file=/run/mysqld/linx-cursor-fixture.pid \
  --innodb-buffer-pool-size=32M --innodb-log-file-size=8M --innodb-log-buffer-size=4M \
  --max-connections=10 --table-open-cache=64 --performance-schema=OFF --skip-log-bin \
  >> /tmp/linx-fixture.log 2>&1 &
pid=$!
ready=false
for ((n=0; n<120; n++)); do
  kill -0 "$pid" 2>/dev/null || break
  if mysqladmin --no-defaults --socket=/run/mysqld/linx-cursor-fixture.sock --user=root ping >/dev/null 2>&1; then ready=true; break; fi
  sleep 0.25
done
[[ "$ready" == true ]] || exit 1
mysql --no-defaults --socket=/run/mysqld/linx-cursor-fixture.sock --user=root <<'SQL'
CREATE DATABASE crmf_linx_cursor_fixture;
USE crmf_linx_cursor_fixture;
CREATE TABLE fixture_metadata(id int PRIMARY KEY, marker varchar(80) NOT NULL) ENGINE=InnoDB;
INSERT INTO fixture_metadata VALUES(1,'CRMF synthetic Linx cursor fixture v1');
CREATE TABLE cancelamento_movment (
 filial_id int NOT NULL, movment_id bigint NOT NULL,
 filial_id_canc int NOT NULL, movment_id_canc bigint NOT NULL, apagado char(1) NOT NULL,
 PRIMARY KEY(filial_id,movment_id,filial_id_canc,movment_id_canc),
 KEY filial_movment_canc(filial_id_canc,movment_id_canc)
) ENGINE=InnoDB;
CREATE TABLE movment (
 filial_id int NOT NULL,
 movment_id bigint NOT NULL,
 data_hora datetime NOT NULL,
 cancelado char(1) NOT NULL,
 PRIMARY KEY(filial_id,movment_id),
 KEY filial_id(filial_id,data_hora)
) ENGINE=InnoDB;
SQL
printf '%s\n' 'CRMF synthetic Linx cursor fixture v1' > /run/mysqld/linx-cursor-fixture
export CRMF_LINX_CURSOR_FIXTURE=1
"$1" -test.v -test.run '^TestLinxCursor' -test.count="$count" -test.timeout=2m
