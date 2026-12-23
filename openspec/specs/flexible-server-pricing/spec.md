# flexible-server-pricing Specification

## Purpose

Price Azure Database for PostgreSQL Flexible Server and Azure Database for MySQL Flexible Server
from the public Azure Retail Prices API across compute, storage, and high availability, matching
every published Flexible Server row shape while rejecting Single Server, Cosmos DB for PostgreSQL,
HorizonDB, Extended Support, Backup Storage, Tuning Service, and other decoy rows.

## Requirements

### Requirement: Exact type recognition and near-miss refusal

The plugin SHALL recognize `database/PostgreSQLFlexibleServer`,
`azure:postgresql/flexibleServer:FlexibleServer`, and `azure-native:dbforpostgresql:Server` as
PostgreSQL Flexible Server, and `database/MySQLFlexibleServer`,
`azure:mysql/flexibleServer:FlexibleServer`, and `azure-native:dbformysql:Server` as MySQL
Flexible Server by case-insensitive exact match only. Near-miss tokens including
`azure:postgresql/server:Server`, `azure:mysql/server:Server`,
`azure:postgresql/flexibleServerDatabase:FlexibleServerDatabase`,
`azure-native:dbforpostgresql:Database`, `azure-native:dbforpostgresql:SingleServer`,
`azure-native:dbformysql:SingleServer`, `azure:mysql/flexibleDatabase:FlexibleDatabase`, and
`azure-native:dbformysql:Database` SHALL stay `Unimplemented`.

#### Scenario: Exact tokens are accepted case-insensitively

- **WHEN** `AZURE-NATIVE:DBFORMYSQL:SERVER` or `AZURE:MYSQL/FLEXIBLESERVER:FLEXIBLESERVER` is
  priced with a valid region, size, and storage size
- **THEN** all six RPCs recognize and price the server

#### Scenario: Single Server and Database tokens stay Unimplemented

- **WHEN** `azure:postgresql/server:Server`, `azure-native:dbforpostgresql:SingleServer`, or
  `azure-native:dbforpostgresql:Database` is passed to any RPC
- **THEN** the cost and spec RPCs return `Unimplemented`, and `Supports` and `DryRun` report the
  type unsupported

Tested by: TestFlexServer_InputShapes_AllFormsAccepted, TestFlexServer_NearMissTokens_ReturnUnimplemented

### Requirement: Size, tier, storage, and high availability input parsing

Flexible Server pricing SHALL accept both classic and Azure Native input shapes everywhere:

- Size SHALL be required and accept classic tier-prefixed `skuName` (`B_Standard_B1ms`,
  `GP_Standard_D4ds_v5`, `MO_Standard_E4ds_v5`) and native `sku.name` (`Standard_D4ds_v5`) with
  `sku.tier` (`Burstable`, `GeneralPurpose`, `MemoryOptimized`), as well as descriptor `Sku` and
  tag `sku`. A native tier-only object (`{"sku":{"tier":...}}`) SHALL be treated as missing `sku`.
  Tier prefixes and `sku.tier` SHALL agree with the size family (`B` Burstable, `D`/`DC` General
  Purpose, `E`/`EC`/`M` Memory Optimized) and with each other; any disagreement or unrecognized
  value SHALL return `InvalidArgument`.
- Storage GB SHALL accept `storage.storageSizeGB`, `storage.sizeGb`, `storageMb` divided by 1024,
  `size_gb`, `sizeGb`, and a collapsed one-field `storage` tag when no `storage.*` key is present.
  Storage GB SHALL be required for `GetProjectedCost`, `GetActualCost`, `EstimateCost`, and
  `GetPricingSpec`, SHALL be a finite positive number within safe bounds, and SHALL reject
  non-positive, non-numeric, or overflowing values with `InvalidArgument` across all six RPCs.
- `storage.type` SHALL accept empty or `Premium_LRS` (case-insensitive) and SHALL reject
  `PremiumV2_LRS`, `UltraSSD_LRS`, or any other value with `InvalidArgument` naming the type.
- `highAvailability.mode` (and collapsed `highAvailability` when no `highAvailability.*` key is
  present) SHALL accept empty, `Disabled`, or `NotSet` as standalone, and `SameZone` or
  `ZoneRedundant` as HA; any other value SHALL return `InvalidArgument`. Burstable sizes (both BS
  and v2) with HA enabled SHALL return `InvalidArgument`.
- vCore counts and storage sizes SHALL be bounded so no arithmetic can overflow or go negative.

#### Scenario: Classic and native input shapes agree

