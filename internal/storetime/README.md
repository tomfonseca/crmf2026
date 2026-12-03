# Store-local DATETIME resolver — approved pilot profile

`New("America/Sao_Paulo")` → immutable `Parser`; `Resolve(raw)` → `Resolved` or
zero + sanitized error. `ResolveWindow(from, through)` resolves inclusive civil
dates to half-open source/UTC bounds (see below). Pure library: no I/O, clock-derived decisions, OS timezone lookup, writes,
retry, session, policy/admission or batch side effects. Composed by the candidate
soldcore kernel, but not a published agent/worker or complete ERP mapper. Normal root Go tests now exercise this package.

## Meaning and deliberately narrow profile

Operator confirmation established that movment.data_hora is **store-local civil
time**, not UTC. This resolver does NOT independently prove that source meaning;
it implements that already-confirmed requirement. Caller must pass the actual
server-resolved/configured store timezone; the function does not infer a store
or grant cross-store access. Only the approved pilot IANA name is supported;
empty/Local/UTC/Brazil-East aliases/other names error, never become a default.
Other stores/zones need explicit extension, not offset substitution. This does
NOT establish the meaning/timezone of historico.datahora or other ERP columns;
the cost-history temporal hypothesis is still unapproved.

Input is exact `YYYY-MM-DD HH:MM:SS` (DATETIME(0)), Gregorian year2000..2100 as in
the current canonical batch profile. Reject whitespace/T/Z/offsets/fractions,
zero/invalid dates and unsupported years. This does NOT approve driver/wire
conversion or all ERP datetime columns/precision. Do not normalize raw values
before calling. Unsupported profile is not a claim that every such value is
invalid in MariaDB. Nullable source handling remains the mapper's responsibility.

On success, Raw stays exact, BusinessDate is the LOCAL civil date, UTC is the
unique corresponding UTC instant and Timezone/RulesSHA256 identify the rules.
April30 local may map to May1 UTC while remaining April30 for the source window;
that does not admit local May sales. No lookback/module/billing check is here.

On error, result is ZERO. Caller must retain its original source value/evidence:
- ErrDate: invalid or unsupported DATETIME(0)/year profile;
- ErrZone: missing/zero parser, unapproved name or unavailable pinned rules;
- ErrNonexistent: no corresponding instant (DST forward gap);
- ErrAmbiguous: more than one instant (DST backward fold).

Never choose the first/last occurrence or shift an invalid wall time into a valid
hour. A future mapper must diagnose/quarantine rather than skip the row and seal a
complete generation. This package does not persist quarantine or generation state.
Resolve itself is a point-in-time API, not a day-bound helper. ResolveWindow now
implements the strict calendar-window seam below. Commercial closing time/targets
calendar remain separate, unapproved rules.

## Inclusive civil windows, half-open source bounds

ResolveWindow(from, through) accepts exact YYYY-MM-DD dates2000..2100 and1..31
INCLUSIVE Gregorian dates, matching the announcement's date convention, not a new
wire. Window contains those dates/Days, FromLocal/UntilLocal DATETIME(0) strings,
FromUTC/UntilUTC instants and the same Timezone/RulesSHA256. The source query is
`data_hora >= FromLocal AND data_hora < UntilLocal`: do NOT substitute UTC values
for local ERP DATETIME. April1..30 has UntilLocal=May1midnight; no May civil sale
is admitted, although the UTC instant for late April is already in May.

The exclusive upper civil date is computed in a neutral Gregorian calendar with
AddDate, not by adding24hours to a zoned instant. BOTH local midnights must resolve
uniquely using the pinned rules. A missing/ambiguous start OR end errors+ZERO
without moving it to the first valid hour/choosing an offset. Interior ambiguous/
invalid source rows still need Resolve and diagnosis/quarantine; valid window
bounds are not permission to skip them/seal complete coverage.

