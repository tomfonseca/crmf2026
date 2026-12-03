# Candidate sold-subset source profile v1

The JSON document in `profile.yaml` is also valid YAML1.2, deliberately parseable
with standard JSON tools without extensions, anchors or implicit scalar coercion.
It pins the twelve-column source declaration checked by `soldmap`, the explicit
parameter order and the two fixed keyset SQL texts. No `SELECT *`, sales-only
filter, joins/current dimensions, dynamic tenant/table selector or OFFSET.

`first.sql` takes expected source filial + inclusive/exclusive **local DATETIME**
bounds. `next.sql` additionally takes the actual last local time twice + signed
movement ID. There is no artificial zero cursor. Parameter binding is mandatory;
SQL text interpolation is not an API. The first SELECT holds table metadata lock
and establishes the InnoDB RR view; inspect actual catalog before interpreting
values and retain the same read-only transaction for every page/reference.

This is a **candidate subset**, not the whole source contract/Parquet wire schema
or a deployed reader. The [inert signed candidate verifier](../../../../docs/implementation/agent-signed-connector.md)
binds these exact LF bytes to a release-root signature and caller's authoritative
selection; it does not execute SQL or enable the candidate. Private live one-day checks in the three authorized stores
have exercised this projection/order/predicate shape, actual named nullable driver
values, checked mapper and actual canonical summary versus same-view native SQL.
Exact public SQL/profile compatibility is tested with synthetic fixtures; saved
real pages and financial references are NEVER public fixtures. A successful
static-copy RR read is not concurrent-write/MVCC-budget/capacity homologation.

The declaration hash is NOT server/freshness/role/admission attestation. Actual
catalog/engine/session/index plan and source identity must be checked live. Read
cancellation/lost connection/deadline invalidates the unfinished view; do not
resume a new snapshot with an old cursor. These files do not open connections,
seal coverage, authorize historical access/physical deletions or apply facts.

Explicit zero/negative product IDs remain source references, never fake catalog
rows. Unknown seller/group/cost stay unknown. Unsupported states stay preserved
raw + error, not silently omitted to claim completeness. Targets/fidelity,
returns/partial cancellations and historical valuation still need homologation.
The profile does not allow extending the pilot's commercial lookback.
