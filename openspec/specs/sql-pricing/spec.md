# sql-pricing Specification

## Purpose

Price Azure SQL Database General Purpose Gen5 provisioned compute, storage, and SQL licence (or
Azure Hybrid Benefit via `licenseType=BasePrice`) from the Retail Prices API, including zone
redundancy, and refuse the purchasing models the plugin does not price.

## Requirements

### Requirement: SQL mapping and queries

`sql/Database` and `azure:sql/database:Database` SHALL map to service `SQL Database` with empty
`ArmSkuName` and `ProductName` in the mapped query and currency `USD` by default. Missing `vcores`
on the tag form SHALL be `ErrMissingRequiredFields` naming `vcores`. A type that only starts with
`sql/database`, and `mysql/database`, SHALL be `ErrUnsupportedResourceType`, and
`GetProjectedCost` SHALL return `Unimplemented` for them without naming `AZ-2.7`. Pricing SHALL
make one query per product: compute and storage in the resource region, plus
`SQL Database Single/Elastic Pool General Purpose - SQL License` in `Global` (or `US Gov` when the
resource region starts with `usgov`) unless `licenseType` is `BasePrice`, each filtered by
service, product, `priceType eq 'Consumption'`, and the requested currency, never by `armSkuName`.

#### Scenario: Three product queries when licence is included

- **WHEN** SKU `GP_Gen5_2` with `size_gb=100` and `currency=EUR` is priced without `BasePrice`
- **THEN** exactly three queries are sent: compute and storage in `eastus`, and
  `SQL Database Single/Elastic Pool General Purpose - SQL License` in `Global`
- **AND** each filter contains `currencyCode eq 'EUR'` and none contains `GP_Gen5_2`

Tested by: TestMapDescriptorToQuerySQLDatabase, TestSQLQueryUsesProductNotArmSKU, TestGetProjectedCostSQLPrefixIsUnsupported, TestGetProjectedCost_SQLLicenseCurrency_PropagatesAndRejectsMismatch

### Requirement: GP Gen5 compute and storage

Compute SHALL use SKU `{n} vCore`, meter `vCore`, unit `1 Hour`, and monthly `retailPrice * 730`
without multiplying by n. Storage SHALL use meter `General Purpose Data Stored`, unit
`1 GB/Month`, and monthly `retailPrice * size_gb` without multiplying by 730. Components SHALL be
`compute`, `storage`, and `sql_license` (unless `licenseType` is `BasePrice`), `unit_price` SHALL
be the hourly compute price plus the hourly SQL licence for all vCores when included (compute alone
for `BasePrice`), and `cost_per_month` SHALL be the component sum. The SKU SHALL be `GP_Gen5_{n}`
in any case, or tags `tier` (`GeneralPurpose` or `GP`), `hardware` (`Gen5`), and `vcores`;
`sizeGb` SHALL alias `size_gb`. The SKU SHALL win over the tags.

#### Scenario: Two vCores and 100 GB

- **WHEN** SKU `GP_Gen5_2` with `size_gb=100` is priced
- **THEN** `compute` is the `2 vCore` price times 730, `storage` is the stored price times 100, and
  `sql_license` is the licence price times 2 times 730

#### Scenario: SKU beats `vcores` tag

- **WHEN** SKU `GP_Gen5_2` has tag `vcores=8`
- **THEN** `compute` is the `2 vCore` price times 730 and `sql_license` is billed for 2 vCores

Tested by: TestGetProjectedCostSQLGPGen5FromFixture, TestGetProjectedCostSQLSKUBeatsTags, TestGetProjectedCostSQLOverGRPC

### Requirement: SQL licence and Azure Hybrid Benefit

