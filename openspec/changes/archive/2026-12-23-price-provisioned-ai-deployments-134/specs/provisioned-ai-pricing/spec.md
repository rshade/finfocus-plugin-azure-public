## ADDED Requirements

### Requirement: Exact type recognition and near-miss refusal

The plugin SHALL recognize `cognitiveservices/Deployment`, `azure:cognitive/deployment:Deployment`,
and `azure-native:cognitiveservices:Deployment` by case-insensitive exact match only. Near-miss
tokens `azure:cognitive/account:Account`, `azure:cognitive/aIServices:AIServices`,
`azure-native:cognitiveservices:Account`, `azure-native:cognitiveservices:CommitmentPlan`,
`azure-native:machinelearningservices:OnlineDeployment`, and
`azure-native:machinelearningservices:EndpointDeployment` SHALL stay `Unimplemented`.

#### Scenario: Exact tokens accepted case-insensitively

- **WHEN** `COGNITIVESERVICES/DEPLOYMENT`, `AZURE:COGNITIVE/DEPLOYMENT:DEPLOYMENT`, or
  `AZURE-NATIVE:COGNITIVESERVICES:DEPLOYMENT` is priced with valid inputs
- **THEN** all six RPCs recognize and price the deployment

Tested by: TestAIDeployment_InputShapes_AllTokensTagsAndAttributes, TestAIDeployment_NearMissTokens_StayUnimplemented

### Requirement: Deployment type, units, and model provider validation

Deployment type SHALL accept `GlobalProvisionedManaged`, `DataZoneProvisionedManaged`, and
`ProvisionedManaged`, refuse pay-per-token SKUs (`Standard`, `GlobalStandard`, `DataZoneStandard`,
`GlobalBatch`, `DataZoneBatch`, `DeveloperTier`) as `InvalidArgument`, require positive integer
`sku.capacity` up to `1,000,000`, and accept documented `model.format` / `properties.model.format`
providers (`OpenAI`, `DeepSeek`, `Meta`, `Mistral AI`, `xAI`, and `Microsoft` with `MAI-*` model
names).

#### Scenario: Pay-per-token deployment refused on every RPC

- **WHEN** any pay-per-token SKU is sent to any RPC
- **THEN** it is refused as `InvalidArgument` without calling Azure

Tested by: TestGetProjectedCost_AIDeployment_EveryAcceptedProvider, TestAIDeployment_PayPerTokenNames_RefusedOnAllSixRPCsWithoutHTTP, TestAIDeployment_InvalidInputs_RefusedOnAllSixRPCsWithoutHTTP

### Requirement: Region handling and Foundry Models exact meter selection

`GlobalProvisionedManaged` without a region SHALL query without `armRegionName`, price when all
matching rows share price and currency, and return `InvalidArgument` asking for a region when they
differ. `DataZoneProvisionedManaged` and `ProvisionedManaged` without a region SHALL fail with no
HTTP call starting with `missing required fields: region`. Quotes SHALL filter by service
`Foundry Models`, product, and `SkuName`, selecting exact open Consumption `1/Hour` meters.
When `region` and `location` differ, every cost RPC SHALL use `region`.

#### Scenario: Regionless Global deployment with uniform prices

- **WHEN** `GlobalProvisionedManaged` has no region and matching rows share price and currency
- **THEN** all six RPCs succeed and `billing_detail` notes no region was given and Azure publishes
  the same price in every region

Tested by: TestGetProjectedCost_AIDeployment_OpenAIAndDeepSeekAllTypesWithDecoys, TestAIDeployment_RegionlessGlobal_EqualDifferentAndNotFound, TestAIDeployment_RegionAndLocationDiffer_EveryCostRPCQueriesRegion, TestAIDeployment_RegionlessDataZoneAndRegional_RefusedOnAllSixRPCsWithoutHTTP, TestAIDeployment_RegionalNotFoundAndDecoysOnly_NamesProviderTypeAndRegion, TestMapDescriptorToQuery_AIDeployment_FiltersByServiceProductAndSkuName

### Requirement: Cross-RPC agreement, EstimateCost unknowns, PricingSpec, and FOCUS

All six RPCs SHALL agree on accepted and refused inputs. `EstimateCost` SHALL refuse unknowns in
region, SKU, capacity, `model`, `model.format`, `properties`, `properties.model`, and
`properties.model.format` by name. `GetPricingSpec` SHALL return `per_hour` / `hour` at
`units * rate` with hint `sku.capacity`. FOCUS SHALL classify under `Azure AI Services` / AI and
Machine Learning / `AI Platforms` with `Units/Hour` (`hours * units`) without changing Cosmos DB.

#### Scenario: FOCUS record uses Units/Hour while Cosmos DB stays Hours

- **WHEN** `GetActualCost` prices a provisioned AI deployment over 24 hours
- **THEN** the FOCUS record uses `Units/Hour` and Cosmos DB `1/Hour` stays `Hours`

Tested by: TestAIDeployment_InputShapes_AllTokensTagsAndAttributes, TestAIDeployment_GetActualCost_TagOnlyPathReturnsInvalidArgument, TestEstimateCost_AIDeployment_UnknownInputsRefusedByName, TestGetActualCost_CosmosDB1PerHourFOCUS_UnchangedByAIDeployment, TestGetPricingSpecEverySupportedType