- **WHEN** PostgreSQL Flexible Server is specified via classic `skuName=GP_Standard_D4ds_v5` and
  `storageMb=131072` or via native `attributes` `sku={name:"Standard_D4ds_v5",tier:"GeneralPurpose"}`
  and `storage={storageSizeGB:128,type:"Premium_LRS"}`
- **THEN** both produce the same monthly cost

#### Scenario: Refused inputs fail before querying Azure

- **WHEN** a descriptor has `storage.type=PremiumV2_LRS`, `highAvailability.mode=GeoRedundant`,
  Burstable with HA, a tier/family mismatch, or non-positive storage
- **THEN** all six RPCs reject it with `InvalidArgument` (or unsupported / invalid configuration)
  and send zero HTTP requests

Tested by: TestFlexServer_InputShapes_AllFormsAccepted, TestFlexServer_Errors_AmbiguityNotFoundCurrencyAndBounds, TestFlexServer_AllRPCs_AgreeOnValidAndRefusedInputs

### Requirement: Flexible Server compute and storage meter selection

The plugin SHALL query the Azure Retail Prices API once per region and service
(`Azure Database for PostgreSQL` or `Azure Database for MySQL`) and SHALL select only open
(`EffectiveEndDate` empty) `Consumption` rows whose `productName` starts with
`Azure Database for PostgreSQL Flex` or `Azure Database for MySQL Flex`. Single Server, Cosmos DB
for PostgreSQL, HorizonDB, Extended Support, Backup Storage, Tuning Service, and `Compute - Free`
rows SHALL never be selected.

Compute (`1 Hour`):

- Series sizes (`Standard_{family}{vcores}{features}_v{n}`) SHALL match only products holding the
  series as a whole word (never matching neighbouring series or concatenated substrings such as
  `Ddsv5Series`), with MySQL product exceptions mapping `Ddsv4` to
  `Azure Database for MySQL Flexible Server General Purpose Series Compute` and `Edsv4` to
  `Azure Database for MySQL Flexible Server Memory Optimized Series Compute`. Confidential `DC`/`EC`
  sizes SHALL match only confidential products (`Confidential` or `Confid`), and non-confidential
  sizes SHALL NOT match confidential products.
- Whole-size rows (`armSkuName` equal to size, `skuName` equal to short size such as `M32dms_v2`,
  or `skuName`/`meterName` equal to `{n} vCore` for `n > 1`) SHALL outrank per-vCore rows and
  SHALL NOT be multiplied by vCores.
- Otherwise, per-vCore rows (`skuName` equal to `1 vCore` or `vCore`, ignoring decoys such as
  `Standard_Eas`) SHALL be multiplied by the vCore count.
- Burstable BS sizes (`Standard_B1ms`, `Standard_B2s`, `Standard_B2ms`, etc.) SHALL match only the
  engine's `Flexible Server Burstable BS Series Compute` product by size name ignoring case and
  the `Standard_` prefix across `skuName`, `meterName`, and `armSkuName`, never selecting `Basic`
  and never multiplying by vCores. Burstable v2 series (`Basv2`, `Balsv2`, `Batsv2`, `Bafsv2`)
  SHALL use the series per-vCore rule.
- Two candidate rows of the same rank with different prices or currencies SHALL fail with
  `InvalidArgument` mentioning ambiguity. A missing compute row SHALL fail with `NotFound` naming
  the size and region.

Storage (`1 GB/Month`):

- Storage SHALL select exact product `Azure Database for PostgreSQL Flex Server Storage` or
  `Azure Database for MySQL Flexible Server Storage`, `skuName` `Storage`, `meterName`
  `Storage Data Stored`, and unit `1 GB/Month`, never selecting `Storage ZRS`, IOPS, throughput,
  Paid IO, accelerated logs, SSD v2, Ultra Disk, or PMD rows.
- Compute and storage meters SHALL share one currency; mixed currencies SHALL fail with
  `InvalidArgument`.

#### Scenario: Whole-size row is never multiplied

- **WHEN** `GP_Standard_D4ds_v5` on PostgreSQL or `MO_Standard_E4ds_v5` on MySQL matches a 4-vCore
  whole-size row alongside per-vCore rows
- **THEN** the compute component is `row.RetailPrice * 730`, not `row.RetailPrice * 4 * 730`

#### Scenario: Ambiguous or missing meters fail cleanly

- **WHEN** two rows of the same rank have different prices, or no product matches the requested
  series
- **THEN** conflicting rows return `InvalidArgument` mentioning ambiguity and missing rows return
  `NotFound` naming the size and region

