# Candidate Linx Big sold-core projection v1

`CheckMetadata(SourceMetadata)` → opaque CheckedShape;
`New(expectedSourceFilial int32, timezone string, shape CheckedShape)` → immutable Projector;
`Project(Row)` / `ProjectValues(columnNames, nullableTextCells)` → Candidate or zero+static error. **Pure candidate kernel, NOT a
complete ERP mapper, public/wire schema, source reader or production conformance
approval.** No I/O, clock-derived decision, new identity, lookup/adoption, retry,
SQL, custody, quarantine persistence, upload or destination selection.

## Existing evidence, not invented column semantics

Authorized local saved metadata confirms these selected movment columns:
filial_id/int32 NOTNULL, movment_id+numlanc/signed bigint NOTNULL,
data_hora/DATETIME(0) NOTNULL, quanti_uni/signed int32 NOTNULL,
preco_cad/DECIMAL(11,2) NOTNULL, valor_tot/DECIMAL(11,2) NULL,
oper/signed tinyint NOTNULL, E_S/char1 NOTNULL, apagado+cancelado/char1 NULL.
PK is (filial_id,movment_id); coupon candidate key is (filial_id,numlanc).
Private metadata/artifacts stay private; public tests contain synthetic values
only. No new ERP query or real-row reconciliation was performed here.

Row preserves nullable net and flags with pointers. Other fields are typed by
that observed profile; **types are NOT proof of required-field presence or safe
SQL/Parquet decoding**. Future adapter must verify actual metadata/drift, NULLs,
range and presence BEFORE constructing Row: never truncate/cast an arbitrary
int64 to int32/int8 or use JSON missing-field zeros. This module does not inspect
runtime schema, decode a wire body or certify an extraction projection.

Constructor captures the EXPLICIT expected source filial by value and the pinned
storetime parser. No source filial default; any signed int32 can be represented,
including explicit0/negative, without rewriting source identity. It does not
mean those installations exist or may upload. Foreign filial is rejected before
interpreting money/time and does not mutate/adopt the binding. Config/row must
come from the trusted adapter, not the upload choosing a scope. Nil/zero Projector
and missing/unsupported timezone error; only approved pilot America/Sao_Paulo is
supported. Destination tenant/store/device/user/live policy remains server-side.

## Named source values → checked core mapping

ProjectValues binds exactly the11named cells, rejecting missing/extra/duplicate/
unknown names and unequal cell counts. Order may differ if names stay paired;
no positional guesses. This is an INTERNAL textual source adapter, not a JSON/
Parquet/wire decoder or SQL connection implementation. Metadata must still come
from the real authorized capture; CheckedShape cannot attest the provided cells.

SQL NULL is nil, NEVER the string NULL. Every nonnullable integer/date/price/ES
must be present. Integer text is canonical signed decimal (no plus/leadingzeros/
negativezero/fraction/exponent/whitespace),≤20bytes; ParseInt bits32/64/8 checks
source ranges BEFORE narrowing. Filial must match the immutable expected binding
before other values are interpreted. Missing integer is not0. Nullable net/flags
stay nil through the adapter, then the core handles them explicitly as errors/
outside-profile, never knownzero or inferred cancelled/returned.

Price/net follow the pinned DECIMAL(11,2) lexical subset; DATETIME must be19bytes
before the pinned resolver validates sold rows. ES/flags are exactly one valid
UTF8 rune≤4bytes when present; unexpected states still error in the core. This
strict profile may reject valid SQL lexical variants/empty CHAR values; it does
not silently normalize them. No cells/slices/mutable pointers retained, effects,
row skipping or partial Candidate; original raw must remain conserved elsewhere.
An actual driver must provide decimal/time text consistently (e.g. not convert
DATETIME to time.Time and accidentally serialize RFC3339) and validate metadata
for its own active capture. No live source-reader/privilege/isolation guarantee.

