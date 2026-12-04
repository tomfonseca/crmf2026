-- name: ListHQStoreDevices :many
SELECT d.id,d.store_id,d.status,d.paired_at,d.revoked_at,e.name FROM core.devices d
LEFT JOIN core.device_enrollments e ON e.id=d.id
WHERE d.store_id=$1 AND d.id>sqlc.arg(after_id)::uuid ORDER BY d.id LIMIT 101;
-- name: LockHQStoreDevice :one
SELECT id,status,revoked_at FROM core.devices WHERE id=$1 AND store_id=$2 AND tenant_id=$3 FOR UPDATE;
-- name: RevokeHQStoreDevice :execrows
UPDATE core.devices SET status='revoked',revoked_at=clock_timestamp(),updated_at=clock_timestamp()
WHERE id=$1 AND store_id=$2 AND tenant_id=$3 AND status='active' AND revoked_at IS NULL;
-- name: DeleteRevokedDeviceChallenges :exec
DELETE FROM core.device_challenges WHERE device_id=$1;
-- name: DeleteRevokedDeviceSessions :exec
DELETE FROM core.device_sessions WHERE device_id=$1;
-- name: AuditHQDeviceRevocation :exec
INSERT INTO core.audit_log(actor_user_id,tenant_id,action,target,detail)
VALUES($1,$2,'hq.device_revoked',$3,jsonb_build_object('store_id',sqlc.arg(store_id)::uuid));
