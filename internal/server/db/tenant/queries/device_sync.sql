-- name: HQSyncLedger :many
SELECT batch_id,store_id,processed_at FROM ingested_sales_batches
WHERE store_id=ANY(sqlc.arg(store_ids)::uuid[]) AND processed_at<=sqlc.arg(as_of)::timestamptz;
