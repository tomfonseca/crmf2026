"""Validate E03 only in a nonce-owned, network-disabled disposable PostgreSQL."""
from pathlib import Path
import os
import re
import subprocess
import time
import uuid

ROOT = Path(__file__).resolve().parent.parent
ENV = dict(os.environ, MSYS_NO_PATHCONV="1")
NAME = "crmf-e03-events-" + uuid.uuid4().hex[:12]


def docker(*args, input=None, check=True):
    return subprocess.run(["docker", *args], input=input, text=True,
                          capture_output=True, check=check, env=ENV)


def sql(source, check=True):
    return docker("exec", "-i", NAME, "psql", "-X", "-U", "postgres", "-d", "postgres",
                  "-v", "ON_ERROR_STOP=1", input=source, check=check)


try:
    docker("run", "-d", "--name", NAME, "--network", "none",
           "-e", "POSTGRES_HOST_AUTH_METHOD=trust", "postgres:16-bookworm",
           "-c", "listen_addresses=")
    for _ in range(90):
        if docker("exec", NAME, "pg_isready", "-U", "postgres", check=False).returncode == 0:
            break
        time.sleep(1)
    else:
        raise RuntimeError("disposable PostgreSQL did not become ready")
    sql("CREATE ROLE crmf_core;")
    for path in sorted((ROOT / "migrations/control").glob("*.sql")):
        if int(path.name.split("_")[0]) > 36:
            continue
        up = path.read_text(encoding="utf-8").split("-- +goose Down")[0]
        # Prior migrations reference preprovisioned runtime roles. Create only
        # roles PostgreSQL explicitly reports missing, inside this owned DB.
        for _ in range(30):
            result = sql("BEGIN;\n" + up + "\nCOMMIT;", check=False)
            if result.returncode == 0:
                break
            missing = re.search(r'role "([a-z_][a-z0-9_]*)" does not exist', result.stderr)
            if not missing:
                raise RuntimeError(f"migration {path.name} failed: {result.stderr}")
            sql('CREATE ROLE "' + missing[1] + '";')
        else:
            raise RuntimeError("too many missing fixture roles")
        print("applied", path.name, flush=True)
    validation = r"""
DO $$
DECLARE n int;
BEGIN
 IF NOT has_table_privilege('crmf_core','core.raw_reception_events','SELECT')
 OR NOT has_table_privilege('crmf_core','core.raw_reception_events','INSERT')
 OR has_table_privilege('crmf_core','core.raw_reception_events','UPDATE')
 OR has_table_privilege('crmf_core','core.raw_reception_events','DELETE') THEN
  RAISE EXCEPTION 'incorrect event privileges';
 END IF;
 SELECT count(*) INTO n FROM pg_indexes WHERE schemaname='core'
 AND tablename='raw_reception_events' AND
 (indexdef LIKE '%(device_id, occurred_at DESC)%' OR
  indexdef LIKE '%(tenant_id, store_id, occurred_at DESC)%');
 IF n <> 2 THEN RAISE EXCEPTION 'missing event indexes'; END IF;
END $$;
GRANT USAGE ON SCHEMA core TO crmf_core;
SET ROLE crmf_core;
INSERT INTO core.raw_reception_events(tenant_id,store_id,device_id,step,outcome,code,duration_ms)
VALUES('00000000-0000-0000-0000-000000000001','00000000-0000-0000-0000-000000000002',
'00000000-0000-0000-0000-000000000003','reserve','ok','ok',0);
DO $$
DECLARE field text; bad text; n int;
BEGIN
 SELECT count(*) INTO n FROM core.raw_reception_events
 WHERE id IS NOT NULL AND occurred_at IS NOT NULL AND request_id IS NULL AND reception_id IS NULL;
 IF n <> 1 THEN RAISE EXCEPTION 'defaults or nullable IDs invalid'; END IF;
 BEGIN UPDATE core.raw_reception_events SET code='invalid';
 RAISE EXCEPTION 'UPDATE allowed'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 BEGIN DELETE FROM core.raw_reception_events;
 RAISE EXCEPTION 'DELETE allowed'; EXCEPTION WHEN insufficient_privilege THEN NULL; END;
 FOREACH field IN ARRAY ARRAY['step','outcome','code','duration_ms'] LOOP
  bad := CASE field WHEN 'step' THEN quote_literal('unknown') WHEN 'outcome' THEN quote_literal('unknown')
   WHEN 'code' THEN quote_literal('sensitive free text!') ELSE '-1' END;
  BEGIN
   EXECUTE format('INSERT INTO core.raw_reception_events(tenant_id,store_id,device_id,step,outcome,code,duration_ms)
    SELECT tenant_id,store_id,device_id,%s,%s,%s,%s FROM core.raw_reception_events LIMIT 1',
    CASE WHEN field='step' THEN bad ELSE quote_literal('reserve') END,
    CASE WHEN field='outcome' THEN bad ELSE quote_literal('ok') END,
    CASE WHEN field='code' THEN bad ELSE quote_literal('ok') END,
    CASE WHEN field='duration_ms' THEN bad ELSE '0' END);
   RAISE EXCEPTION 'constraint not enforced for %',field;
  EXCEPTION WHEN check_violation THEN NULL; END;
 END LOOP;
END $$;
RESET ROLE;
"""
    sql(validation)
    print("PASS: migration 00036; constraints, defaults, indexes, SELECT/INSERT, denied UPDATE/DELETE")
finally:
    removed = docker("rm", "-f", "-v", NAME, check=False)
    if removed.returncode:
        raise RuntimeError("could not remove disposable container: " + NAME)
    print("removed disposable container", NAME)
