## MODIFIED Requirements

### Requirement: One spec per resource from the projected quote

For every supported resource type, `GetPricingSpec` SHALL return one spec that passes
`ValidatePricingSpec`, with provider `azure`, the descriptor's resource type and region, currency
`USD`, source `azure-retail-prices`, and a non-empty SKU. `rate_per_unit` SHALL be the selected
meter's retail price, not a monthly total (not the price times 730) and not another meter's price;
for SQL Database with the SQL licence included, `rate_per_unit` SHALL be the hourly compute price
plus the hourly SQL licence for all vCores, and for `licenseType=BasePrice` it SHALL be the hourly
compute price alone.

#### Scenario: SQL Database hourly rate with and without Hybrid Benefit

- **WHEN** `GetPricingSpec` is called for `sql/Database` `GP_Gen5_2` in `eastus`
- **THEN** `billing_mode` is `per_hour` with unit `hour`, `rate_per_unit` is 0.504366 when the SQL
  licence is included, and 0.304434 when `licenseType=BasePrice`

Tested by: TestGetPricingSpecEverySupportedType, TestGetPricingSpecPremiumFunctions, TestGetPricingSpec_SQLLicenseIncludedAndBasePrice_MatchesAzureHourlyRate

### Requirement: Metric hints name meters and usage inputs

`metric_hints` SHALL list each selected meter by its breakdown key with the meter's unit of
measure, then the usage inputs the quote reads, each once: `size_gb` (`GB`) for disks, storage,
SQL, and Cosmos; `workerCount` (`count`) for App Service plans; `rule_count` (`count`) and
`data_processed_gb` (`GB`) for Load Balancer; `ru_per_second` (`RU/s`) for Cosmos;
`vcpu_count` (`vCPU`) and `memory_gib` (`GiB`) for Premium Functions; and
`agentPoolProfiles.N.count` (`count`) for AKS (or `node_pool_N_count` when `node_pool_N_*`
override tags were used). For SQL Database, `sql_license` (`1 Hour`) SHALL be listed separately
when the SQL licence is included and omitted when `licenseType=BasePrice`.

#### Scenario: SQL Database hints with and without Hybrid Benefit

- **WHEN** `GetPricingSpec` is called for `sql/Database` `GP_Gen5_2`
- **THEN** `metric_hints` lists `compute`, `storage`, `sql_license`, and `size_gb` when included,
  and omits `sql_license` when `licenseType=BasePrice`

Tested by: TestGetPricingSpecEverySupportedType, TestGetPricingSpecPremiumFunctions, TestSupportsDryRunAndPricingSpec_AKSDefaultTier_AgreesWithProjectedCost, TestGetPricingSpec_SQLLicenseIncludedAndBasePrice_MatchesAzureHourlyRate
