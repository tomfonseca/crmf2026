-- name: InitializeProductionKey :exec
SELECT auth.initialize_production_key(sqlc.arg(key_version)::uuid,sqlc.arg(key_sha256)::text);

-- name: AuditProductionKeyProjection :exec
INSERT INTO core.audit_log(action,target,detail)
VALUES('auth.production_key_projected',sqlc.arg(version)::text,'{"source":"isolated_operator"}'::jsonb);

-- name: ProductionKeyPin :one
SELECT key_version,key_sha256 FROM auth.production_key_custody WHERE singleton;
