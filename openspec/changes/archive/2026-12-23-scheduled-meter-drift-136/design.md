# Design: Scheduled Azure Retail Price Meter Drift Check (#136)

## Context

Issue #136 asks for a scheduled check confirming that every Azure Retail Prices meter the plugin
selects still exists and remains unambiguous. No plugin pricing behavior, message, or error may
change, and no file under `internal/pricing/` or `internal/azureclient/` is modified.

## Decisions

### Why a dedicated checker instead of more live `go test` tests

Issue #136 suggested extending `examples/`. `go test` produces only pass or fail, so it cannot
distinguish real meter drift (a missing or conflicting meter) from an Azure Retail Prices API
outage, rate limit, timeout, or transient non-JSON response. Building a small dedicated checker
(`internal/meterdrift` and `cmd/meter-drift`) with separate result statuses (`ok`, `missing`,
`duplicate`, `inconclusive`) and distinct exit codes (`0`, `1`, `2`, `3`) lets the scheduled
workflow open or update an issue only on real drift while emitting a non-blocking warning on
transient outages.

### Meter table, exactness ratchet, and cache sharing (`internal/meterdrift`)

- `Cases()` is a hand-written table with no stored prices, covering all 22 retail-priced types in
  `pricing.SupportedResourceTypes()` and every meter-selection branch.
  `TestCases_SupportedResourceTypes_AllCoveredOrZeroCost` fails by type name if a new estimator is
  added without a case (unless it quotes with no HTTP calls and reports `zero_cost`).
- `TestCases_ExactMeters_QuoteSucceedsAndEveryMeterIsNecessary` proves each case is exact: a fake
  price server enforcing the OData filter fields the plugin sends serves only the case's listed
  meters, the quote must succeed, and removing any single meter must fail the quote or change its
  cost. Fallback cases (`Load Balancer`, `NAT Gateway`, legacy `Blob Storage` in `israelcentral`,
  and regionless `GlobalProvisionedManaged` AI deployments) list the actual price region/product
  used by the quote.
- `Check()` runs sequentially through a shared `azureclient.CachedClient` so cases sharing a
  region, service, and product reuse cached pages both across meter checks and during the
  subsequent `pricing.Calculator` quote.
- A meter is `missing` when no open (in force now) `Consumption` row matches it exactly
  (including empty HTTP 200 pages); `duplicate` when two matching open rows at the same
  `tierMinimumUnits` disagree in price or currency; and `ok` across multiple `tierMinimumUnits`
  bands, equal-price duplicates, or price changes.
- After checking its meters, each case is quoted through `pricing.Calculator`. `NotFound`,
  ambiguity errors, and any other non-inconclusive quote errors on hand-written cases are reported
  as drift with the quote's message, catching unlisted meters or ambiguities.
- `ErrRateLimited`, `ErrServiceUnavailable`, `ErrRequestFailed`, `ErrInvalidResponse`, context
  deadlines/cancellations, and the gRPC codes they map to are `inconclusive`. Invalid responses
  are retried with an injectable wait before becoming `inconclusive`.

### Deterministic report, CLI, script, and workflow

- `Report()` emits deterministic Markdown with no timestamps, headings only for statuses with
  entries, counts, and escaped Markdown table rows for every problem so unchanged drift yields an
  identical issue body.
- `cmd/meter-drift` writes logs to stderr with zerolog and the report to `-report` or stdout,
  exiting `0` (all ok), `1` (drift, taking precedence over inconclusive), `2` (only inconclusive),
  or `3` (usage/internal error). It is excluded from `make build` and `.goreleaser.yaml`.
- `.github/workflows/meter-drift.yml` runs weekly on Monday at `07:23 UTC` and on
  `workflow_dispatch` with `contents: read`, `issues: write`, and a non-overlapping concurrency
  group. It builds the binary first (avoiding `go run`'s exit-code collapse), appends the report
  to `GITHUB_STEP_SUMMARY`, and handles each exit code explicitly.
- `scripts/report-meter-drift.sh` creates/ensures label `meter-drift`, lists open issues via
  `--label meter-drift` (never search text), skips edits when the body matches, never opens a
  second issue, fails whenever `gh` fails, and always passes the report with `--body-file`.

## Verification

- A live run on 2026-12-23 passed all 193 checks. An earlier run reported three false problems on
  virtual machine rows that carried a future end date. The checker now uses `PriceItem.InForce`.
- All tests in `internal/meterdrift/` and `cmd/meter-drift/` run offline with no network:
  coverage against `pricing.SupportedResourceTypes()`, exactness and single-meter removal across
  all cases, missing/duplicate/tier-band/equal-duplicate/closed/Reservation/price-change rules,
  every inconclusive error, invalid-response retries with injected wait, unlisted quote ambiguity
  and `NotFound`, deterministic report ordering and pipe escaping, CLI exit codes, and bash
  execution of `scripts/report-meter-drift.sh` against a fake `gh` binary.
