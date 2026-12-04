-- name: HQDeviceOverview :many
SELECT s.id AS store_id,s.code,s.name,
 COALESCE(d.id,e.id)::uuid AS device_id,COALESCE(e.name,'')::text AS device_name,
 CASE WHEN d.id IS NOT NULL THEN 'active' WHEN e.id IS NOT NULL THEN 'pending' ELSE 'none' END::text AS device_status,
 e.source_store,d.agent_version,d.last_heartbeat_at,o.telemetry,
 pc.expires_at AS pairing_expires_at,
 (SELECT count(*) FROM core.devices revoked WHERE revoked.store_id=s.id AND revoked.status='revoked')::bigint AS revoked_count
FROM core.stores s
LEFT JOIN core.devices d ON d.store_id=s.id AND d.status='active'
LEFT JOIN LATERAL (SELECT en.* FROM core.device_enrollments en
 WHERE en.store_id=s.id AND (en.id=d.id OR (d.id IS NULL AND en.status='pending'))
 ORDER BY en.created_at DESC,en.id DESC LIMIT 1) e ON true
LEFT JOIN core.pairing_codes pc ON pc.id=e.pairing_id
LEFT JOIN core.device_observations o ON o.device_id=d.id
WHERE s.tenant_id=$1
ORDER BY s.id;

-- name: HQDeviceSync :one
SELECT COALESCE(d.id,e.id)::uuid AS id,COALESCE(d.tenant_id,e.tenant_id)::uuid AS tenant_id,
 CASE WHEN d.id IS NULL THEN 'pending' ELSE d.status END::text AS status,
 d.last_heartbeat_at,d.revoked_at,o.telemetry
FROM core.devices d FULL JOIN core.device_enrollments e ON e.id=d.id
LEFT JOIN core.device_observations o ON o.device_id=d.id
WHERE COALESCE(d.store_id,e.store_id)=sqlc.arg(store_id)::uuid AND COALESCE(d.id,e.id)=sqlc.arg(id)::uuid
AND (d.id IS NOT NULL OR e.status='pending');

-- name: HQSyncReceptions :many
SELECT r.id,r.store_id,r.device_id,r.created_at,r.state,r.announcement,
 COALESCE((SELECT ev.outcome FROM core.raw_reception_events ev
 WHERE ev.device_id=r.device_id AND (ev.reception_id=r.id OR ev.request_id=r.request_id)
 AND ev.occurred_at<=sqlc.arg(as_of)::timestamptz
 ORDER BY ev.occurred_at DESC,ev.id DESC LIMIT 1),'')::text AS outcome
FROM core.raw_receptions r
WHERE r.tenant_id=$1 AND r.created_at<=sqlc.arg(as_of)::timestamptz
ORDER BY r.created_at DESC,r.id DESC;

-- name: HQSyncPlanName :one
SELECT p.name FROM core.subscriptions sub JOIN core.plans p ON p.id=sub.plan_id WHERE sub.tenant_id=$1;
