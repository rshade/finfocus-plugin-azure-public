## MODIFIED Requirements

### Requirement: One spec per resource from the projected quote

For every supported resource type, `GetPricingSpec` SHALL return one spec that passes
`ValidatePricingSpec`, with provider `azure`, the descriptor's resource type and region, currency
`USD` (or the requested currency), source `azure-retail-prices`, and a non-empty SKU for
retail-priced types. `rate_per_unit` SHALL be the selected meter's retail price, not a monthly
total (not the price times 730) and not another meter's price; for SQL Database with the SQL
licence included, `rate_per_unit` SHALL be the hourly compute price plus the hourly SQL licence
for all vCores, and for `licenseType=BasePrice` it SHALL be the hourly compute price alone.
For a zero-cost resource type, region and SKU SHALL NOT be required, `billing_mode` SHALL be
`zero_cost`, `rate_per_unit` SHALL be 0, `unit` SHALL be empty, one assumption SHALL state there
is no direct charge, and `metric_hints` SHALL be empty.

#### Scenario: Virtual machine rate

- **WHEN** `GetPricingSpec` is called for `compute/VirtualMachine` with SKU `Standard_B1s` in
  `eastus` and the Linux meter retail price is 0.0104
- **THEN** `rate_per_unit` is 0.0104 and `billing_mode` is `per_hour` with unit `hour`

#### Scenario: SQL Database hourly rate with and without Hybrid Benefit

- **WHEN** `GetPricingSpec` is called for `sql/Database` `GP_Gen5_2` in `eastus`
- **THEN** `billing_mode` is `per_hour` with unit `hour`, `rate_per_unit` is 0.504366 when the SQL
  licence is included, and 0.304434 when `licenseType=BasePrice`

Tested by: TestGetPricingSpecEverySupportedType, TestGetPricingSpecPremiumFunctions, TestGetPricingSpec_SQLLicenseIncludedAndBasePrice_MatchesAzureHourlyRate

### Requirement: Billing mode and unit per rate

The spec SHALL use these billing modes and units:

- Virtual machine, App Service plan, AKS control plane, SQL compute, and the Load Balancer
  included-rules meter: `per_hour`, unit `hour`.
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

### Requirement: Modes core cannot read never use units core reads

Every retail-priced spec's `billing_mode` SHALL be a valid SDK billing mode, and a zero-cost
resource spec SHALL use `zero_cost` (which FinFocus core treats as non-billable). When core cannot
turn the mode into a monthly total, the unit SHALL NOT be one of core's fallback units (for
example `hour`, `gb`, `month`, `gb-month`), so core skips the spec instead of mispricing it.
`assumptions` SHALL NOT be empty, and a `per_hour` spec's assumptions SHALL state `730 hours`.

#### Scenario: Hourly spec assumptions

- **WHEN** a spec has mode `per_hour`
- **THEN** one assumption contains `730 hours`

Tested by: TestGetPricingSpec_EverySupportedType_ModeIsValidAndReadableOrSkipped, TestGetPricingSpec_LoadBalancerNoRulesWithData_ReportsProcessedDataRate
