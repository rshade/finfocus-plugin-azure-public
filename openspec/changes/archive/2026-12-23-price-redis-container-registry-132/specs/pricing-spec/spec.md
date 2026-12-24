## MODIFIED Requirements

### Requirement: Billing mode and unit per rate

Azure Cache for Redis and Azure Managed Redis SHALL use `per_hour` / `hour` at the running rate.
Azure Container Registry SHALL use `per_day` / `day`, winning over the storage meter.

#### Scenario: Container Registry spec uses per_day

- **WHEN** `GetPricingSpec` is called for `containerregistry/Registry` with or without storage
- **THEN** `billing_mode` is `per_day` and `unit` is `day`

Tested by: TestGetPricingSpecEverySupportedType, TestGetProjectedCost_ContainerRegistry_TiersStorageBoundariesAndExactDaysPerMonth, TestSpecRate_EveryBranch_ReturnsListedBillingMode

### Requirement: Metric hints name meters and usage inputs

`metric_hints` SHALL include `size_gb` (`GB`) for Container Registry and `shardCount` (`count`)
and `replicasPerPrimary` (`count`) for Azure Cache for Redis.

#### Scenario: Container Registry hints include size_gb

- **WHEN** `GetPricingSpec` is called for `containerregistry/Registry`
- **THEN** `metric_hints` includes `registry` (`1/Day`) and `size_gb` (`GB`)

Tested by: TestGetPricingSpecEverySupportedType
