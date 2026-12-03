-- name: InsertRawEvent :exec
INSERT INTO core.raw_reception_events(tenant_id,store_id,device_id,request_id,reception_id,step,outcome,code,duration_ms)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9);

-- name: ListDeviceRawEvents :many
SELECT id,occurred_at,tenant_id,store_id,device_id,request_id,reception_id,step,outcome,code,duration_ms
FROM core.raw_reception_events
WHERE device_id=$1
ORDER BY occurred_at DESC,id DESC
LIMIT $2;