Examples are synthetic:2018-Feb17 is25elapsed hours; Nov3..4 is47hours across the
gap. Nov4alone has nonexistent start midnight; Nov3alone has nonexistent END
midnight, and both reject. An explicitly authorized wider window may have unique
endpoints; the library never widens the requested scope itself. MaxWindowDays31
counts civil dates, not UTC duration/24. ErrWindow covers malformed/reversed/too
wide/out-of-profile ranges; ErrZone/ErrNonexistent/ErrAmbiguous propagate for
parser/rules/endpoints. No partial lower bound returned if upper fails.

For the final supported civil day2100-Dec31 ONLY, UntilLocal may be2101-Jan1
midnight. This exclusive sentinel does NOT broaden Resolve's2000..2100 row
profile, store entitlement or historic lookback. Test literals are independently
corroborated by Python ZoneInfo reading the same pinned public TZif artifact;
this validates a separate implementation, not future law or ERP source contents.
Window is a temporal value, not authenticated metadata/capture/coverage/delete
permission. Caller must use trusted store timezone/policy and its capture guards.

## Pinned IANA data, not deployment machine behavior

rules.go contains952bytes of public-domain IANA TZif data, extracted from
`Go1.27.4 lib/time/zoneinfo.zip`, entry America/Sao_Paulo, as hex. SHA256:
`fa2ceb222f065c0289f3997ff0c54ba05a74a599b4522870fa86a96e24e18891`.
The Go distribution's timezone artifact is the provenance; its upstream tzdb
release label was not established and is NOT guessed. Reference:
https://go.dev/src/time/tzdata/ and https://data.iana.org/time-zones/tz-link.html .
No ERP data or installation material is embedded. Checksum is provenance/integrity
metadata, not authentication of store identity or entitlement.

Constructor uses LoadLocationFromTZData with that exact artifact. No LoadLocation,
time.Local, TZ/ZONEINFO, /usr/share/zoneinfo or embedded-fallback preference order.
The standard library may read the clock to initialize an internal lookup CACHE;
it does not select source dates/zones/rules or change the resolved instant.
This small pilot-specific pin trades dynamic machine updates for reproducible
historical mapping. Future law/tzdb changes require explicit reviewed rules/mapper
version update and preservation of provenance; do not silently rewrite stored
facts or assume current projected rules prove future law through2100.

Algorithm parses civil components as a neutral UTC tuple, enumerates timezone
intervals in a±24h UTC neighborhood using ZoneBounds, derives candidate instants
from each offset and checks exact civil round-trip. All admitted profile offsets
are inside this bound. Zero/multiple matches are errors, not ParseInLocation's
implicit choice/normalization.64interval ceiling/non-progress checks fail closed.
No float, guessed +3h or sampling of a few guessed transition dates.

## Evidence is synthetic, not an ERP incident report

Literal tests cover the2018 Sao Paulo gap/fold and exact edges, summer -02 versus
current -03, leap dates, April/May and year boundary, invalid date/profile values,
no-zone/default refusal, nonsecret TEST environment overrides and shared parser
use. Source vectors are deliberately constructed: they do not show that the ERP
actually contains ambiguous/nonexistent timestamps. The behavioral red preserved
in `.tools/storetime-dst-behavior-red.log` shows the initial ParseInLocation-based
implementation choosing/shifting those synthetic values; final resolver refuses.

Fuzz checks accepted-value/source-date/provenance invariants and zero on errors;
it is not exhaustive IANA validation, performance acceptance or source evidence.
Shared-parser test is not a race-detector certification. Tests make no SQL calls,
modify no system clock/datadir and load no installation secrets. Linux test binary
runs networknone/read-only/UID65532/capdrop/limitedtmpfs with only its binary bound;
no PostgreSQL is started. Kernel swap warning is retained, not hidden.

```sh
go test -count=20 ./internal/storetime
go test ./internal/storetime -run '^$' \
  -fuzz FuzzResolveNeverNormalizesOrReturnsPartialResults -fuzztime=20s
```

Remaining: source/schema/driver/mapper integration, atomic diagnosis/quarantine,
registry/coverage/entitlement, decimals/keys/statuses and full pipeline acceptance.
A resolved instant is not an ObservedPart or a claim of authoritative coverage.
