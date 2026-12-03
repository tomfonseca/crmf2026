-- name: DeviceSigningPin :one
SELECT key_version,public_key FROM core.device_signing_custody WHERE singleton=true;
-- name: InitializeDeviceSigning :exec
SELECT core.initialize_device_signing(sqlc.arg(key_version)::uuid,sqlc.arg(public_key)::bytea);
-- name: AuditDeviceSigningProjection :exec
INSERT INTO core.audit_log(action,target,detail)VALUES('device_signing.projected',$1,'{}'::jsonb);
