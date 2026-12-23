## MODIFIED Requirements

### Requirement: Billing mode and unit per rate

Provisioned Azure AI model deployments (`cognitiveservices/Deployment`) SHALL use `per_hour` /
`hour` at `units * rate` (`specRateFromUnitPrice`).

#### Scenario: Provisioned AI deployment spec matches projected cost

- **WHEN** `GetPricingSpec` is called for `cognitiveservices/Deployment`
- **THEN** `billing_mode` is `per_hour`, `unit` is `hour`, and `rate_per_unit * 730` equals
  projected monthly cost

Tested by: TestGetPricingSpecEverySupportedType, TestGetProjectedCost_AIDeployment_OpenAIAndDeepSeekAllTypesWithDecoys

### Requirement: Metric hints name meters and usage inputs

`metric_hints` SHALL include `provisioned_units` (`1/Hour`) and `sku.capacity` (`count`) for
`cognitiveservices/Deployment`.

#### Scenario: Provisioned AI deployment hints include sku.capacity

- **WHEN** `GetPricingSpec` is called for `cognitiveservices/Deployment`
- **THEN** `metric_hints` includes `provisioned_units` (`1/Hour`) and `sku.capacity` (`count`)

Tested by: TestGetPricingSpecEverySupportedType, TestGetProjectedCost_AIDeployment_OpenAIAndDeepSeekAllTypesWithDecoys
