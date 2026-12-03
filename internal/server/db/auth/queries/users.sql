-- name: ListNetworkUsers :many
SELECT u.id,u.email::text AS email,u.name,u.status,u.created_at,
 (SELECT jsonb_agg(jsonb_strip_nulls(jsonb_build_object('role',g.role,'store_id',g.store_id,'seller_code',g.seller_code)) ORDER BY g.role,g.store_id)
  FROM auth.user_grants g WHERE g.user_id=u.id AND g.tenant_id=sqlc.arg(tenant_id)::uuid) AS grants
FROM auth.users u
WHERE EXISTS(SELECT 1 FROM auth.user_grants membership WHERE membership.user_id=u.id AND membership.tenant_id=sqlc.arg(tenant_id)::uuid)
AND (sqlc.narg(after_id)::uuid IS NULL OR u.id>sqlc.narg(after_id)::uuid)
ORDER BY u.id LIMIT 101;
