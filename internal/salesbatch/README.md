# Exact canonical sale arithmetic and chunk summaries

This package is a pure library, **not a production ERP mapper or ingestion path**.
No source connection/I/O/clock/admission/IDs/retries/writes. All fixtures synthetic.

## DeriveAmounts

`DeriveAmounts(AmountInputs{Quantity, UnitListPrice, Net})` returns
`Amounts{Quantity, Gross, Discount, Net}` with exactly4 fractional digits, or
zero + static ErrAmounts. Inputs are deliberately named mathematical operands,
not an upload/raw-ERP contract. The mapper must select and validate authorized
columns/SQL precision/schema first, retain their originals and handle SQL NULL;
empty/missing/NULL text is NOT replaced with0. No column lookup/fallback here.

Gross = unit list price × quantity; Discount = Gross − supplied Net. All arithmetic
is exact big.Rat/integer arithmetic, never float/FloatString/round/truncate/clamp.
Each OUTPUT must fit numeric(14,4), ±9999999999.9999, with zero remainder on exact
rescaling. The existing canonical amount formatter provides the common bound.
Any invalid operand/inexact output/overflow returns ZERO, not partial fields.
No currency conversion, cost, status/classification, identity or coverage inference.

Source lexical profile is intentionally bounded: optional minus, canonical integer
(no extra leading zeros), optional dot+1..38 decimal digits; at most38 significant
unscaled coefficient digits, scale≤38, string≤79bytes. Required zero before the
point is not a precision digit for a pure fraction. Scientific notation/plus/
whitespace/comma/NaN/Inf/non-ASCII are refused. This bound is NOT evidence of a
particular SQL source type/scale and does not replace Parquet DECIMAL validation.
Higher precision input requires explicit extension, not silently dropping digits.
Per-call operands/intermediates are bounded; this is not a service capacity limit.

UnitListPrice is NOT a stored output. It can have extra source precision if its
product is exactly representable. Example synthetic: quantity10000 × price0.33333
→3333.3000 is exact; quantity3 × same price →0.99999 is refused, not rounded to1
or0.9999. Extra trailing fractional zeros can disappear losslessly; nonzero
remainders cannot. Wide (>int64) intermediate coefficients are valid when final
outputs fit. Source evidence must still be kept by the caller.

Negative values/discounts/zero quantities are arithmetic values, not automatic
returns or exceptional records to filter/clamp. Known explicit zeros remain
zeros; absence/unknown values error. Signed zero has mathematical canonical0.
A mapper still must decide statuses and diagnose/quarantine errors rather than
silently skipping rows and declaring a generation complete. CMV stays unknown.

## Summarize and the UTC envelope

Summarize validates already-mapped records, duplicates/equation/bounds and produces
CHUNK aggregates. Coupons are not additive across chunks/sellers/groups; no
empty input/summary proves a complete known-zero source day. Cost remains nil/
unvalidated. Amounts can be copied into Item only after a real mapper validates
identity/keys/status/source and resolves time; there is no automatic admission.

The source business_date profile remains2000..2100. sold_at is an INSTANT, not a
civil year: it may land in the previous/next UTC year due to store offset. Its
bounded absolute envelope is [1999-12-31T00:00:00Z,2101-01-02T00:00:00Z), allowing
at most24hours beyond the outer civil edges, not whole extra years. Comparison
is by absolute instant, not the input offset's year. This is ONLY a domain guard;
it does not prove store/date correspondence or change the commercial lookback.
Future mapper must bind the actual store zone/date and preserve the source.

A test-only composition uses storetime + DeriveAmounts + Summarize to check
local April30→UTC May1, same-coupon dedup, negatives and unknown cost/seller/group.
A behavioral red caught the previous summary guard rejecting a valid synthetic
2100-12-31 Sao Paulo sale whose UTC falls on2101-01-01. Guard fixed with the
bounded envelope above. This is NOT an ERP/production incident or data acceptance.
No ERP status/seller rule was proven by the fixture's manually assigned status.

## Tests and remaining integration

Tests cover fraction precision, nonrepresentability/overflow, malformed and huge
inputs, unknown/zero/sign cases and wide intermediates. Independent Python
Decimal checks corroborate literal vectors. Fuzz uses bounded scaled integers
and a remainder oracle, not the implementation's big.Rat calculation. It covers
that integer domain, not every38digit input or hostile service workload.

```sh
go test -count=20 ./internal/salesbatch
go test ./internal/salesbatch -run '^$' \
  -fuzz FuzzDeriveAmountsAgreesWithIndependentScaledIntegerOracle -fuzztime=20s
```

Pure composition is not Parquet→registry→mapper→worker→DB→API/Dash. Driver/raw
schema/metadata bindings/keys/statuses, quarantine, live policy/generations and
atomic persistent apply/reaggregation remain pending. No authorization/lookback
or ledger authority is inferred from numerical agreement.
