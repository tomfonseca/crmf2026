-- name: InsertRawEvent :exec
INSERT INTO core.raw_reception_events(tenant_id,store_id,device_id,request_id,reception_id,step,outcome,code,duration_ms)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9);

-- name: ListDeviceRawEvents :many
SELECT id,occurred_at,tenant_id,store_id,device_id,request_id,reception_id,step,outcome,code,duration_ms
FROM core.raw_reception_events
WHERE device_id=$1
ORDER BY occurred_at DESC,id DESC
LIMIT $2;

-- name: ListHQStoreFreshness :many
SELECT s.id AS store_id,s.tenant_id,s.code AS store_code,s.name AS store_name,
 COALESCE((sub.overrides->>'sync_interval_seconds')::int,p.sync_interval_seconds,0)::int AS interval_seconds,
 sent.occurred_at AS last_sent_at, latest.occurred_at AS last_event_at,
 COALESCE(failure.code,'')::text AS last_error_code
FROM (SELECT * FROM core.stores
 WHERE (sqlc.narg(tenant_id)::uuid IS NULL OR tenant_id=sqlc.narg(tenant_id))
 ORDER BY id LIMIT 101) s
LEFT JOIN core.subscriptions sub ON sub.tenant_id=s.tenant_id
LEFT JOIN core.plans p ON p.id=sub.plan_id
LEFT JOIN LATERAL (SELECT occurred_at FROM core.raw_reception_events
 WHERE tenant_id=s.tenant_id AND store_id=s.id AND outcome='ok' AND step='upload'
 ORDER BY occurred_at DESC,id DESC LIMIT 1) sent ON true
LEFT JOIN LATERAL (SELECT occurred_at FROM core.raw_reception_events
 WHERE tenant_id=s.tenant_id AND store_id=s.id
 ORDER BY occurred_at DESC,id DESC LIMIT 1) latest ON true
LEFT JOIN LATERAL (SELECT code FROM core.raw_reception_events
 WHERE tenant_id=s.tenant_id AND store_id=s.id AND outcome<>'ok'
 ORDER BY occurred_at DESC,id DESC LIMIT 1) failure ON true
ORDER BY s.id;
