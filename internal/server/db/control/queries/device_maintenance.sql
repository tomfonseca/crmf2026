-- name: PruneExpiredDeviceState :one
SELECT challenges::bigint,sessions::bigint,attempts::bigint
FROM core.prune_device_state(sqlc.arg(batch_size)::integer);
