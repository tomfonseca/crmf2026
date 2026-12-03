# Canonical mapping of the confirmed Linx sold subset

`New(expectedFilial int32, timezone string, metadata soldcore.SourceMetadata)`
checks a **declaration** of twelve selected `gerente.movment` columns: the exact
[soldcore](../soldcore/README.md) eleven-column profile plus
`produto_id int(11) NOT NULL`. Database/table/primary key/type/nullability drift,
extras/duplicates/missing fields fail closed. Metadata order may differ, never
PK ordinals. No caller slices are retained.

`(*Mapper).MapValues(names []string, values []*string) (Mapped, error)` validates
paired names/cells, calls the actual checked core, validates canonical signed
INT product text **before narrowing**, and returns an actual `salesbatch.Item`:

- Stable movement/coupon source keys, exact quantity/gross/discount/net, pinned
  civil date and unique UTC instant from the core. Only its strict sold predicate
  produces `Status: "sold"`. Negative sale values are not inferred returns.
- `ProductID = linxbig/product/<expected-source-filial>/<signed-produto_id>`:
  **source reference**, not a destination UUID or resolved catalog row. Explicit
  zero/negative IDs are preserved, not treated as SQL NULL or asserted nonexistent.
  Missing/NULL/overflow/noncanonical text fail with zero output. No fake product
  dimension is inserted to satisfy a future foreign key.
- Seller/group remain **nil unknown**, not inferred from cashier/source user or
  the current product hierarchy. This cannot assign personal dashboard sales.
- Actual `salesbatch.Summarize` accepts these Items; costs remain NULL/unvalidated
  and unknown seller/group buckets stay unknown. Coupons remain nonadditive
  across chunks; source-row deduplication is still required beyond this function.

`Mapped` carries version `linxbig-sold-map/v1`, source declaration fingerprint and
pinned time-rules fingerprint. SHA256 input: ASCII `CRMF/linxbig-sold-map/v1\0`,
32 decoded bytes of the core declaration hash, then ASCII
`\0produto_id\0int(11)\0NO\0`. Independent Python hashlib golden:
`1d8041624061a515f31c63961c93c3179ec1a8657aa06b02f07a1959a47b077b`.
This is **not attestation**: declarations may be fabricated and old objects do not
recheck source/session freshness. All failures return zero, no partial Item;
unsupported states are errors, not empty success or permission to drop/seal them.
Caller retains raw evidence separately and keeps input cells immutable in-call.

## Evidence and limits

Public tests contain synthetic data only: metadata drift, source scope and named
column permutations, integer bounds/NULL/zero, DST, shared coupons, negative sold
values, identity-preserving corrections and actual canonical aggregation.
Product text fuzz uses an independent ASCII+big.Int oracle. Private authorized
saved pages have also been replayed through this twelve-column constructor,
`MapValues` and actual `Summarize`: counts/coupons/exact totals matched conserved
independent native SQL references in three stores; source product references
matched exactly, unknown seller/group/cost stayed unknown. This is **saved-real
replay**, not fresh coherent source capture or production pipeline acceptance.

A separate private bounded live one-day diagnostic has now checked actual driver
named nullable values and catalog after the first SELECT holds table metadata
lock, with every page and independent native aggregate in the **same read-only
RR transaction per store**. Actual canonical summaries matched in all three
stores. Unsupported raw states were durably retained, never silently discarded.
The [versioned candidate SQL/profile](../../../connectors/linxbig/sold-subset/v1/README.md)
fixes only this selected subset; public contract tests use synthetic values and
private evidence compares exact query shapes ignoring insignificant spacing.
This live static-copy evidence does NOT certify concurrent mutation behavior,
long-window MVCC/undo/capacity budgets, unprivileged reader role or full coverage.

The nested [MapLinxSold Parquet laboratory bridge](../../../experiments/parquetdecode/SOLD-MAP.md)
now composes real physical values/NULL positions, this mapper and Summarize with
synthetic fixtures only. It rejects the whole input on any unsupported/invalid
row or late failure, not partial Items. No root Arrow dependency, approved ERP
Parquet encoding, supervisor/IPC/quarantine persistence or runtime activation.

This is only a partial mapper, not the full item6 contract: other operations,
returns/partial cancellations, seller/group history and historical CMV still need
homologation. No I/O, SQL, catalog lookup, Parquet binding, privacy attestation,
raw/wire contract, live authorization, destination selection, persistence,
quarantine supervisor, coverage/deletion permission or runtime activation.
No analytical data is loaded. Remaining items7/8/9/10 are not absorbed here.
