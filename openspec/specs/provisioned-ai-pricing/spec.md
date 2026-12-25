# provisioned-ai-pricing Specification

## Purpose

Price provisioned Azure AI model deployments (`cognitiveservices/Deployment`) from the public Azure
Retail Prices API under service `Foundry Models`, handling regionless Global deployments,
rejecting pay-per-token SKUs and unpriced providers, and emitting FOCUS `Units/Hour` records
without affecting any existing resource type.

## Requirements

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

#### Scenario: Near-miss tokens stay Unimplemented

- **WHEN** any near-miss Cognitive Services or Machine Learning token is sent to any RPC
- **THEN** cost, spec, and estimate RPCs return `Unimplemented`, and `Supports` and `DryRun`
  report the type unsupported without calling Azure

Tested by: TestAIDeployment_InputShapes_AllTokensTagsAndAttributes, TestAIDeployment_NearMissTokens_StayUnimplemented

### Requirement: Deployment type, units, and model provider validation

Deployment type SHALL be read from `sku.name`, descriptor `Sku`, or tag `sku` (accepting
`GlobalProvisionedManaged`, `DataZoneProvisionedManaged`, and `ProvisionedManaged` in any case).
Missing deployment type SHALL report missing field `sku`. Pay-per-token types (`Standard`,
`GlobalStandard`, `DataZoneStandard`, `GlobalBatch`, `DataZoneBatch`, `DeveloperTier`) SHALL return
`InvalidArgument` stating that the deployment is billed by tokens used, that the plan does not hold
token usage, and that only provisioned deployments are priced, never returning a zero quote. Any
other deployment type name SHALL return `InvalidArgument` listing all three accepted names.

Provisioned units SHALL be read from `sku.capacity` or tag `capacity` as a positive integer up to
`1,000,000`. Missing units SHALL report missing field `sku.capacity`; zero, negative, fractional,
over-limit, or non-numeric values SHALL return `InvalidArgument`.

Model provider SHALL be read from classic `model.format` or native `properties.model.format` (never
from a collapsed `model` tag) and SHALL match Microsoft's documented names ignoring case:
`OpenAI` -> `Azure OpenAI`, `DeepSeek` -> `Azure Deepseek Models`, `Meta` -> `Azure Llama Models`,
`Mistral AI` -> `Azure Mistral Models`, `xAI` -> `Azure Grok Models`, and `Microsoft` ->
`MAI Models` only when `model.name` or `properties.model.name` starts with `MAI-` (ignoring case).
Missing format SHALL report missing field `model.format`. Every other format, or a `Microsoft`
model that is not `MAI-*`, SHALL return `InvalidArgument` naming the unpriced provider.

#### Scenario: Pay-per-token deployment refused on every RPC

- **WHEN** `Standard`, `GlobalStandard`, `DataZoneStandard`, `GlobalBatch`, `DataZoneBatch`, or
  `DeveloperTier` is sent to any RPC
- **THEN** cost, spec, and estimate RPCs return `InvalidArgument` stating it is billed by tokens
  used, `Supports` reports unsupported, `DryRun` reports an invalid configuration, and no HTTP
  request is made

#### Scenario: Microsoft model requires MAI- prefix

- **WHEN** `model.format` is `Microsoft` and `model.name` is `MAI-DS-R1`
- **THEN** product `MAI Models` is queried
- **AND** when `model.name` is `Phi-4` or absent, all six RPCs return `InvalidArgument` without
  calling Azure

Tested by: TestGetProjectedCost_AIDeployment_EveryAcceptedProvider, TestAIDeployment_PayPerTokenNames_RefusedOnAllSixRPCsWithoutHTTP, TestAIDeployment_InvalidInputs_RefusedOnAllSixRPCsWithoutHTTP

### Requirement: Foundry Models exact meter selection and single-page queries

The plugin SHALL query service `Foundry Models` by `ServiceName`, `ProductName`, and `SkuName` so
each quote reads one page in a single HTTP request, selecting open `Consumption` `1/Hour` rows with
exact SKU and meter names: `Provisioned Managed Global` / `Provisioned Managed Global Unit`,
`Provisioned Managed Data Zone` / `Provisioned Managed Data Zone Unit`, and
`Provisioned Managed Regional` / `Provisioned Managed Regional Unit`. It SHALL ignore
`Provisioned Throughput Units` (`1/Month`), Overage, Available, `Az-Provisioned`, `Reservation`,
and closed rows. Monthly cost SHALL equal `units * rate * 730` under breakdown component
`provisioned_units`, and `billing_detail` SHALL name units, deployment type, model provider, and
place, and state that it is billed for every hour the deployment exists even when idle and that
reservations are not applied.

#### Scenario: Decoy rows ignored on regional and global pages

- **WHEN** a retail page contains `1/Month`, Overage, Available, `Az-Provisioned`, `Reservation`,
  and closed rows ahead of the real `1/Hour` `Consumption` row
- **THEN** the exact provisioned managed meter is selected in one HTTP request and monthly cost
  equals `units * rate * 730`

