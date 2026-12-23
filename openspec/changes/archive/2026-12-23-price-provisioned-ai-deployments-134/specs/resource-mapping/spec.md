## MODIFIED Requirements

### Requirement: Supported types map to Azure services

`SupportedResourceTypes` SHALL list thirty-two sorted canonical types, adding
`cognitiveservices/Deployment`.

#### Scenario: Supported types list includes cognitiveservices/Deployment

- **WHEN** `SupportedResourceTypes()` is called
- **THEN** it returns 32 sorted canonical types including `cognitiveservices/Deployment`

Tested by: TestSupportedResourceTypes

### Requirement: Case-insensitive types and Pulumi type tokens

The classifier SHALL accept `azure:cognitive/deployment:Deployment` and
`azure-native:cognitiveservices:Deployment`.

#### Scenario: Classic and native deployment tokens accepted

- **WHEN** either classic or native deployment token is mapped
- **THEN** it maps to service `Foundry Models`

Tested by: TestAIDeployment_InputShapes_AllTokensTagsAndAttributes, TestMapDescriptorToQuery_AIDeployment_FiltersByServiceProductAndSkuName

### Requirement: Missing fields are reported together as InvalidArgument

For `cognitiveservices/Deployment`, `GlobalProvisionedManaged` SHALL NOT require a region, while
`DataZoneProvisionedManaged` and `ProvisionedManaged` without a region SHALL return an error
wrapping `ErrMissingRequiredFields` starting with `missing required fields: region` and explaining
that the price depends on the region and that region must be set to the account's location.

#### Scenario: Regionless Data Zone deployment reports missing region

- **WHEN** `MapDescriptorToQuery` receives `DataZoneProvisionedManaged` without a region
- **THEN** it wraps `ErrMissingRequiredFields` starting with `missing required fields: region`

Tested by: TestAIDeployment_RegionlessDataZoneAndRegional_RefusedOnAllSixRPCsWithoutHTTP, TestMapDescriptorToQuery_AIDeployment_FiltersByServiceProductAndSkuName
