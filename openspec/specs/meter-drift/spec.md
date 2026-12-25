# meter-drift Specification

## Purpose

Verify on a schedule and on demand that every Azure Retail Prices meter the plugin selects still
exists and remains unambiguous without coupling checks to stored prices, separating real meter
drift from transient API outages and reporting drift deterministically.

## Requirements

### Requirement: Complete and exact resource meter table

`meterdrift.Cases()` SHALL maintain a hand-written table of cases storing no retail prices, with
at least one case for every priced type in `pricing.SupportedResourceTypes()` and one case per
branch that selects a different meter (VM Linux, Windows, Spot for each, and scale set; managed disk
families; storage account, blob, and legacy `Blob Storage` fallback; App Service Linux and
Windows; Functions consumption and premium; AKS standard, long term support, and node pool; SQL
compute, storage, licence, and zone redundancy; Cosmos provisioned, multi-master, serverless, and
autoscale; Load Balancer using `Global`; NAT Gateway using `Global`; every public IP SKU; every
Application Gateway tier; every Azure Firewall SKU; Bastion; VPN gateways; PostgreSQL and MySQL
whole-size, per-vCore, burstable, and storage; Redis Basic, Standard, and Premium with extra
replica; each Managed Redis family; each Container Registry tier with storage; and each
provisioned AI deployment type and model provider). Any supported type without a case SHALL quote
with no HTTP requests and report `zero_cost` in `GetPricingSpec`. For every case, serving only its
listed meters through an OData-filtering fake price server SHALL produce a successful quote, and
removing any single listed meter SHALL make the quote fail or change its cost.

#### Scenario: New priced estimator without a case fails coverage check

- **WHEN** `pricing.SupportedResourceTypes()` is checked against `meterdrift.Cases()`
- **THEN** every non-zero-cost type has at least one case in `Cases()`
- **AND** every uncovered type reports `zero_cost` with zero HTTP requests

#### Scenario: Every listed meter is necessary for its case quote

- **WHEN** a case is quoted against a fake server serving only its listed meters
- **THEN** the quote succeeds
- **AND** removing any listed meter causes the quote to fail or change its monthly cost

Tested by: TestCases_SupportedResourceTypes_AllCoveredOrZeroCost, TestCases_ExactMeters_QuoteSucceedsAndEveryMeterIsNecessary

### Requirement: Sequential meter verification and quote drift detection

`meterdrift.Check(ctx, prices, cases)` SHALL execute requests sequentially through a shared
`azureclient.CachedClient` so cases reuse cached pages, returning one `Result` per meter plus one
`Result` per case quote through `pricing.Calculator` with status `ok`, `missing`, `duplicate`, or
`inconclusive`. A meter SHALL be `missing` when no open (in force now) `Consumption`
row matches its exact region (when set), service, product, `skuName`, `meterName`, and unit,
including when Azure returns an empty page. Closed and `Reservation` rows SHALL be ignored. A
meter SHALL be `duplicate` when two matching open rows with the same `tierMinimumUnits` differ in
price or currency; multiple distinct `tierMinimumUnits` bands, equal-price duplicate rows, and
retail price changes alone SHALL be `ok`. A case quote returning `NotFound`, an ambiguity error,
or any other non-inconclusive error on a hand-written case SHALL be reported as drift with the
quote's message even when every listed meter is `ok`.

#### Scenario: Empty page and closed or reservation rows are missing

- **WHEN** a meter query returns an empty page or only closed or `Reservation` rows
- **THEN** the meter result status is `missing`, not `inconclusive`

#### Scenario: Conflicting open rows at one tierMinimumUnits are duplicate

- **WHEN** two open `Consumption` rows match a meter with the same `tierMinimumUnits` and
  different prices or currencies
- **THEN** the meter result status is `duplicate`
- **AND** rows at distinct `tierMinimumUnits` bands or with identical price and currency remain
  `ok`

#### Scenario: Unlisted ambiguity on quote is reported as drift

- **WHEN** all listed meters for a case are `ok` but `pricing.Calculator` returns an ambiguity or
  `NotFound` error
