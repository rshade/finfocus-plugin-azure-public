# Design: Azure Database for PostgreSQL and MySQL Flexible Server (#131)

## Context

Azure Database for PostgreSQL Flexible Server and Azure Database for MySQL Flexible Server publish
compute and storage meters under Retail API services `Azure Database for PostgreSQL` and
`Azure Database for MySQL`. Each service page also carries unrelated products (Single Server,
Cosmos DB for PostgreSQL, HorizonDB, Extended Support, Backup Storage, Tuning Service, and
storage add-ons), and compute meters appear in three shapes: whole-size rows, per-vCore rows, and
Burstable BS named-size rows.

## Decisions

### Single service-page fetch per quote (`internal/pricing/flexibleserver.go`)

- Query once per region and service (`ArmRegionName`, `ServiceName`, `CurrencyCode`), leaving
  `ArmSkuName` and `ProductName` empty so both compute and storage rows come from the same cached
  page.
- Require open (`EffectiveEndDate` empty) `Consumption` rows whose `productName` begins with
  `Azure Database for PostgreSQL Flex` or `Azure Database for MySQL Flex`. Reject Backup Storage,
  Tuning Service, and `Compute - Free` explicitly.

### Size parsing and series matching

- Accept classic tier-prefixed `skuName` (`B_Standard_B1ms`, `GP_Standard_D4ds_v5`,
  `MO_Standard_E4ds_v5`) and native `sku.name` plus `sku.tier` (`Burstable`, `GeneralPurpose`,
  `MemoryOptimized`), treating a tier-only native object `{"sku":{"tier":...}}` as missing `sku`.
- Parse `Standard_{family}{vcores}{features}_v{n}` into series and vCores (1..1024), stripping the
  isolated size flag `i` (`E104ids_v5` -> `Edsv5`, `M192ids_v2` -> `Mdsv2`) and M-series high-mem
  flag `m` (`M32dms_v2` -> `Mdsv2`) for product series lookup while keeping the full size for
  whole-size row matching.
- Require tier prefixes and `sku.tier` to agree with the size family (`B` Burstable, `D`/`DC`
  General Purpose, `E`/`EC`/`M` Memory Optimized). Isolate confidential sizes (`DC`, `EC`) to
  confidential products (`Confidential` or `Confid`).
- Match series as a whole whitespace-separated word in `productName`, plus the two MySQL product
  exceptions verified against live eastus rows (2026-12-23): `Ddsv4` maps to
  `Azure Database for MySQL Flexible Server General Purpose Series Compute`, and `Edsv4` maps to
  `Azure Database for MySQL Flexible Server Memory Optimized Series Compute`.
- Rank whole-size rows (`armSkuName == size`, `skuName == shortSize`, or `skuName`/`meterName` ==
  `{n} vCore` for `n > 1`) above per-vCore rows (`skuName` == `1 vCore` or `vCore`). Whole-size
  rows are never multiplied; per-vCore rows multiply by `vcores`. Burstable BS sizes match only
  the engine's `Burstable BS Series Compute` product by size name ignoring case and `Standard_`
  prefix, never selecting `Basic` and never multiplying.
- Two rows of the same rank with different prices or currencies fail with `InvalidArgument`
  mentioning ambiguity. Missing compute rows fail with `NotFound` naming size and region.

### Storage and High Availability

- Storage selects exact `selectExactMeter` on product
  `Azure Database for PostgreSQL Flex Server Storage` or
  `Azure Database for MySQL Flexible Server Storage`, `skuName` `Storage`, `meterName`
  `Storage Data Stored`, unit `1 GB/Month`. `storage.type` accepts empty or `Premium_LRS` and
  refuses `PremiumV2_LRS`, `UltraSSD_LRS`, or any other value with `InvalidArgument` naming the
  type. Storage GB is bounded to prevent overflow.
- High availability (`highAvailability.mode` or collapsed `highAvailability` when no dotted
  `highAvailability.*` key exists) accepts empty/`Disabled`/`NotSet` (standalone) and
  `SameZone`/`ZoneRedundant` (HA), refusing Burstable + HA and unrecognized values.
- Microsoft bills the HA standby server at the same rate as the primary server for both engines:
  - PostgreSQL: <https://learn.microsoft.com/en-us/azure/reliability/reliability-postgresql-flexible-server>
    ("a standby server is created and it's billed at the same rate as the primary server").
  - MySQL: <https://azure.microsoft.com/en-us/pricing/details/mysql/flexible-server/>
    ("You are billed for the provisioned compute and storage for both the primary and secondary replica").
- Accordingly, HA adds component `high_availability = compute + storage`, doubling monthly cost.

### EstimateCost unknowns and FOCUS

- Rename `refuseUnknownNetworkInputs` in `internal/pricing/network_meter.go` to
  `refuseUnknownEstimateInputs` with per-kind field lists, leaving the six networking kinds'
  field list and results unchanged and refusing unknown region, size, tier, storage, and HA inputs
  for Flexible Servers while ignoring unpriced unknown attributes.
- FOCUS maps PostgreSQL Flexible Server to `Azure DB for PostgreSQL` and MySQL Flexible Server to
  `Azure DB for MySQL` (finops-toolkit `Services.csv`), category Database, subcategory
  `Relational Databases`.

## Verification

- Unit tests in `internal/pricing/flexibleserver_test.go` cover every live row shape for both
  engines on decoy-filled pages, whole-size non-multiplication, HA doubling, extra storage feature
  notes, all input shapes, ambiguity, not-found, mixed currency, bounds, all refusals across all
  six RPCs, near-miss tokens, and `EstimateCost` unknown handling.
- Live integration tests in `examples/flexible_server_integration_test.go` verify one series size
  and one Burstable size per engine against the live Retail Prices API under `-tags=integration`.
