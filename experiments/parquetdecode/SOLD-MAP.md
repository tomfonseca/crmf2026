# Experimental Parquet → confirmed sold-subset mapping

`MapLinxSold(ctx, wholeImmutableReaderAt, size, sha256, expectedFilial,
timezone, trustedSourceMetadata) (MappedSales, error)` is a **synthetic laboratory
binding**, version `linxbig-parquet-sold-lab/v1`. Not a protocol/schema approval,
reader supervisor, upload handler or runtime activation. Do not import it into
API/ingest. Root module dependencies remain unchanged.

## Fixed candidate physical layout

Order is exact. No generic field selectors/renaming/normalization from a payload.

| Column | Parquet physical/logical profile | Nullable |
| --- | --- | --- |
| filial_id | unannotated INT32 | no |
| movment_id | unannotated INT64 | no |
| numlanc | unannotated INT64 | no |
| data_hora | unannotated BYTE_ARRAY, max19 bytes, source local DATETIME(0) text | no |
| quanti_uni | unannotated INT32 | no |
| preco_cad | INT64 DECIMAL(11,2) | no |
| valor_tot | INT64 DECIMAL(11,2) | yes |
| oper | unannotated INT32; source int8 range checked before narrowing | no |
| e_s | unannotated BYTE_ARRAY, max4 bytes | no |
| apagado | unannotated BYTE_ARRAY, max4 bytes | yes |
| cancelado | unannotated BYTE_ARRAY, max4 bytes | yes |
| produto_id | unannotated INT32 | no |

`e_s` → source `E_S` is an **explicit lab alias**, not case-insensitive source
matching. Source SQL/profile remains [candidate subset v1](../../connectors/linxbig/sold-subset/v1/README.md)
with `parquet_wire_approved: false`. This laboratory profile does not approve an
ERP writer or logical timestamp/UTF8 annotations; it cannot infer UTC or shift
store civil dates. Source declaration is checked by actual `soldmap.New` before
payload I/O, but may be fabricated: it is not live catalog/role/admission proof.

## All-or-error pipeline

1. Same mandatory actual Linux worker isolation as `Inspect`, never an env flag
   alone. Validate trusted declaration and whole-object framing/hash.
2. Share the existing physical validator: schema/order/nullability, metadata and
   page/count/span/codec budgets; decode every column. Definition levels place
   NULLs at their original row positions; compact nonnull arrays are NOT rows.
3. Collect owned bounded strings only for this call. INT64 decimal unscaled
   values become exact scale2 text, never float/rescale/round. No returned slices
   reference Arrow scratch arrays. `Inspect` remains count-only and does not
   collect values or inherit this smaller row limit.
4. Pass named cells to actual `soldmap.MapValues`, then actual
   `salesbatch.Summarize`. Return Items+Summary+physical/declaration/time-rules
   fingerprints ONLY if the entire input succeeds. Duplicate source row keys and
   aggregate overflow fail through the canonical summarizer.

At most5000 physical rows,12 columns and1MiB aggregate collected text, plus existing
physical/page/read budgets and hard worker limits. Collection allocates only
within row/field caps; cooperative context3s also covers mapping. It does not
preempt blocked I/O/library codec CPU, or survive OOM/process kill. Same
unsupported-swap warning/soft GOMEMLIMIT limitations as the decoder README.

- Physical/hash/schema/page/precision errors: `ErrInvalid` + zero result.
- Isolation/I/O/context/unavailable worker: `ErrUnavailable` + zero result.
- Source mapping/unsupported state/canonical duplicate or aggregate overflow:
  `errors.Is(err, ErrMapping)` and the sanitized underlying typed cause, with
  **zero result**, even after previously valid rows. No source IDs/values in errors.
- Empty physical input fails mapping; it is not a successful known zero-sales day.

A source file mixing sold and unsupported states **fails as a whole**. It is not
silently filtered to manufacture an approved complete batch. Caller conserves
all original raw on every error; this function does not write/repair/delete or
move it to quarantine. Seller/group stay nil unknown; canonical cost stays
NULL/unvalidated. Signed/zero product references remain source references, never
fabricated catalog rows/principals. Negative sale values are not inferred returns.

Public integration tests generate synthetic Parquet in memory and run the actual
physical decoder and mapper in real bounded Linux workers. Literal sums/keys/
civil dates, nullable/batch/group edges, late failures, extrema and errors are
checked. A separate actual Parquet fuzz path compares against independent
big.Int/big.Rat arithmetic, including source precision and destination bounds.
This is NOT real ERP Parquet evidence, full conformance/no-PII proof, production
supervisor/IPC/quarantine persistence, approved full mapper/other states,
source-coherence/coverage/deletion authority, historical entitlement, loading,
agent/spool or coordinated recovery. Those boundaries remain unchanged.
