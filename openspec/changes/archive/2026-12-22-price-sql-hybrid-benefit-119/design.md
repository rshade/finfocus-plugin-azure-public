# Design: SQL Database Licence and Azure Hybrid Benefit (#119)

## Context

Azure's Retail Prices API prices SQL Database General Purpose Gen5 compute (`{n} vCore` on
`SQL Database Single/Elastic Pool General Purpose - Compute Gen5`) without the SQL Server licence.
The SQL Server licence is published separately on product
`SQL Database Single/Elastic Pool General Purpose - SQL License` (`skuName` `vCore`, `meterName`
`vCore`, `unitOfMeasure` `1 Hour`, `type` `Consumption`) at two regions: `Global` (0.099966 USD per
vCore-hour) and `US Gov` (0.124957 USD per vCore-hour), verified on 2026-12-22.

## Decisions

### Dedicated licence module (`internal/pricing/sqldb_license.go`)

- `sqlLicenseIncludedValue` reads `licenseType` through `pulumiTag`, so absent, empty, `<nil>`, and
  the Pulumi unknown placeholder (`04da6b54-80e4-46f7-96ec-b56ff0331ba9`) read as unset and default
  to licence included. `LicenseIncluded` (any case) includes the licence; `BasePrice` (any case)
  excludes it; any other value returns `InvalidArgument` naming `licenseType`.
- `sqlRequestFrom` runs `parseSQLModel` before `sqlLicenseIncludedValue`, keeping DTU, serverless,
  Business Critical, Hyperscale, and other hardware `Unimplemented` (`AZ-2.7`) even when
  `licenseType=BasePrice` is set.
- `MapDescriptorToQuery` validates `sqlLicenseIncludedValue` on `sql/Database` descriptors so
  `Supports` and `DryRun` reject invalid `licenseType` values consistently with `GetProjectedCost`
  and `GetPricingSpec`.

### Region selection, currency, missing rows, and cache expiry

- `sqlLicenseRegion` selects `US Gov` when the trimmed, lower-cased resource region starts with
  `usgov` and `Global` otherwise.
- `sqlLicensePriceQuery` reuses `sqlPriceQuery` with the resource's currency and empty `ArmSkuName`.
- `fetchSQLLicense` is called only when the licence is included, so `BasePrice` makes no licence
  request. Both an empty licence page (`codes.NotFound` from `fetchPrices`) and a page missing a
  matching `vCore` row for the target region return `NotFound` naming `SQL license` and the product
  name, never silently pricing the lower Hybrid Benefit rate.
- `sqlMonthlyQuote` verifies currency consistency across compute, storage, and licence rows and
  sets `expiresAt` to the earliest `ExpiresAt` across all fetched pages via `earlierTime`.

### `unit_price`, `meters`, `GetPricingSpec`, and shared note helper

- When the licence is included, `sql_license` is `retailPrice * float64(vcores) * 730`, `unit_price`
  is `compute + license * vcores`, and `meters` lists `compute`, `storage`, optional
  `zone_redundancy_compute`, and `sql_license` (with `count: float64(vcores)`) separately.
- `specRate` in `internal/pricing/pricingspec.go` adds `license.price * count` when `sql_license`
  is present in `meters`, so `GetPricingSpec`'s `per_hour` `rate_per_unit` equals Azure's listed
  hourly rate (0.504366 USD/h for `GP_Gen5_2` in `eastus` included; 0.304434 USD/h for `BasePrice`)
  while `metric_hints` still lists every meter separately.
- `azureHybridBenefitNote` in `internal/pricing/vm_input.go` formats the shared Azure Hybrid Benefit
  note used by both Windows VMs (`hybridBenefitNote`) and SQL Database (`sqlHybridBenefitNote`).

## Verification

- `internal/pricing/sqldb_license_test.go` verifies exact `eastus` totals (379.69 included and
  233.74 `BasePrice` for `GP_Gen5_2` 100 GB; 524.53 included and 378.58 `BasePrice` zone redundant),
  case-insensitive `LicenseIncluded` and `BasePrice`, invalid `licenseType` across all RPCs, unknown
  placeholder, `Global` vs `US Gov` region selection, missing licence row `NotFound`, EUR currency
  and currency mismatch, `GetPricingSpec`, native and classic Pulumi types from both dotted tags
  and `attributes`, and earliest cache expiry across all pages.
- The four SQL cases in the owner-owned `internal/pricing/testdata/oracle/expected.json` left the
  licence out. They were corrected with the owner's approval on 2026-12-22: each gains the live
  `Global` licence row, and each total gains the licence. `scripts/calculator-values.py` now reads
  the calculator's licence offer, and the regenerated `calculator-values.csv` gives the same totals.
