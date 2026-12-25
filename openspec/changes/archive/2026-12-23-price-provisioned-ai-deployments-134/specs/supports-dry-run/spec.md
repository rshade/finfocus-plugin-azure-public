## MODIFIED Requirements

### Requirement: Supports accepts complete supported descriptors

`Supports` SHALL accept `cognitiveservices/Deployment` with `GlobalProvisionedManaged`,
`sku.capacity`, and an accepted `model.format` without a region.

#### Scenario: Regionless Global deployment supported

- **WHEN** `Supports` receives `GlobalProvisionedManaged` with capacity and `model.format` and no
  region
- **THEN** `supported` is true without calling Azure

Tested by: TestAIDeployment_RegionlessGlobal_EqualDifferentAndNotFound

### Requirement: Empty provider is inferred from the type token

A type-only `DryRun` request for `cognitiveservices/Deployment` SHALL report
`resource_type_supported=true`, `configuration_valid=false`, and configuration errors naming the
missing identity fields (`sku`, `sku.capacity`, `model.format`).

#### Scenario: Regionless Data Zone deployment DryRun error matches Supports

- **WHEN** `DryRun` receives `DataZoneProvisionedManaged` without a region
- **THEN** `configuration_errors` starts with `missing required fields: region` and matches
  `Supports`

Tested by: TestAIDeployment_RegionlessDataZoneAndRegional_RefusedOnAllSixRPCsWithoutHTTP