Tested by: TestGetProjectedCost_AIDeployment_OpenAIAndDeepSeekAllTypesWithDecoys, TestMapDescriptorToQuery_AIDeployment_FiltersByServiceProductAndSkuName, TestAIDeployment_RegionalNotFoundAndDecoysOnly_NamesProviderTypeAndRegion

### Requirement: Region handling for child deployments without location

With a region (descriptor `Region` or tags `region`/`location`), the plugin SHALL query that region
and return `NotFound` naming the model provider, deployment type, and region when no matching row
exists. When `region` and `location` differ, every cost RPC SHALL use `region`.

Without a region, `GlobalProvisionedManaged` SHALL be accepted by `Supports` and `DryRun` and SHALL
query without an `armRegionName` filter. When every matching row has the same price and currency,
the quote SHALL use it and `billing_detail` SHALL state that no region was given and that Azure
publishes the same price in every region. When matching rows differ in price or currency, the quote
SHALL return `InvalidArgument` asking for a region without picking one; when no row matches, it
SHALL return `NotFound`.

Without a region, `DataZoneProvisionedManaged` and `ProvisionedManaged` SHALL make no HTTP call and
SHALL return `InvalidArgument` starting with `missing required fields: region` and stating that the
price depends on the region, that a deployment does not carry its account's location, and that
region must be set to the account's location. The same message SHALL appear as the `Supports` reason and in `DryRun`
`configuration_errors`.

#### Scenario: Regionless Global deployment with uniform prices

- **WHEN** `GlobalProvisionedManaged` is priced without a region and matching rows across multiple
  regions share the same price and currency
- **THEN** all six RPCs succeed and `billing_detail` states no region was given and Azure publishes
  the same price in every region

#### Scenario: Regionless Data Zone or Regional deployment refused without HTTP

- **WHEN** `DataZoneProvisionedManaged` or `ProvisionedManaged` has no region
- **THEN** cost, spec, and estimate RPCs return `InvalidArgument` starting with
  `missing required fields: region`, `Supports` and `DryRun` report the same message, and no HTTP
  request is made

Tested by: TestAIDeployment_RegionlessGlobal_EqualDifferentAndNotFound, TestAIDeployment_RegionAndLocationDiffer_EveryCostRPCQueriesRegion, TestAIDeployment_RegionlessDataZoneAndRegional_RefusedOnAllSixRPCsWithoutHTTP, TestAIDeployment_RegionalNotFoundAndDecoysOnly_NamesProviderTypeAndRegion

### Requirement: Cross-RPC agreement, EstimateCost unknowns, PricingSpec, and FOCUS

`GetProjectedCost`, `GetActualCost`, `EstimateCost`, `GetPricingSpec`, `Supports`, and `DryRun`
SHALL agree on every accepted and refused input, including `EstimateCost` numeric capacity values.
`GetActualCost` with only request tags (lacking capacity and `model.format`) SHALL return
`InvalidArgument` without calling Azure. `EstimateCost` SHALL refuse Pulumi unknowns by field name
in `location`, `region`, `sku`, `sku.name`, `sku.capacity`, `capacity`, `model`, `model.format`,
`properties`, `properties.model`, and two-level `properties.model.format` without changing behavior
for any existing type. `GetPricingSpec` SHALL return `per_hour` / `hour` at `units * rate` (so
`rate * 730` equals projected monthly cost), usage hint `sku.capacity` (`count`), and an assumption
stating the rate covers all deployed units. FOCUS records SHALL classify the deployment as
`Azure AI Services` / `FOCUS_SERVICE_CATEGORY_MACHINE_LEARNING` / `AI Platforms` using unit
`Units/Hour`, quantity `window hours * units`, and the meter retail price as unit price; Cosmos DB
and Application Gateway `1/Hour` FOCUS records SHALL remain unchanged (`Hours` with unit price 0).

#### Scenario: Two-level native unknown refused by field name

- **WHEN** `EstimateCost` receives `properties: {model: {format: <unknown>}}`
- **THEN** it returns `InvalidArgument` naming `properties.model.format` without calling Azure

#### Scenario: FOCUS record uses Units/Hour while Cosmos DB stays Hours

- **WHEN** `GetActualCost` runs over 24 hours for 50 provisioned units at 1.0 USD/hour
- **THEN** the FOCUS record has `Azure AI Services`, `AI Platforms`, `Units/Hour`, quantity `1200`,
  and unit price `1.0`
- **AND** Cosmos DB `1/Hour` records continue using `Hours` with unit price `0`

Tested by: TestAIDeployment_InputShapes_AllTokensTagsAndAttributes, TestAIDeployment_GetActualCost_TagOnlyPathReturnsInvalidArgument, TestEstimateCost_AIDeployment_UnknownInputsRefusedByName, TestGetProjectedCost_AIDeployment_OpenAIAndDeepSeekAllTypesWithDecoys, TestGetActualCost_CosmosDB1PerHourFOCUS_UnchangedByAIDeployment, TestGetPricingSpecEverySupportedType
