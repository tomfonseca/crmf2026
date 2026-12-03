-- +goose Up
-- Read model for the available performance/targets prototypes. No demo seeds.
-- Source keys and sales/target rules are mapped and validated in pilot phase 2.
CREATE DOMAIN analytic_decimal AS numeric(14,4)
 CHECK (VALUE <> 'NaN'::numeric);

CREATE TABLE dim_product_group (
 store_id uuid NOT NULL,
 group_key text NOT NULL CHECK (length(group_key) BETWEEN 1 AND 128),
 label text,
 parent_group_key text,
 PRIMARY KEY (store_id,group_key),
 FOREIGN KEY (store_id,parent_group_key) REFERENCES dim_product_group(store_id,group_key),
 CHECK (parent_group_key IS NULL OR parent_group_key<>group_key)
);

CREATE TABLE dim_product (
 product_key bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 store_id uuid NOT NULL,
 source_product_id text NOT NULL CHECK (length(source_product_id) BETWEEN 1 AND 128),
 description text,
 ean text,
 group_key text,
 manufacturer text,
 is_generic boolean,
 active boolean,
 UNIQUE (store_id,source_product_id),
 UNIQUE (store_id,product_key),
 FOREIGN KEY (store_id,group_key) REFERENCES dim_product_group(store_id,group_key)
);
CREATE INDEX dim_product_ean_idx ON dim_product(ean) WHERE ean IS NOT NULL;

CREATE TABLE dim_seller (
 store_id uuid NOT NULL,
 seller_code text NOT NULL CHECK (length(seller_code) BETWEEN 1 AND 64),
 display_name text,
 active boolean,
 PRIMARY KEY (store_id,seller_code)
);

CREATE TABLE fact_sale_item (
 store_id uuid NOT NULL,
 source_row_key text NOT NULL CHECK (length(source_row_key) BETWEEN 1 AND 256),
 source_sale_key text NOT NULL CHECK (length(source_sale_key) BETWEEN 1 AND 256),
 business_date date NOT NULL,
 sold_at timestamptz NOT NULL,
 product_key bigint NOT NULL,
 seller_code text,
 quantity analytic_decimal NOT NULL,
 gross_amount analytic_decimal NOT NULL,
 discount_amount analytic_decimal NOT NULL,
 net_amount analytic_decimal NOT NULL,
 cost_amount analytic_decimal,
 cost_status text NOT NULL DEFAULT 'not_received'
  CHECK (cost_status IN ('not_received','unvalidated','partial','complete','unavailable')),
 status text NOT NULL CHECK (status IN ('sold','cancelled','returned')),
 source_batch_id uuid NOT NULL,
 loaded_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 PRIMARY KEY (store_id,source_row_key),
 FOREIGN KEY (store_id,product_key) REFERENCES dim_product(store_id,product_key),
 FOREIGN KEY (store_id,seller_code) REFERENCES dim_seller(store_id,seller_code),
 CHECK (net_amount=gross_amount-discount_amount),
 CHECK ((cost_status='complete')=(cost_amount IS NOT NULL))
);
CREATE INDEX fact_sale_item_date_idx ON fact_sale_item(store_id,business_date);
CREATE INDEX fact_sale_item_receipt_idx ON fact_sale_item(store_id,source_sale_key);
CREATE INDEX fact_sale_item_batch_idx ON fact_sale_item(source_batch_id);

CREATE TABLE store_day_coverage (
 store_id uuid NOT NULL,
 business_date date NOT NULL,
 coverage_from timestamptz NOT NULL,
 coverage_until timestamptz NOT NULL,
 status text NOT NULL CHECK (status IN ('partial','complete')),
 source_row_count bigint NOT NULL CHECK (source_row_count>=0),
 source_batch_id uuid NOT NULL,
 processed_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 PRIMARY KEY (store_id,business_date),
 CHECK (coverage_until>coverage_from)
);

CREATE TABLE store_dataset_status (
 store_id uuid NOT NULL,
 dataset text NOT NULL CHECK (dataset IN ('sales','products','sellers','targets')),
 status text NOT NULL DEFAULT 'not_received'
  CHECK (status IN ('not_received','received','processed','invalid')),
 validation_status text NOT NULL DEFAULT 'unvalidated'
  CHECK (validation_status IN ('unvalidated','complete','unavailable')),
 last_received_at timestamptz,
 last_processed_at timestamptz,
 reason_code text,
 PRIMARY KEY (store_id,dataset),
 CHECK ((status='not_received' AND last_received_at IS NULL AND last_processed_at IS NULL)
  OR (status<>'not_received' AND last_received_at IS NOT NULL)),
 CHECK (status<>'processed' OR last_processed_at IS NOT NULL),
 CHECK (status<>'not_received' OR validation_status<>'complete')
);

