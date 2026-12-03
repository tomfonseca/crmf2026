# Exact DECIMAL validation in the isolated physical decoder

This extends the **experimental nested module only**. No root runtime dependency,
wire/announcement, ERP mapper, API, worker supervisor or data load was added.
The schema policy is trusted server configuration, never an uploader selector;
caller must keep it and the whole source object immutable for the call.

## Explicit admitted policy

New Field types and required fields:

| Type | Physical storage | Precision/scale | Extra bounds |
| --- | --- | --- | --- |
| DecimalInt32 | INT32 | P1..9, S0..P | MaxValueBytes/TypeLength must0 |
| DecimalInt64 | INT64 | P1..18, S0..P | MaxValueBytes/TypeLength must0 |
| DecimalBytes | BYTE_ARRAY | P1..38, S0..P | MaxValueBytes1..16, TypeLength0 |
| DecimalFixed | FIXED_LEN_BYTE_ARRAY | P1..38, S0..P | exact TypeLength1..16, MaxValueBytes0 |

DECIMAL annotation precision/scale must exactly agree with policy; fixed physical
width must also agree. A fixed width must represent its FULL declared precision:
10^P≤2^(8×width−1), checked with integers, not logarithms/floats. Plain primitive
policies still require no logical annotation and zero decimal-only parameters;
there is no silent promotion of arbitrary INT64/bytes to money.

Each actual decoded **nonnull** value is checked, not just the footer/schema.
Numeric representation is signed integer N with decimal interpretation N×10^-S.
Require |N|<10^P. INT32/64 are read in their integer types; private per-column
big.Int scratch handles signed-min without overflowing an int64 negation.
BYTE_ARRAY/fixed data is signed **big-endian two's complement**, length bounded
BEFORE big.Int allocation. Empty variable-byte encoding is invalid, not zero;
redundant sign extension is admitted within the explicit length limit. Fixed
width is exact. No float/round/clamp, guessed scale, string-to-float conversion,
rescale, multiplication or sums are performed on values.

Result remains physical Rows/Columns/RowGroups/Bytes/SHA256 ONLY. Values are
validated and discarded, not exposed or mapped to numeric(14,4). All-null physical
rows remain rows, not known-zero monetary values. Scale/sign does not classify a
sale as return or decide CMV. Schema+count agreement is still NOT ObservedPart,
source completeness, identity/entitlement, historical valuation or authority to
replace/delete/reaggregate facts.

## Evidence and limitations

Generated **real Parquet files with synthetic values** cover all four storage
forms, positive/negative/zero, int32/int64 limits, signed-min, binary64 precision
boundary, exact ±(10^38−1) and ±10^38 overflow, one-byte/two-byte signed encodings,
endianness traps, nullable/all-null rows and the128 batch edge. P38 hex vectors were
independently computed with Python int.to_bytes(signed=True), not from decoder
output. Policy/schema mismatches and impossible fixed width fail; a counted I/O
probe independently proves malformed policy does not touch the reader (a panic
probe alone could be hidden by the library's recovery and would not prove this).

Behavioral red retained: after adding DECIMAL metadata policy but before value
validation, a valid hashed page containing unscaled+256 under DECIMAL(2,1) was
wrongly admitted. The new signed integer check refuses it. This is a deliberately
constructed experimental bug, NOT an ERP record/incident or an Arrow defect.

The fuzz target constructs actual Parquet bytes per input, runs public Inspect,
and compares acceptance with an independent decimal STRING DIGIT COUNT oracle
for signed int64 values encoded in16byte signed binary storage. It exercises
BYTE_ARRAY and fixed forms/P1..38/S0..P. P38 magnitude boundaries beyond int64 are
literal corpus tests, NOT exhaustive128bit fuzz. Synthetic files only; no source
connection/secret/installation volume. Invalid result must be zero/error.

All prior footer/page/read budgets and actual cgroup/UID/capability/no-new-privs
checks remain mandatory.16byte values/P38 bound our arithmetic allocations; they
do NOT bound every third-party allocation before policy checks. Keep external
networknone/read-only/RAM/CPU/pids/tmpfs/wall-time bounds. Recover cannot catch
OOM/process kill; no general DoS/parser-conformance/capacity certification. No
production supervisor or handling of missing child response has been added.

Normal tests execute fuzz SEEDS only. For actual fuzzing compile the nested module
with `go test -c -fuzz=FuzzDecimalSignedMagnitudeThroughActualParquet` and run that
binary in the same documented container profile (explicit experiment opt-in,
GOMEMLIMIT96MiB) with an external `timeout --kill-after=2s 75s` and:

```text
-test.run=^$ -test.fuzz=^FuzzDecimalSignedMagnitudeThroughActualParquet$
-test.fuzzcachedir=/tmp/fuzzcache -test.fuzztime=20s
-test.parallel=1 -test.timeout=60s
```

Profile source limits are conservative experiment bounds, not approval of every
SQL DECIMAL precision or chosen upload representation. Still pending: authorized
raw SQL/schema/driver mapping and privacy allowlist, integration of exact
destination rescaling/arithmetic, statuses/keys/duplicates/date linkage.
The pure [DeriveAmounts helper](../../internal/salesbatch/README.md) now implements
lossless numeric(14,4) rescaling/price×quantity/discount/overflow checks on named
text operands; it is NOT linked to this decoder, its registry or a raw mapper.
Still pending:
registry/policy/generations/quarantine/loading. Cost/CMV action57 remains separate;
no cost/history rule or current-cost fallback was inferred.
