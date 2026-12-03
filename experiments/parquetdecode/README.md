# Experimental physical Parquet decoder — scratch workers only

**Nested module, not a production mapper/worker.** Root `go test ./...` and normal
server/agent builds do not include this module. No runtime API, migration, CLI
consumer or approved ERP wire schema was added. All test data is synthetic.
A separate [fixed Linx sold-subset laboratory bridge](SOLD-MAP.md) now connects
physical decode to actual canonical mapping; it is not runtime/schema approval.

## Interface and admitted profile

`Inspect(ctx, wholeImmutableReaderAt, size, sha256, trustedFields)` returns physical
Rows/Columns/RowGroups/Bytes/SHA256 only. Expected fields are server-side policy,
NOT selectors supplied by an uploader. It opens no payload path, makes no writes,
retains no source, returns no values/identities and does not retry.

Source must expose the **whole immutable object**. Preflight reuses the root
parquetenvelope package: exact size/hash/EOF and bounded PAR1/footer span. Then
ArrowGo18.7 reads the metadata and actually decodes every admitted primitive column
in batches128, including optional/null definition levels. Decoded counts must
match column/row-group/file metadata; file NumRows is NOT copied as the result.
Hash and count do not establish source coherence or snapshot continuity.

This candidate admits only flat, non-repeated INT64/INT32/BOOLEAN/BYTE_ARRAY
with exact name/order/physical type/nullability; these plain types remain
**unannotated**. Explicit [bounded DECIMAL profiles](DECIMAL.md) now also admit
INT32/INT64/BYTE_ARRAY/FIXED_LEN_BYTE_ARRAY with exact precision/scale/storage. Names/counts/paths in
schema and row-group column metadata must agree. Max16 fields,32 row groups,
1million physical rows,4096bytes per byte-array value. MaxValueBytes must be
explicit for bytes; no default widening. No FLOAT/DOUBLE/INT96, logical
date/timestamp/UTF8 annotations, nested/repeated or arbitrary extra columns.
DECIMAL has its own1..38 precision/scale/physical-width restrictions and checks
EVERY decoded nonnull value as a signed exact integer, never via float. It does
not rescale/round/multiply/sum or construct canonical amounts. This does **not
yet represent the real Linx raw schema**.

External column file paths, data regions outside the file/footer, overlapping
column/row-group byte spans, conflicting metadata counts and unsupported codecs
are refused. Data-key duplicates in disjoint physical regions are NOT detected:
business keys and mapping are a later validation layer. Auxiliary metadata/index
or orphan bytes are not exhaustively validated; this is not full Parquet conformance
or proof that the file contains no personal information anywhere in its bytes.

Admitted codecs: UNCOMPRESSED/SNAPPY/GZIP/ZSTD. Arrow read props limit compressed
page bodies to1MiB and uncompressed page bodies to4MiB. Declared chunk decoded
size≤8MiB, declared total≤32MiB. These metadata budgets are checked but are not
trusted as the sole allocator bound. Per-call read budget4×fileSize+1MiB after
preflight; internal context3s is cooperative between reads/batches, not preemption
of metadata parsing, codec CPU or an arbitrary blocked ReaderAt.

## External isolation is mandatory, not an optional flag

Third-party footer initialization runs **before** semantic schema checks and may
allocate/panic. The library checks actual Linux UID65532, zero effective caps,
NoNewPrivs, cgroup-v2 memory.max≤256MiB, pids.max≤128, CPU quota≤1core, and explicit
`CRMF_PARQUET_DECODE_EXPERIMENT=1`. A flag alone is insufficient. A test with
memory.max384MiB is rejected before touching its reader; normal processes refuse.

The parent harness additionally requires no network beyond loopback, rootfs
read-only, /tmp tmpfs and fixed /suite invocation, with external TERM/KILL wall
bounds. GOMEMLIMIT96MiB is soft, **not** the hard memory limit. Kernel warnings
about unsupported swap limits are retained; no no-swap/capacity guarantee.

