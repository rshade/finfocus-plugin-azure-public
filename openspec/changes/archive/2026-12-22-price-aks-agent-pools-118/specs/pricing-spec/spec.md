## MODIFIED Requirements

### Requirement: Metric hints name meters and usage inputs

`metric_hints` SHALL list each selected meter by its breakdown key with the meter's unit of
measure, then the usage inputs the quote reads, each once: `size_gb` (`GB`) for disks, storage,
SQL, and Cosmos; `workerCount` (`count`) for App Service plans; `rule_count` (`count`) and
`data_processed_gb` (`GB`) for Load Balancer; `ru_per_second` (`RU/s`) for Cosmos;
`vcpu_count` (`vCPU`) and `memory_gib` (`GiB`) for Premium Functions; and
`agentPoolProfiles.N.count` (`count`) for AKS (or `node_pool_N_count` when `node_pool_N_*`
override tags were used).

#### Scenario: AKS hints without tag override

- **WHEN** `GetPricingSpec` is called for an AKS cluster using `agentPoolProfiles` or no pool tags
- **THEN** the usage input hint is `agentPoolProfiles.N.count` with unit `count`
- **AND** `node_pool_N_count` is not included

Tested by: TestGetPricingSpecEverySupportedType, TestGetPricingSpecPremiumFunctions, TestSupportsDryRunAndPricingSpec_AKSDefaultTier_AgreesWithProjectedCost