Private verification replays only authorized saved ERP pages through this actual
API and compares counts/coupons/exact amounts to separately saved SQL aggregates.
All other states remain explicit outside-profile, raw artifacts preserved. It
is real saved evidence, NOT fresh SQL/snapshot or full mapper/pipeline acceptance.
Only synthetic rows enter public tests/CI. Current live-source work is blocked
by [original datadir visibility](https://github.com/tomfonseca/crmf2026/issues/71):
host config is visible again, but recorded fresh-bind/container anchors differ
from the original host tree; no source repair/empty-DB inference. This is a
runtime observation, not a permanent availability declaration;
functional approval remains [70](https://github.com/tomfonseca/crmf2026/issues/70)
and [historical CMV57](https://github.com/tomfonseca/crmf2026/issues/57).

## Mandatory declaration guard — not source attestation

New requires a nonzero CheckedShape issued by CheckMetadata; no unchecked/bare
constructor or serialized-profile adoption. Zero shape returns nil+ErrShape.
The guard is pure/no I/O: it checks a DECLARATION supplied by the trusted adapter,
not the actual live catalog. Anyone can fabricate matching input metadata; this
is not cryptographic/source attestation, pairing, authorization or server identity.

SourceMetadata describes ONLY the 11 selected projection columns, NOT the full
ERP table/SELECT*. Exact database gerente/table movment, one of each pinned name,
COLUMN_TYPE including MariaDB display widths/case/signedness, IS_NULLABLE YES/NO,
and PRIMARY nonunique0 ordinals1filial_id/2movment_id are required. Missing/extra/
duplicate/unknown fields, type/precision/scale/NULL/PK changes error+zero shape.
Even a compatible SQL display-width/type spelling change needs explicit review;
no normalization/fallback or silently broader projection. Metadata row arrival
order may differ; this is NOT proof of a positional SELECT/wire column order.

ShapeVersion linxbig-sold-shape/v1 fingerprint is SHA256 of ASCII fields followed
individually by NUL: domain CRMF/linxbig-sold-shape/v1, database, table, then each
(name,type,nullable) triple sorted by exact column name byte order, then PRIMARY,
filial_id,movment_id. Independent Python golden (315bytes):
`dc7a9ded7925dc34f1801c566b11e85940c67d0b769d8695cf6d34ab95ec3b60`.
Unrecognized strings cannot enter that hash; zero shape SHA256() is empty.
Candidate.SourceShapeSHA256 carries the accepted DECLARATION fingerprint, not
raw digest/snapshot/receipt/coverage/source epoch/proof of successful processing.

CheckMetadata does not mutate/retain caller slices. Caller keeps inputs immutable
during the call; subsequent mutation cannot change the captured declaration.
An old CheckedShape is NOT automatically invalidated after source drift: no TTL,
watch, session identity or clock lookup. Future adapter must fetch/check actual
metadata for its authorized capture BEFORE decoding/casting and detect session/
schema drift, not reuse an old fixture/token as proof. Required metadata-field
presence/ranges must be decoded by that adapter too. Row presence/NULL/range,
charset/collation, engine, indexes beyond PRIMARY, query plan/role/isolation,
actual SELECT list/bytes and SQL/Parquet privacy are not certified by this guard.
The real table has OTHER columns; rejecting extras in the declaration does not
prove that another reader never selected/wrote extra sensitive bytes.

## Strict supported subset and zero-on-error

Only Oper2or3, ES exactly uppercaseS, Apagado nonNULL uppercaseN, Cancelado
nonNULL uppercaseN are projected. **Every other state is ErrOutsideProfile**,
not empty success, automatic non-sale, returned/cancelled classification or a
command to discard raw rows/delete old facts/seal a complete generation. This
kernel cannot process an entire raw window containing all other states yet.
Actual SQL collation/CHAR padding may treat casing/spacing differently: unexpected
bytes fail this strict profile rather than claiming full SQL predicate equivalence.

PrecoCad/ValorTot require profile `^-?(0|[1-9][0-9]{0,8})\.[0-9]{2}$`, exactly
two fractional digits and≤13bytes. SourceNULL/extra decimals/format differences
error, even if a more general mathematical helper could normalize them losslessly.
This is not a claim that every rejected lexical form is an invalid SQL decimal;
no driver/wire serialization contract is approved. No fallback to preco_unit,
current price, cost,0 or another field. Quantity preserves source integer/sign.

Calls existing storetime and salesbatch.DeriveAmounts. Time/amount errors propagate
with ZERO Candidate, not normalized dates, rounded/clamped amounts or partial
keys/values. Storetime preserves local civil date and rules digest; original source
Row/raw receipt must still be retained by caller, including price/net/flags.
No cost/status/seller/cashier or historical dimension rule is inferred.

## Stable source keys, not authority or destination identities

Candidate contains Version, SourceShapeSHA256, SourceRowKey, SourceSaleKey,
When and Amounts only.
Key encoding candidates:
- `linxbig/movment/<signed filial>/<signed movement>`
- `linxbig/coupon/<signed filial>/<signed numlanc>`

Negative/zero/max/min signed keys remain exact. Date/value corrections preserve
the original identity; same coupon number in another source filial differs.
No clock/date/value/arrival/UUID/hash is used to replace the source PK. Keys are
scoped only in the SOURCE namespace, not globally unique tenant identities or
proof of live binding. Mapper Version is separate from key contents. Registry/
versioned SQL/raw-contract adoption is still pending; no implicit key rewrite.

Candidate deliberately is **NOT salesbatch.Item**: it does not invent product,
seller/group, status disposition, destination or historical bindings needed by
the full mapper. Do not fill missing fields with fake identities to make a load
pass. No ObservedPart/coverage/generation/ordering/replay/delete permission.

## Evidence and remaining work

Tests through public APIs cover expected store match/mismatch/no adoption,
strict states/nullable flags/net/profile, time gaps/folds/zero dates, exact money,
output overflow, signed IDs/int32 quantity limits, duplicate source coupon numbers
across stores, stable identity after date/value changes and explicit negatives/
zeros. Fuzz oracle uses independent safe integer cents arithmetic for full int32
quantities with fixed synthetic price1.25, signed64 key round-trips and scope/
operation errors; not exhaustive raw/schema/financial128bit fuzz/capacity proof.
Metadata tests cover missing/extra/duplicate/type/NULL/PK drift, immutable captured
declarations, mandatory constructor gate and independent canonical hash. Additional
metadata fuzz exercises permutations/no input mutation/single-field drift through
public APIs, not a live-source/schema-race/DDL/decoder certification.

```sh
go test -count=20 ./internal/linxbig/soldcore
go test ./internal/linxbig/soldcore -run '^$' \
  -fuzz FuzzTypedSoldCorePreservesScopeKeysAndIntegerSourceArithmetic -fuzztime=20s
```

Remaining: approved SQL/privacy allowlist/versioned raw schema/actual-source metadata reader and freshness/drift integration,
Parquet/driver adapters, unclassified states/returns/partial cancellations,
product/dimensions/seller-vs-cashier evidence/functional decisions70 and CMV57, live identity/policy/admission,
registry/source generations/coherent capture/quarantine/worker/atomic facts and
old+new grain reaggregation. CMV remains unavailable pending official reference;
no fallback. Pure projection agreement is NOT actual ERP pipeline acceptance.