`licenseType` empty, `LicenseIncluded` (any case), or the Pulumi unknown placeholder SHALL add
component `sql_license` equal to `retailPrice * vcores * 730` from product
`SQL Database Single/Elastic Pool General Purpose - SQL License` (SKU `vCore`, meter `vCore`, unit
`1 Hour`, type `Consumption`), queried at region `Global` or `US Gov` when the resource region
starts with `usgov` (case-insensitive) in the resource's currency. `unit_price` SHALL equal the
hourly compute price plus the hourly SQL licence for all vCores, `meters` SHALL list compute,
storage, optional zone compute, and `sql_license` separately, `billing_detail` SHALL state that
the SQL licence is included, and cache expiry SHALL be the earliest of all fetched pages.

`licenseType` `BasePrice` (any case) SHALL omit `sql_license`, SHALL NOT query the licence product,
SHALL keep `unit_price` at the hourly compute price alone, and SHALL include the Azure Hybrid
Benefit note in `billing_detail` stating that the licence is already paid and not included. Any
other `licenseType` value SHALL return `InvalidArgument` naming `licenseType` across
`GetProjectedCost`, `GetPricingSpec`, `Supports`, and `DryRun`. Both `azure-native:sql:Database`
and `azure:mssql/database:Database` SHALL read `licenseType` from dotted tags and `attributes`.

#### Scenario: Included versus BasePrice in `eastus`

- **WHEN** `GP_Gen5_2` with `size_gb=100` is priced in `eastus`
- **THEN** `cost_per_month` is 379.69 with `sql_license` included and `unit_price` is compute plus
  2 vCores of licence (0.504366)
- **AND** with `licenseType=BasePrice`, `cost_per_month` is 233.74 with no `sql_license` component,
  no licence query, `unit_price` equal to compute alone (0.304434), and the Azure Hybrid Benefit
  note in `billing_detail`

#### Scenario: US Gov licence region

- **WHEN** `GP_Gen5_2` with `size_gb=100` is priced in `usgovvirginia` without `BasePrice`
- **THEN** the licence query filters `armRegionName eq 'US Gov'` and bills the US Gov per-vCore
  licence rate

#### Scenario: Invalid `licenseType`

- **WHEN** `licenseType=BYOL` is passed for `GP_Gen5_2`
- **THEN** `GetProjectedCost` and `GetPricingSpec` return `InvalidArgument` naming `licenseType`
  without calling Azure, `Supports` reports unsupported, and `DryRun` reports an invalid
  configuration

Tested by: TestGetProjectedCost_SQLLicenseIncludedAndBasePrice_MatchesExactEastUS, TestGetProjectedCost_SQLZoneRedundantLicense_BilledOnceOrOmitted, TestGetProjectedCost_SQLLicenseTypeInvalid_ReturnsInvalidArgument, TestGetProjectedCost_SQLLicenseRegion_SelectsGlobalOrUSGov, TestGetProjectedCost_SQLLicenseCurrency_PropagatesAndRejectsMismatch, TestGetProjectedCost_SQLPulumiNativeAndClassicLicense_ReadsTagsAndAttributes, TestGetProjectedCost_SQLCacheExpiry_UsesEarliestOfAllPages

### Requirement: Zone redundancy replaces storage

Tag `zone_redundant=true`, or Pulumi `zoneRedundant=true`, SHALL add component
`zone_redundancy_compute` from meter `Zone Redundancy vCore` (SKU `{n} vCore Zone Redundancy`)
times 730, and SHALL bill storage on meter `General Purpose Zone Redundancy Data Stored` instead
of `General Purpose Data Stored`. The SQL licence SHALL be billed once when included and NOT
duplicated for zone redundancy. `zone_redundant=false` SHALL omit the zone components. The pricing
spec for a zone-redundant database SHALL list one storage meter.

#### Scenario: Zone-redundant `eastus` totals

- **WHEN** `GP_Gen5_2` with `zone_redundant=true` is priced in `eastus`
- **THEN** `cost_per_month` is 524.53 for 100 GB and 731.53 for 1000 GB with the licence included
- **AND** `cost_per_month` is 378.58 for 100 GB with `licenseType=BasePrice`

#### Scenario: No local storage row

- **WHEN** the storage page has no `General Purpose Data Stored` row
- **THEN** a zone-redundant quote still succeeds at the zone storage rate

