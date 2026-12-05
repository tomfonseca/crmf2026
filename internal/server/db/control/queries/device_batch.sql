-- name: HQDeviceBatch :one
SELECT r.id,r.tenant_id,r.announcement,r.created_at,r.state,
 NULL::timestamptz AS applied_at,''::text AS reason,
 (SELECT min(ev.occurred_at) FROM core.raw_reception_events ev WHERE ev.device_id=r.device_id
 AND (ev.reception_id=r.id OR ev.request_id=r.request_id) AND ev.step IN ('upload','inline') AND ev.outcome='ok')::timestamptz AS received_at
FROM core.raw_receptions r
WHERE r.store_id=sqlc.arg(store_id)::uuid AND r.device_id=sqlc.arg(device_id)::uuid AND r.id=sqlc.arg(batch_id)::uuid
UNION ALL
SELECT p.batch_id,g.tenant_id,p.announcement,g.created_at,g.state,
 CASE WHEN g.state='applied' THEN g.finished_at END AS applied_at,COALESCE(g.reason,'')::text AS reason,
 -- Optional metadata: old conserved parts (and pre-00042 readers) have no receipt timestamp.
 (to_jsonb(p)->>'received_at')::timestamptz AS received_at
FROM core.cold_parts p JOIN core.cold_generations g USING(device_id,day,generation)
WHERE g.store_id=sqlc.arg(store_id)::uuid AND g.device_id=sqlc.arg(device_id)::uuid AND p.batch_id=sqlc.arg(batch_id)::uuid;

-- name: HQDeviceBatchEvents :many
SELECT ev.id,ev.occurred_at AS at,ev.step,ev.outcome,ev.code,ev.duration_ms,'batch'::text AS scope
FROM core.raw_receptions r JOIN core.raw_reception_events ev ON ev.device_id=r.device_id
 AND (ev.reception_id=r.id OR ev.request_id=r.request_id)
WHERE r.store_id=sqlc.arg(store_id)::uuid AND r.device_id=sqlc.arg(device_id)::uuid AND r.id=sqlc.arg(batch_id)::uuid
 AND ev.tenant_id=r.tenant_id AND ev.store_id=r.store_id
UNION ALL
SELECT ev.id,ev.created_at AS at,'cold'::text AS step,ev.outcome,
 CASE WHEN ev.outcome='rejected' THEN COALESCE(g.reason,'') ELSE ev.outcome END::text AS code,
 0::integer AS duration_ms,'generation'::text AS scope
FROM core.cold_parts p JOIN core.cold_generations g USING(device_id,day,generation)
JOIN core.cold_reception_events ev ON ev.device_id=g.device_id AND ev.generation=g.generation
WHERE g.store_id=sqlc.arg(store_id)::uuid AND g.device_id=sqlc.arg(device_id)::uuid AND p.batch_id=sqlc.arg(batch_id)::uuid
ORDER BY at DESC,id DESC LIMIT 201;