Tested by: TestGetProjectedCost_PostgreSQLFlex_SelectsEveryRowShapeAndRejectsDecoys, TestGetProjectedCost_MySQLFlex_SelectsEveryRowShapeAndRejectsDecoys, TestFlexServer_WholeSizeRow_NeverMultipliedByVCores, TestFlexServer_SeriesNameInOtherProducts_NeverSelected, TestFlexServer_SignedVersion_ReturnsInvalidArgument, TestFlexServer_NonASCIISize_ReturnsInvalidArgument, TestFlexServer_Errors_AmbiguityNotFoundCurrencyAndBounds

### Requirement: High availability, breakdown, and billing detail exclusions

Standalone servers SHALL emit breakdown components `compute` (`hourly * 730`) and `storage`
(`storagePrice * sizeGB`). When `highAvailability.mode` is `SameZone` or `ZoneRedundant`, the
quote SHALL add component `high_availability` equal to `compute + storage` and double the monthly
total. Otherwise `billing_detail` SHALL state that one server was priced, with high availability
off or not known. `billing_detail` SHALL name the compute row shape (`whole-size`, `per-vCore`, or
`Burstable BS`) and state that extra IOPS, throughput, performance tiers, backup storage, read
replicas, and extended support are not included. When `storageTier`, `storage.iops`,
`storage.ioScalingEnabled` (when enabled), or `storage.autoIoScaling` (when enabled) is set,
`billing_detail` SHALL state that its charge is not included.

#### Scenario: Zone-redundant HA doubles compute and storage

- **WHEN** PostgreSQL or MySQL Flexible Server sets `highAvailability.mode=ZoneRedundant`
- **THEN** `high_availability` equals `compute + storage` and `cost_per_month` equals
  `2 * (compute + storage)`

#### Scenario: Extra storage feature notes

- **WHEN** `storageTier=P30` or `storage.iops=3000` is set
- **THEN** `billing_detail` names that field and states its charge is not included
- **AND** disabled flags (`storage.ioScalingEnabled=false`, `storage.autoIoScaling=Disabled`) do
  not emit an extra-charge note

Tested by: TestFlexServer_HighAvailability_DoublesComputeAndStorage, TestFlexServer_HighAvailabilityNotPriced_BillingDetailSaysOneServer, TestFlexServer_ExtraStorageFeatureNotes_MentionedInBillingDetail

### Requirement: Cross-RPC agreement, unknown refusal, PricingSpec, and FOCUS mapping

`GetProjectedCost`, `GetActualCost`, `EstimateCost`, `GetPricingSpec`, `Supports`, and `DryRun`
SHALL agree on all accepted and refused inputs across descriptor `Sku`, flat tags, dotted tags,
and structured `attributes` objects. `EstimateCost` SHALL refuse a Pulumi unknown in region, size,
tier, storage, or HA inputs with `InvalidArgument` naming the field, while ignoring unknowns in
unpriced fields (such as `administratorLoginPassword`, `storage.iops`, or
`highAvailability.standbyAvailabilityZone`). `GetPricingSpec` SHALL return `per_hour` / `hour` at
the primary server hourly compute rate with `size_gb` in `metric_hints` and assumptions naming
`730 hours`, and SHALL keep a missing `size_gb` as `InvalidArgument`. `GetActualCost` FOCUS
records SHALL classify PostgreSQL Flexible Server as `Azure DB for PostgreSQL` and MySQL Flexible
Server as `Azure DB for MySQL`, both in category Database and subcategory `Relational Databases`,
with `list_unit_price` unset for multi-meter quotes.

#### Scenario: Unknown priced input refused in EstimateCost

- **WHEN** `EstimateCost` receives a Pulumi unknown for `sku.name`, `storage.storageSizeGB`,
  `storage.type`, or `highAvailability.mode`
- **THEN** it returns `InvalidArgument` naming that field
- **AND** an unknown in `administratorLoginPassword` or `storage.iops` still prices normally

#### Scenario: FOCUS service names match finops-toolkit Services.csv

- **WHEN** `GetActualCost` builds a FOCUS record for PostgreSQL or MySQL Flexible Server
- **THEN** `service_name` is `Azure DB for PostgreSQL` or `Azure DB for MySQL` with category
  Database and subcategory `Relational Databases`

Tested by: TestFlexServer_AllRPCs_AgreeOnValidAndRefusedInputs, TestEstimateCost_FlexServerUnknownInput_ReturnsInvalidArgument, TestEstimateCost_FlexServerUnpricedUnknown_StillPrices, TestGetPricingSpecEverySupportedType, TestGetPricingSpec_CoreComputedModeUsageMissing_ReturnsInvalidArgument, TestFocusServiceClass_EverySupportedType_MatchesMicrosoftMapping, TestHandleDryRunEverySupportedType