- **THEN** the case quote result reports drift with the error message

Tested by: TestCheck_MissingMeter_EmptyPageAndNoMatchingRow, TestCheck_DuplicateMeter_ConflictingPriceOrCurrency, TestCheck_TierBandsEqualDuplicatesAndPriceChange_AreOK, TestCheck_ClosedAndReservationRows_Ignored, TestCheck_UnlistedAmbiguityAndNotFoundOnQuote_ReportedAsDrift, TestCheck_SequentialAndSharesCachedPages, TestCheck_NilClientAndInvalidQuoteCase

### Requirement: Transient error classification and invalid response retries

`meterdrift.Check` SHALL classify `azureclient.ErrRateLimited`, `ErrServiceUnavailable`,
`ErrRequestFailed`, `ErrInvalidResponse`, `context.DeadlineExceeded`, `context.Canceled`, and the
gRPC status codes they map to as `inconclusive` rather than drift. When a request returns
`ErrInvalidResponse` (or its gRPC `Internal` equivalent), `Check` SHALL retry a configurable
number of times using an injectable wait function before reporting `inconclusive`.
`ErrPaginationLimitExceeded` SHALL be drift, because a page list longer than the plugin reads breaks
quotes until the plugin changes.

#### Scenario: Invalid non-JSON response succeeds on retry

- **WHEN** the Retail Prices API returns non-JSON twice and valid JSON on the third attempt
- **THEN** `Check` waits between retries and returns `ok`

#### Scenario: Persistent rate limit or outage is inconclusive

- **WHEN** the API returns HTTP 429, HTTP 503, HTTP 500, repeated non-JSON bodies, or exceeds the
  context deadline
- **THEN** the meter and quote results are `inconclusive`

Tested by: TestCheck_InconclusiveErrors_ClassifiedCorrectly, TestCheck_InvalidResponse_RetriesWithInjectedWait

### Requirement: Deterministic Markdown report and CLI exit codes

`meterdrift.Report(results)` SHALL render deterministic Markdown with no timestamps, a heading for
each status that has entries, counts, and one table row per problem naming case, region, service,
product, SKU, meter, unit, and what is wrong, escaping pipe characters and replacing
invalid UTF-8 in table cells. The
`cmd/meter-drift` command SHALL support `-report` (default stdout) and `-timeout`, write zerolog
logs to stderr, write nothing to disk except the report, and exit `0` when all checks are `ok`,
`1` on any drift (even when inconclusive results are also present), `2` when only inconclusive
results occur, and `3` on usage or internal error.

#### Scenario: Identical problems render identical Markdown

- **WHEN** `Report` is called with the same results in different orders
- **THEN** the Markdown output is byte-for-byte identical, contains no timestamps, and escapes
  pipes in cells

#### Scenario: CLI exit codes distinguish ok, drift, inconclusive, and error

- **WHEN** `cmd/meter-drift` runs against responses producing ok, drift, inconclusive, or bad
  flags
- **THEN** it exits `0`, `1`, `2`, or `3` respectively and logs JSON to stderr only

Tested by: TestReport_DeterministicOrderEscapingAndCounts, TestReport_InvalidUTF8_IsReplaced, TestExitCode_StatusCombinations, TestCLI_ExitCodesAndReportOutput

### Requirement: Idempotent issue reporting script

`scripts/report-meter-drift.sh` SHALL ensure label `meter-drift` exists, find open issues by
listing on `--label meter-drift` (never by search text), create one issue when none is open, edit
the existing open issue when the body changed, do nothing when the body is unchanged, never open a
second issue, fail whenever `gh` fails, and pass the report strictly via `--body-file` without
shell expansion.

#### Scenario: Report containing shell metacharacters arrives unchanged

- **WHEN** `scripts/report-meter-drift.sh` runs with a report containing backticks, `$()`,
  quotes, and pipes
- **THEN** `gh` receives the exact report via `--body-file` unchanged

Tested by: TestReportMeterDriftScript_CreateUpdateNoopFailAndSpecialChars