Recover sanitizes ordinary library panics but cannot recover fatal OOM/process
kill. Harness propagates nonzero exit/timeout as failure, never an empty successful
inspection. A future production supervisor must enforce per-job isolation/deadline
and treat missing/uncertain output as error while preserving the original raw.
That supervisor, IPC protocol and production security review are NOT implemented.
Do not invoke this decoder inside API/ingest or on installation files.

## Evidence and boundaries

Tests call the public function in real bounded Linux containers. Known-good files
include the root synthetic277byte fixture (two int64 values11/22), multi-column/
nullable files crossing the128 batch edge, two row groups, all four admitted
codecs and an empty file. Empty means0 physical rows, never complete zero sales.

Corruptions are deliberately generated in test-owned bytes: extra row-group
column, row-group reuse of the same byte span, forged counts including counts
smaller than actual pages, external paths, bad offsets/size budgets, bad metadata/
pages with matching recomputed hashes and schema mismatches. Two behavioral reds
were preserved: extra metadata columns were initially ignored, and overlapping
row groups could initially inflate the count. Both are now rejected. These were
**experimental implementation bugs with synthetic inputs, not ERP incidents**.

Page-budget fixtures exercise an actual >1MiB uncompressed body and a small GZIP
body expanding beyond4MiB. Reader failures are sanitized and return zero. This is
a bounded corpus, not exhaustive hostile-input fuzzing/DoS certification. There
is no actual OOM/host-loss recovery claim or benchmark/capacity acceptance.

The Inspect result is not an ObservedPart: no registry partID↔batchID binding,
live authorization/history, approved complete schema/version/mapper or coherent
source-generation proof. Inspect remains physical/count-only, with no canonical
row keys, deduplication, mapped values/arithmetic/statuses/local-date conversion.
Physical DECIMAL validation is not approved historical CMV. The separate lab
bridge below composes canonical checks/time helpers, not a production consumer.
The [storetime resolver](../../internal/storetime/README.md) implements strict
pilot civil-time conversion/gap/fold rejection. The lab bridge calls it through
the mapper; Inspect does not. Neither approves a Parquet datetime annotation.
No SQL ERP, actual collection, load, keys, deployment or persistent migration.
The [MapLinxSold lab bridge](SOLD-MAP.md) separately collects at most5000 rows/
1MiB text under the same physical/isolation checks and calls actual soldmap and
Summarize. Errors return zero, not partial Items; unsupported states fail the
whole input and caller preserves raw. Its explicit e_s→E_S alias, INT64
DECIMAL(11,2) and plain-byte local time are synthetic lab choices, not approved
ERP Parquet encoding. Inspect remains count-only with its existing wider limits.
Production supervisor/IPC/quarantine and complete-rule/source binding are still
missing. Historical CMV reference and commercial lookback remain separate;
coordinated recovery stays10.

## Reproduce from the repository root

Uses the existing LOCAL fixture image, resolved to its image ID with pull=never;
starts no database. No secrets, source/datadir mounts, ports or Compose.

```sh
(cd experiments/parquetdecode && \
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go test -mod=readonly -c \
  -o /tmp/parquet-decode.test .)
image=$(docker image inspect crmf-pilot-pg-fixture:16 --format '{{.Id}}')
docker run --rm --pull=never --network none --read-only \
  --user 65532:65532 --cap-drop ALL --security-opt no-new-privileges \
  --memory=256m --cpus=1 --pids-limit=128 \
  --tmpfs /tmp:rw,nosuid,nodev,noexec,size=32m,mode=1777 \
  --env CRMF_PARQUET_DECODE_TEST_COUNT=20 \
  --mount type=bind,src=/tmp/parquet-decode.test,dst=/suite,readonly \
  --mount "type=bind,src=$PWD/tests/integration/parquet-decode.sh,dst=/harness,readonly" \
  --entrypoint /bin/bash "$image" /harness /suite
```

Module/dependencies are isolated here. Root go.mod/go.sum were not modified by
this increment. Cached brotli1.3.0 is pinned instead of attempting an offline
lookup of Arrow's older transitive version. Source/binary vulnerability scans
must explicitly include this module; a root-only scan is insufficient.
