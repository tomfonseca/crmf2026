-- name: DashboardStores :many
SELECT id,name,timezone FROM core.stores
WHERE tenant_id=sqlc.arg(tenant_id) AND id=ANY(sqlc.arg(store_ids)::uuid[])
AND status='active' ORDER BY id LIMIT 101;
