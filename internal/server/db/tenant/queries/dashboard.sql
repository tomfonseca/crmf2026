-- name: DashboardSnapshot :one
WITH bounded_groups AS (
 SELECT a.group_key,SUM(a.net_amount)::text AS net_amount,SUM(a.quantity)::text AS quantity,
 MIN(a.data_as_of) AS data_as_of
 FROM agg_store_seller_group_day a JOIN store_day_coverage c USING(store_id,business_date)
 WHERE a.store_id=sqlc.arg(store_id) AND a.seller_code=sqlc.arg(seller_code)
 AND a.business_date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date) AND a.data_as_of>=c.processed_at
 GROUP BY a.group_key ORDER BY a.group_key LIMIT 5001
), bounded_targets AS (
 SELECT * FROM seller_targets WHERE store_id=sqlc.arg(store_id) AND seller_code=sqlc.arg(seller_code)
 AND period_from<=sqlc.arg(to_date) AND period_to>=sqlc.arg(from_date) ORDER BY period_from,period_to LIMIT 201
), bounded_group_targets AS (
 SELECT * FROM seller_group_targets WHERE store_id=sqlc.arg(store_id) AND seller_code=sqlc.arg(seller_code)
 AND period_from<=sqlc.arg(to_date) AND period_to>=sqlc.arg(from_date) ORDER BY period_from,period_to,group_key LIMIT 5001
)
SELECT jsonb_build_object(
 'sales_state',COALESCE((SELECT ds.status FROM store_dataset_status ds WHERE ds.store_id=sqlc.arg(store_id) AND ds.dataset='sales'),'not_received'),
 'sales_validation',COALESCE((SELECT ds.validation_status FROM store_dataset_status ds WHERE ds.store_id=sqlc.arg(store_id) AND ds.dataset='sales'),'unvalidated'),
 'days', COALESCE((SELECT jsonb_agg(jsonb_build_object(
  'date',c.business_date,'coverage',c.status,'coverage_from',c.coverage_from,'coverage_until',c.coverage_until,
  'data_as_of',LEAST(c.processed_at,d.data_as_of,s.data_as_of),
  'store_net',CASE WHEN d.data_as_of>=c.processed_at THEN d.net_amount::text END,
  'store_coupons',CASE WHEN d.data_as_of>=c.processed_at THEN d.coupons::text END,
  'net',CASE WHEN s.data_as_of>=c.processed_at THEN s.net_amount::text END,
  'quantity',CASE WHEN s.data_as_of>=c.processed_at THEN s.quantity::text END,
  'coupons',CASE WHEN s.data_as_of>=c.processed_at THEN s.coupons::text END,
  'cost',CASE WHEN s.cost_status='complete' AND s.data_as_of>=c.processed_at THEN s.cost_amount::text ELSE NULL END
 ) ORDER BY c.business_date)
 FROM store_day_coverage c LEFT JOIN agg_store_day d USING(store_id,business_date)
 LEFT JOIN agg_store_seller_day s ON s.store_id=c.store_id AND s.business_date=c.business_date AND s.seller_code=sqlc.arg(seller_code)
 WHERE c.store_id=sqlc.arg(store_id) AND c.business_date BETWEEN sqlc.arg(from_date) AND sqlc.arg(to_date)), '[]'::jsonb),
 'groups', COALESCE((SELECT jsonb_agg(jsonb_build_object(
  'group_key',a.group_key,'label',g.label,
  'net',a.net_amount,'quantity',a.quantity,'data_as_of',a.data_as_of
 ) ORDER BY a.group_key)
 FROM bounded_groups a LEFT JOIN dim_product_group g ON g.store_id=sqlc.arg(store_id) AND g.group_key=a.group_key), '[]'::jsonb),
 'targets',COALESCE((SELECT jsonb_agg(jsonb_build_object('from',period_from,'to',period_to,
 'amount',target_amount::text,'validation',validation_status)) FROM bounded_targets
 WHERE store_id=sqlc.arg(store_id) AND seller_code=sqlc.arg(seller_code)
 AND period_from<=sqlc.arg(to_date) AND period_to>=sqlc.arg(from_date)), '[]'::jsonb),
 'group_targets',COALESCE((SELECT jsonb_agg(jsonb_build_object('from',period_from,'to',period_to,
 'amount',target_amount::text,'validation',validation_status,'group_key',group_key)) FROM bounded_group_targets
 WHERE store_id=sqlc.arg(store_id) AND seller_code=sqlc.arg(seller_code)
 AND period_from<=sqlc.arg(to_date) AND period_to>=sqlc.arg(from_date)), '[]'::jsonb)
)::jsonb AS snapshot;
