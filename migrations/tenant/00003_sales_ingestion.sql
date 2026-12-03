-- +goose Up
-- Original textual rows (including unsupported states) and the processing
-- result are retained together. A batch is not a coverage/deletion authority.
CREATE TABLE ingested_sales_batches (
 batch_id uuid PRIMARY KEY,
 store_id uuid NOT NULL,
 source_filial integer NOT NULL,
 source_sha256 text NOT NULL CHECK(source_sha256 ~ '^[0-9a-f]{64}$'),
 announcement jsonb NOT NULL,
 raw_rows jsonb NOT NULL CHECK(jsonb_typeof(raw_rows)='array'),
 report jsonb NOT NULL,
 processed_at timestamptz NOT NULL DEFAULT statement_timestamp()
);
CREATE INDEX ingested_sales_batches_store_idx ON ingested_sales_batches(store_id,processed_at);
-- +goose Down
DROP TABLE ingested_sales_batches;
