## MODIFIED Requirements

### Requirement: Flexible Server compute and storage meter selection

The plugin SHALL query the Azure Retail Prices API once per region and service
(`Azure Database for PostgreSQL` or `Azure Database for MySQL`) and SHALL select only open
(in force now) `Consumption` rows whose `productName` starts with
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