Tested by: TestGetProjectedCost_SQLZoneRedundant_StorageUsesZoneRate, TestGetProjectedCost_SQLZoneRedundantWithoutLocalStorageRow_PricesZoneStorage, TestGetPricingSpec_SQLZoneRedundant_ListsOneStorageMeter, TestSQLRequestFrom_PulumiZoneRedundant_EnablesZoneRedundancy, TestGetProjectedCostSQLGPGen5FromFixture, TestGetProjectedCost_SQLZoneRedundantLicense_BilledOnceOrOmitted

### Requirement: Missing meters are NotFound

A missing `{n} vCore` row (even with the 1-vCore unit row present), a missing zone vCore row, a
missing zone storage row on a zone-redundant quote, a missing paid storage row (with only
`General Purpose Data Stored - Free` present), or a missing SQL licence row when the licence is
included SHALL return `NotFound`. A missing SQL licence row SHALL name the SQL licence and SHALL
NEVER fall back to a lower price.

#### Scenario: Only the free storage row

- **WHEN** the storage page has the free meter but no paid `General Purpose Data Stored` row
- **THEN** the call fails with `NotFound`

#### Scenario: Missing SQL licence row

- **WHEN** the SQL licence query returns no matching row for the target licence region
- **THEN** the call fails with `NotFound` naming the SQL licence

Tested by: TestGetProjectedCostSQLMissingVCoreRowIsNotFound, TestGetProjectedCostSQLMissingZoneVCoreRowIsNotFound, TestGetProjectedCost_SQLZoneRedundantWithoutZoneStorageRow_ReturnsNotFound, TestGetProjectedCostSQLMissingPaidStorageIsNotFound, TestGetProjectedCost_SQLMissingLicenseRow_ReturnsNotFound

### Requirement: Other models are Unimplemented

DTU (`S0`), serverless (`GP_S_Gen5_2`), Business Critical (`BC_Gen5_2`), Hyperscale
(`HS_Gen5_2`), and other hardware (`GP_Fsv2_2`) SHALL return `Unimplemented` with a message
naming the model and `AZ-2.7`, including when `licenseType=BasePrice` is set.

#### Scenario: Business Critical

- **WHEN** SKU `BC_Gen5_2` is priced
- **THEN** the call fails with `Unimplemented` and the message contains `Business Critical` and
  `AZ-2.7`

#### Scenario: Business Critical with BasePrice

- **WHEN** SKU `BC_Gen5_2` with `licenseType=BasePrice` is priced
- **THEN** the call fails with `Unimplemented` and the message contains `Business Critical` and
  `AZ-2.7`

Tested by: TestGetProjectedCostSQLRefusesOtherModels, TestGetProjectedCost_SQLLicenseTypeInvalid_ReturnsInvalidArgument

### Requirement: Required fields and Pulumi SKU

A missing region, `size_gb`, or `vcores` SHALL be `InvalidArgument` naming the field. The SKU
SHALL be classic `skuName`, or native `sku.name` plus `sku.capacity` appended only to `GP_`,
`BC_`, and `HS_` names (`GP_Gen5` and 4 is `GP_Gen5_4`). A vCore name with no capacity, or a
non-numeric or negative capacity, SHALL be `InvalidArgument`.

#### Scenario: Native capacity

- **WHEN** `azure-native:sql:Database` has `Sku` `GP_Gen5` and tag `sku.capacity=4`
- **THEN** the quote succeeds and `billing_detail` names `GP_Gen5_4`

#### Scenario: Native without capacity

- **WHEN** `Sku` is `GP_Gen5` and `sku.capacity` is absent
- **THEN** the call fails with `InvalidArgument` naming `sku.capacity`

Tested by: TestGetProjectedCostSQLMissingFields, TestSQLDatabaseSKU_RealPulumiProperties_ComposesVCoreSKU, TestGetProjectedCost_NativeSQLWithCapacity_PricesVCores, TestGetProjectedCost_NativeSQLWithoutCapacity_ReturnsInvalidArgument
