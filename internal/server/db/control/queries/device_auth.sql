-- name: ReserveDeviceAttempt :one
INSERT INTO core.device_attempts(purpose,kind,slot,window_start,attempts)
VALUES($1,$2,$3,statement_timestamp(),1)
ON CONFLICT(purpose,kind,slot) DO UPDATE SET
 window_start=CASE WHEN device_attempts.window_start<=statement_timestamp()-interval '1 minute' THEN statement_timestamp() ELSE device_attempts.window_start END,
 attempts=CASE WHEN device_attempts.window_start<=statement_timestamp()-interval '1 minute' THEN 1 ELSE device_attempts.attempts+1 END
WHERE device_attempts.window_start<=statement_timestamp()-interval '1 minute' OR device_attempts.attempts<sqlc.arg(maximum)::integer
RETURNING attempts;

-- name: DevicePairingOwner :one
SELECT s.tenant_id,s.id AS store_id FROM core.pairing_codes c JOIN core.stores s ON s.id=c.store_id WHERE c.code_hash=$1;
-- name: LockDeviceTenant :one
SELECT id FROM core.tenants WHERE id=$1 FOR UPDATE;
-- name: LockDeviceStore :one
SELECT id,tenant_id,status,version FROM core.stores WHERE id=$1 FOR UPDATE;
-- name: LockDevicePairing :one
SELECT store_id,store_version,used_at,revoked_at,expires_at FROM core.pairing_codes WHERE code_hash=$1 FOR UPDATE;
-- name: ConsumeDevicePairing :execrows
UPDATE core.pairing_codes SET used_at=clock_timestamp(),updated_at=clock_timestamp()
WHERE code_hash=$1 AND used_at IS NULL AND revoked_at IS NULL AND expires_at>clock_timestamp();
-- name: LockDevicePublicKey :exec
SELECT pg_advisory_xact_lock(hashtextextended(encode(sqlc.arg(public_key)::bytea,'hex'),47191));
-- name: DevicePublicKeyUsed :one
SELECT EXISTS(SELECT 1 FROM core.devices WHERE public_key=$1);
-- name: RevokeReplacedDevices :exec
UPDATE core.devices SET status='revoked',revoked_at=clock_timestamp(),updated_at=clock_timestamp()
WHERE store_id=$1 AND status='active';
-- name: InsertPairedDevice :exec
INSERT INTO core.devices(id,tenant_id,store_id,public_key,status,paired_at)
VALUES($1,$2,$3,$4,'active',clock_timestamp());
-- name: DeviceOwner :one
SELECT tenant_id,store_id FROM core.devices WHERE id=$1;
-- name: LockAuthenticationDevice :one
SELECT id,tenant_id,store_id,public_key,status,revoked_at FROM core.devices WHERE id=$1 FOR UPDATE;
-- name: PruneDeviceChallenges :exec
DELETE FROM core.device_challenges WHERE device_id=$1 AND (expires_at<=clock_timestamp() OR consumed_at IS NOT NULL);
-- name: CountDeviceChallenges :one
SELECT count(*) FROM core.device_challenges WHERE device_id=$1 AND expires_at>clock_timestamp() AND consumed_at IS NULL;
-- name: InsertDeviceChallenge :one
INSERT INTO core.device_challenges(id,device_id,nonce_hash,issued_at,expires_at)
VALUES($1,$2,$3,statement_timestamp(),statement_timestamp()+interval '60 seconds') RETURNING expires_at;
-- name: LockDeviceChallenge :one
SELECT nonce_hash,expires_at,consumed_at,purpose FROM core.device_challenges WHERE id=$1 AND device_id=$2 FOR UPDATE;
-- name: ConsumeDeviceChallenge :execrows
UPDATE core.device_challenges SET consumed_at=clock_timestamp() WHERE id=$1 AND device_id=$2 AND consumed_at IS NULL AND expires_at>clock_timestamp();
-- name: DeviceDatabaseTime :one
SELECT date_trunc('second',clock_timestamp())::timestamptz AS now;
-- name: PruneDeviceSessions :exec
DELETE FROM core.device_sessions WHERE device_id=$1 AND expires_at<=clock_timestamp();
-- name: CountDeviceSessions :one
SELECT count(*) FROM core.device_sessions WHERE device_id=$1 AND expires_at>clock_timestamp();
-- name: InsertDeviceSession :exec
INSERT INTO core.device_sessions(id,device_id,token_hash,issued_at,expires_at) VALUES($1,$2,$3,$4,$5);
-- name: ValidDeviceSession :one
SELECT EXISTS(SELECT 1 FROM core.device_sessions WHERE id=$1 AND device_id=$2 AND token_hash=$3 AND expires_at>clock_timestamp());
-- name: AuditDeviceAuthentication :exec
INSERT INTO core.audit_log(actor_device_id,tenant_id,action,target,detail) VALUES($1,$2,$3,$4,'{}'::jsonb);
