-- name: ColdHistoryProgress :many
WITH months AS (
 SELECT store_id,date_trunc('month',business_date) AS month,
 sum(extract(epoch FROM least(coverage_until,sqlc.arg(period_to)::timestamptz)-greatest(coverage_from,sqlc.arg(period_from)::timestamptz))) AS seconds,
 count(*)=extract(day FROM date_trunc('month',business_date)+interval '1 month - 1 day') AS complete
 FROM store_day_coverage
 WHERE store_id=ANY(sqlc.arg(store_ids)::uuid[]) AND status='complete'
 AND business_date>=(sqlc.arg(period_from)::timestamptz AT TIME ZONE 'America/Sao_Paulo')::date
 AND business_date<(sqlc.arg(period_to)::timestamptz AT TIME ZONE 'America/Sao_Paulo')::date
 GROUP BY store_id,date_trunc('month',business_date),extract(day FROM date_trunc('month',business_date)+interval '1 month - 1 day')
)
SELECT store_id,
 least(100,floor(100*sum(seconds)/extract(epoch FROM (sqlc.arg(period_to)::timestamptz-sqlc.arg(period_from)::timestamptz))))::int AS percent,
 count(*) FILTER(WHERE complete)::int AS months_done
FROM months GROUP BY store_id;
