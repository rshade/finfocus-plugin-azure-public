## MODIFIED Requirements

### Requirement: Billing mode and unit per rate

The spec SHALL use these billing modes and units:

- Virtual machine, App Service plan, AKS control plane, SQL compute, PostgreSQL and MySQL
  Flexible Server compute, Load Balancer included-rules meter, NAT Gateway, Public IP,
  Application Gateway, Azure Firewall, Azure Bastion, and VPN Gateway: `per_hour`, unit `hour`.
- Managed disk: `per_month`, unit `Month`.
- Blob storage and storage account: `per_gb_month`, unit `GB-month`.
- Functions Consumption: `per_second`, unit `GB-second`, rate from `Standard Execution Time`.
- Functions Premium: `per_vcpu_hour`, unit `vCPU-hour`, rate from `Premium vCPU Duration`.
- Cosmos DB provisioned: `per_ru`, unit `100 RU/s per hour`; serverless: `per_ru`, unit `1M RU`.
- Load Balancer with `rule_count=0` and `data_processed_gb`: `per_data_transfer_gb`, unit
  `GB processed`, rate from the data processed meter.
- Zero-cost resource types: `zero_cost`, empty unit, rate 0.
- A meter whose unit is not recognised: `not_implemented`.

#### Scenario: Load Balancer with no rules and processed data

- **WHEN** a Standard Load Balancer has `rule_count=0` and `data_processed_gb=100`
- **THEN** `GetProjectedCost` is 100 times the data processed price with only the data component
- **AND** the spec is `per_data_transfer_gb` with unit `GB processed` at the data processed price
- **AND** no assumption mentions the included rules meter

Tested by: TestGetPricingSpecEverySupportedType, TestGetPricingSpecPremiumFunctions, TestGetPricingSpec_UsageNotSupplied_ReturnsUnitRate, TestGetPricingSpec_LoadBalancerNoRulesWithData_ReportsProcessedDataRate, TestSpecRate_EveryBranch_ReturnsListedBillingMode

### Requirement: Metric hints name meters and usage inputs

`metric_hints` SHALL list each selected meter by its breakdown key with the meter's unit of
measure, then the usage inputs the quote reads, each once: `size_gb` (`GB`) for disks, storage,
SQL, PostgreSQL and MySQL Flexible Server, and Cosmos; `workerCount` (`count`) for App Service plans; `rule_count` (`count`) and
`data_processed_gb` (`GB`) for Load Balancer, NAT Gateway, and Azure Firewall; `sku.capacity`
(`count`) and `autoscaleConfiguration.minCapacity` (`count`) for Application Gateway; `scaleUnits`
(`count`) for Azure Bastion; `ru_per_second` (`RU/s`) for Cosmos;
`vcpu_count` (`vCPU`) and `memory_gib` (`GiB`) for Premium Functions; and
`agentPoolProfiles.N.count` (`count`) for AKS (or `node_pool_N_count` when `node_pool_N_*`
override tags were used). For SQL Database, `sql_license` (`1 Hour`) SHALL be listed separately
when the SQL licence is included and omitted when `licenseType=BasePrice`.

#### Scenario: AKS hints

- **WHEN** `GetPricingSpec` is called for an AKS cluster with two `node_pool_N_*` tag pools
- **THEN** the hints are `control_plane`, `node_pool_pool_1`, `node_pool_pool_2` with the meter
  units, and `node_pool_N_count` with unit `count`

#### Scenario: AKS hints without tag override

- **WHEN** `GetPricingSpec` is called for an AKS cluster using `agentPoolProfiles` or no pool tags
- **THEN** the usage input hint is `agentPoolProfiles.N.count` with unit `count`
- **AND** `node_pool_N_count` is not included

#### Scenario: SQL Database hints with and without Hybrid Benefit

- **WHEN** `GetPricingSpec` is called for `sql/Database` `GP_Gen5_2`
- **THEN** `metric_hints` lists `compute`, `storage`, `sql_license`, and `size_gb` when included,
  and omits `sql_license` when `licenseType=BasePrice`

Tested by: TestGetPricingSpecEverySupportedType, TestGetPricingSpecPremiumFunctions, TestSupportsDryRunAndPricingSpec_AKSDefaultTier_AgreesWithProjectedCost, TestGetPricingSpec_SQLLicenseIncludedAndBasePrice_MatchesAzureHourlyRate

### Requirement: Missing identity or core-computed usage is InvalidArgument

`GetPricingSpec` SHALL return `InvalidArgument` naming the field when a region or SKU is
missing, when a managed disk has no `size_gb` (it picks the tier), and when `size_gb` is missing
for blob storage, storage accounts, SQL Database, and PostgreSQL and MySQL Flexible Server, whose
modes core would multiply.

#### Scenario: Storage account without size

- **WHEN** `GetPricingSpec` is called for `storage/StorageAccount` without `size_gb`
- **THEN** the call fails with `InvalidArgument` and the message names `size_gb`

Tested by: TestGetPricingSpecMissingFieldNamesTheField, TestGetPricingSpec_IdentityMissing_ReturnsInvalidArgument, TestGetPricingSpec_CoreComputedModeUsageMissing_ReturnsInvalidArgument
