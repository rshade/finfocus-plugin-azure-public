# Proposal: Price SQL Database Licence and Azure Hybrid Benefit (#119)

## Why

Verified against the live Azure Retail Prices API and Azure SQL Database pricing page on
2026-12-22, the `{n} vCore` meter on `SQL Database Single/Elastic Pool General Purpose - Compute Gen5`
does not include the SQL Server licence. Azure bills the licence separately on product
`SQL Database Single/Elastic Pool General Purpose - SQL License` (`skuName` `vCore`, `meterName`
`vCore`, `unitOfMeasure` `1 Hour`), priced per vCore at region `Global` (0.099966 USD) or `US Gov`
(0.124957 USD). For `eastus` Gen5 2 vCore, pay-as-you-go is 0.504366 USD/h and Azure Hybrid Benefit
is 0.304434 USD/h (gap: `2 * 0.099966`); zone redundancy adds 0.18266 USD/h to both, so the licence
is billed once. Because the plugin previously omitted the licence meter, every SQL Database quote
returned the Azure Hybrid Benefit rate regardless of `licenseType`.

## What Changes

- Add `internal/pricing/sqldb_license.go` to parse `licenseType` (empty, `LicenseIncluded` in any
  case, or the Pulumi unknown placeholder -> licence included; `BasePrice` in any case -> Azure
  Hybrid Benefit; any other value -> `InvalidArgument` naming `licenseType`).
- When the licence is included, query `SQL Database Single/Elastic Pool General Purpose - SQL License`
  at region `Global` (or `US Gov` when the resource region starts with `usgov`, case-insensitive) in
  the resource's currency, add `retailPrice * vcores * 730` as breakdown component `sql_license`,
  raise `unit_price` and `GetPricingSpec`'s `per_hour` `rate_per_unit` by `retailPrice * vcores`,
  list `sql_license` as a separate meter, fail with `NotFound` naming the SQL licence if the row is
  missing, and set cache expiry to the earliest of all fetched pages.
- When `licenseType` is `BasePrice`, omit `sql_license`, skip the licence query, keep `unit_price`
  at the compute rate alone, and include a shared Azure Hybrid Benefit note in `billing_detail`
  stating the licence is already paid and not included. Keep other purchasing models (`DTU`,
  `serverless`, `Business Critical`, `Hyperscale`, other hardware) `Unimplemented`.
- Extract `azureHybridBenefitNote` in `internal/pricing/vm_input.go` to share the Hybrid Benefit
  note format between Windows VMs and SQL Database.
- Validate `licenseType` in `MapDescriptorToQuery` so `Supports` and `DryRun` reject invalid values
  the same way `GetProjectedCost` and `GetPricingSpec` do.
- Add the live licence fixture (`internal/pricing/testdata/retail/sqldb/gp_license.json`) and full
  test coverage in `internal/pricing/sqldb_license_test.go`.

## Non-Goals

- Pricing SQL Database DTU, serverless, Business Critical, Hyperscale, or non-Gen5 hardware
  (remains `Unimplemented` under `AZ-2.7`).
- Reading Pulumi `maxSizeGb` or `maxSizeBytes` for SQL storage size.
- Editing the owner-owned `plan-expected.json`.

## Capabilities

### Modified Capabilities

- `sql-pricing`: Bill the per-vCore SQL licence meter by default and for `LicenseIncluded`, support
  Azure Hybrid Benefit via `licenseType=BasePrice`, validate invalid `licenseType` values, choose
  `Global` vs `US Gov` licence region, enforce `NotFound` on missing licence rows, and take the
  earliest cache expiry across all fetched pages.
- `pricing-spec`: Return hourly compute plus all-vCore SQL licence as SQL Database's `per_hour`
  `rate_per_unit` when included (compute alone for `BasePrice`), and list `sql_license` separately
  in `metric_hints`.

## Impact

- New files: `internal/pricing/sqldb_license.go`, `internal/pricing/sqldb_license_test.go`,
  `internal/pricing/testdata/retail/sqldb/gp_license.json`.
- Modified: `internal/pricing/sqldb.go`, `internal/pricing/vm_input.go`,
  `internal/pricing/mapper.go`, `internal/pricing/pricingspec.go`,
  `internal/pricing/sqldb_test.go`, `internal/pricing/pricing_spec_test.go`,
  `internal/pricing/golden_test.go`, `internal/pricing/testdata/golden/sql_database.txt`,
  `internal/pricing/attributes_test.go`, `internal/pricing/pulumi_sku_test.go`,
  `internal/pricing/focus_actual_test.go`, `internal/pricing/testdata/retail/README.md`,
  `CLAUDE.md`, `README.md`, `ROADMAP.md`.
- No `finfocus-spec` or FinFocus core change required.