CREATE TABLE agg_store_day (
 store_id uuid NOT NULL,
 business_date date NOT NULL,
 gross_amount analytic_decimal NOT NULL,
 discount_amount analytic_decimal NOT NULL,
 net_amount analytic_decimal NOT NULL,
 quantity analytic_decimal NOT NULL,
 coupons bigint NOT NULL CHECK (coupons>=0),
 cost_amount analytic_decimal,
 cost_status text NOT NULL DEFAULT 'not_received'
  CHECK (cost_status IN ('not_received','unvalidated','partial','complete','unavailable')),
 last_sale_at timestamptz,
 data_as_of timestamptz NOT NULL,
 PRIMARY KEY (store_id,business_date),
 CHECK (net_amount=gross_amount-discount_amount),
 CHECK ((cost_status='complete')=(cost_amount IS NOT NULL))
);

CREATE TABLE agg_store_seller_day (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 store_id uuid NOT NULL,
 business_date date NOT NULL,
 seller_code text,
 gross_amount analytic_decimal NOT NULL,
 discount_amount analytic_decimal NOT NULL,
 net_amount analytic_decimal NOT NULL,
 quantity analytic_decimal NOT NULL,
 coupons bigint NOT NULL CHECK (coupons>=0),
 cost_amount analytic_decimal,
 cost_status text NOT NULL DEFAULT 'not_received'
  CHECK (cost_status IN ('not_received','unvalidated','partial','complete','unavailable')),
 data_as_of timestamptz NOT NULL,
 UNIQUE NULLS NOT DISTINCT (store_id,business_date,seller_code),
 FOREIGN KEY (store_id,seller_code) REFERENCES dim_seller(store_id,seller_code),
 CHECK (net_amount=gross_amount-discount_amount),
 CHECK ((cost_status='complete')=(cost_amount IS NOT NULL))
);

-- No coupon column: receipt counts are not additive across groups/sellers.
CREATE TABLE agg_store_seller_group_day (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 store_id uuid NOT NULL,
 business_date date NOT NULL,
 seller_code text,
 group_key text,
 net_amount analytic_decimal NOT NULL,
 quantity analytic_decimal NOT NULL,
 cost_amount analytic_decimal,
 cost_status text NOT NULL DEFAULT 'not_received'
  CHECK (cost_status IN ('not_received','unvalidated','partial','complete','unavailable')),
 data_as_of timestamptz NOT NULL,
 UNIQUE NULLS NOT DISTINCT (store_id,business_date,seller_code,group_key),
 FOREIGN KEY (store_id,seller_code) REFERENCES dim_seller(store_id,seller_code),
 FOREIGN KEY (store_id,group_key) REFERENCES dim_product_group(store_id,group_key),
 CHECK ((cost_status='complete')=(cost_amount IS NOT NULL))
);

CREATE TABLE store_targets (
 store_id uuid NOT NULL,
 target_month date NOT NULL CHECK (extract(day FROM target_month)=1),
 target_amount analytic_decimal NOT NULL CHECK (target_amount>0),
 revision bigint NOT NULL DEFAULT 1 CHECK (revision>0),
 updated_by uuid NOT NULL,
 updated_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 PRIMARY KEY (store_id,target_month)
);

-- Cycles are explicit. Merely receiving a target does not validate ERP rules.
CREATE TABLE seller_targets (
 store_id uuid NOT NULL,
 seller_code text NOT NULL,
 period_from date NOT NULL,
 period_to date NOT NULL,
 target_amount analytic_decimal NOT NULL CHECK (target_amount>0),
 validation_status text NOT NULL DEFAULT 'unvalidated'
  CHECK (validation_status IN ('unvalidated','complete','unavailable')),
 source_reference text,
 source_batch_id uuid,
 updated_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 PRIMARY KEY (store_id,seller_code,period_from,period_to),
 FOREIGN KEY (store_id,seller_code) REFERENCES dim_seller(store_id,seller_code),
 CHECK (period_to>=period_from)
);

CREATE TABLE seller_group_targets (
 store_id uuid NOT NULL,
 seller_code text NOT NULL,
 group_key text NOT NULL,
 period_from date NOT NULL,
 period_to date NOT NULL,
 target_amount analytic_decimal NOT NULL CHECK (target_amount>0),
 validation_status text NOT NULL DEFAULT 'unvalidated'
  CHECK (validation_status IN ('unvalidated','complete','unavailable')),
 source_reference text,
 source_batch_id uuid,
 updated_at timestamptz NOT NULL DEFAULT statement_timestamp(),
 PRIMARY KEY (store_id,seller_code,group_key,period_from,period_to),
 FOREIGN KEY (store_id,seller_code) REFERENCES dim_seller(store_id,seller_code),
 FOREIGN KEY (store_id,group_key) REFERENCES dim_product_group(store_id,group_key),
 CHECK (period_to>=period_from)
);

-- +goose Down
-- +goose StatementBegin
DO $$ BEGIN
 RAISE EXCEPTION 'dash_read_model is irreversible; deploy a forward migration';
END $$;
-- +goose StatementEnd
