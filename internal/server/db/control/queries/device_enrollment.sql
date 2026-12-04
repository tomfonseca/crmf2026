-- name: HQSourceStoreConflict :one
SELECT s.id,s.code,s.name FROM core.device_source_bindings b
JOIN core.stores s ON s.id=b.store_id AND s.tenant_id=b.tenant_id
WHERE b.tenant_id=$1 AND b.source_store=$2 AND b.store_id<>sqlc.arg(requested_store)::uuid;

-- name: HQEnrollmentBinding :one
SELECT pairing_id FROM core.device_enrollments WHERE id=$1 AND store_id=$2 AND tenant_id=$3;

-- name: LockHQEnrollmentCode :one
SELECT used_at FROM core.pairing_codes WHERE id=$1 AND store_id=$2 FOR UPDATE;

-- name: LockHQEnrollment :one
SELECT status FROM core.device_enrollments WHERE id=$1 AND store_id=$2 AND tenant_id=$3 FOR UPDATE;

-- name: CancelHQEnrollment :execrows
UPDATE core.device_enrollments SET status='cancelled' WHERE id=$1 AND store_id=$2 AND tenant_id=$3 AND status='pending';

-- name: AuditHQEnrollmentCancellation :exec
INSERT INTO core.audit_log(actor_user_id,tenant_id,action,target,detail)
VALUES($1,$2,'hq.device_enrollment_cancelled',$3,jsonb_build_object('store_id',sqlc.arg(store_id)::uuid,'pairing_id',sqlc.arg(pairing_id)::uuid));
