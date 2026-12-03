# Linx Big connector

No production extraction SQL is approved. Step 6 is being resumed through the
[mapping homologation matrix](../../docs/implementation/linxbig-mapping-homologation.md):
source lineage, exact arithmetic, bounded keyset pagination and explicit unresolved
semantics. Existing private evidence is partial; a pagination cursor is not CDC.
The example `alteracao_em` in the spec is not a confirmed Linx Big column.
Source DATETIME is confirmed as store-local wall time; the pilot uses
`America/Sao_Paulo`. The pure [storetime resolver](../../internal/storetime/README.md)
now rejects invalid/gap/fold datetimes with pinned pilot rules, but the source
reader/driver/quarantine/production mapper are not integrated.

Additional bounded inspection proved cancellation references older than a fixed
7/30-day window and validated an existing reverse-reference index. Targeted
original-item refresh is a candidate, not complete CDC, authority to cross store/
history limits, or approval of partial cancellation semantics. See matrix §3.1;
real records, values and individual identities must remain private.

Cost inspection also found missing/conflicting latest historical candidates,
physical/logical differences and current values changed after the sale. A unique
candidate is not an approved valuation. Native `dash_cmv` was absent in the checked
day, not known zero. See matrix §3.2; official ERP valuation/report evidence is
still required before the CMV ADR. No greatest-ID/current-cost fallback.

[Synthetic SQL mutation tests](../../docs/implementation/linxbig-source-consistency.md)
reproduce omissions/duplicates and matching counts with wrong keys. A single
read-only repeatable-read transaction preserves its initial view in the tested
schedules; another transaction cannot resume it from the old cursor. These are
isolated engine experiments, not an approved source isolation/CDC/completeness
protocol or production extraction adapter.

The candidate [sold-core projection](../../internal/linxbig/soldcore/README.md)
now binds an explicit expected source filial and composes the saved observed
integer/DECIMAL(11,2)/nullable-flag profile with time/amount libraries and stable
composite source keys. Its constructor now REQUIRES an opaque CheckedShape from
CheckMetadata: exact11selected columns/types/NULL/PK declaration, no extras or
normalization. Fingerprint is declaration-only, not actual source/role/snapshot/
freshness/raw/wire proof; catalog reader/session-drift integration still pending.
ProjectValues now validates named nullable text cells/presence/ranges BEFORE
narrowing and composes into the core; privately checked against conserved real
ERP pages/native SQL references. Not a live snapshot/driver/raw-wire approval.
The first live attempt stopped before SQL on host configuration access. On
recorded resume,2bounded metadata SELECTs found no expected table; filesystem
anchors proved host versus daemon/container divergence. Issue71 also records
subsequent explicitly authorized preservation/mount recovery without DB recreation.
Readiness remains runtime state: the main private helper requires a live process/
start-epoch pin and host/container anchor/config checks before credentials/SQL,
not a saved boolean or historical successful restart. Preflight is not atomic
with subsequent SQL and does not prove durable automount/coherent capture.
ResolveWindow now constructs inclusive civil
ranges into half-open local/UTC bounds, rejecting both DST endpoints; functional decisions70 and CMV57 still prevent item6 closure.
It accepts ONLY the strict investigated sold predicate;
all other states error and must be preserved, not silently dropped. Candidate is
NOT a complete canonical Item: no product/destination/seller/status-disposition
or historical dimension/CMV mapping is fabricated. This is a pure kernel over
saved authorized evidence, not new SQL or approval of a live/raw/wire schema.

The partial [soldmap](../../internal/linxbig/soldmap/README.md) adds declared
produto_id INT NOTNULL and emits actual canonical sold Items with scoped source
product references, never fabricated catalog/destination identities. Seller/group
stay unknown; actual Summarize keeps cost NULL/unvalidated. Conserved real private
pages passed through MapValues and actual canonical Summarize against saved
independent SQL references for all three stores. Still not full mapper/other-state
homologation, raw/Parquet/production-driver contract, authorization or loading.
A separate private live one-day diagnostic has checked actual catalog/driver
values into mapper/Summarize, with pages and independent native references in
one read-only RR view per store. The [versioned candidate SQL/profile](sold-subset/v1/README.md)
pins this subset only, not full extraction or concurrent-write/MVCC/long-window
budgets, minimum reader grants, historical entitlement or deletion authority.

The nested [MapLinxSold Parquet laboratory bridge](../../experiments/parquetdecode/SOLD-MAP.md)
now joins a fixed synthetic physical profile to actual soldmap/Summarize, with
bounded owned cells and all-or-error results. Its e_s alias/INT64 decimal/plain
local text are NOT an approved ERP wire profile; no real ERP Parquet, production
supervisor/IPC/quarantine or runtime activation is implied.

Versioned YAML/SQL and the CMV ADR require read-only inspection and explicit
homologation of the relevant rules. Unknown costs/targets/time semantics must not
be silently guessed to complete a connector. No runtime extraction/ingestion is
activated by this document. Never copy restored ERP records into fixtures or CI.
The M0 MariaDB fixture is synthetic and contains no customer columns.
