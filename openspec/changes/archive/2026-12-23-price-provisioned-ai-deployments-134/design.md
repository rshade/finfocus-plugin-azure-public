# Design: Provisioned Azure AI Model Deployments (#134)

## Context

Provisioned Azure AI model deployments (`azure:cognitive/deployment:Deployment` and
`azure-native:cognitiveservices:Deployment`) reserve provisioned throughput units (PTUs) billed
hourly while deployed. Per Microsoft's documentation
(<https://learn.microsoft.com/en-us/azure/ai-services/openai/how-to/provisioned-throughput-onboarding>):
"Provisioned deployments (Regional, Data Zone, and Global) are charged at an hourly rate
($/PTU/hr) based on the number of PTUs deployed."

Azure publishes these meters in the public Retail Prices API under service `Foundry Models`,
alongside `1/Month` `Provisioned Throughput Units`, Overage, Available, `Az-Provisioned`, and
Reservation rows.

## Decisions

### Region handling for child deployments without location

A cognitive deployment is a child of an Azure Cognitive Services account. Its Pulumi inputs have
no `location` property, and FinFocus core extracts an Azure region only from the resource's own
`location` or `region` property. Real plan requests therefore arrive with no region.

- **With a region** (descriptor `Region` or tags `region`/`location`): query that region by
  `ServiceName`, `ProductName`, and `SkuName`. If no matching open Consumption `1/Hour` row
  exists, return `NotFound` naming the model provider, deployment type, and region.
- **`GlobalProvisionedManaged` without a region**: `Supports` and `DryRun` accept it without
  requiring a region. Cost and spec RPCs query without an `armRegionName` filter. If every matching
  row shares the same `RetailPrice` and currency, use that rate and state in `billing_detail` that
  no region was given and that Azure publishes the same price in every region. If matching rows
  differ in price or currency, return `InvalidArgument` asking for a region rather than picking one.
  If no matching rows exist, return `NotFound`.
- **`DataZoneProvisionedManaged` and `ProvisionedManaged` without a region**: regional and data
  zone rates vary by region (for example, `eastus` vs `swedencentral` in live retail rows queried
  2026-12-23). Reject immediately with no HTTP call using an error wrapping
  `ErrMissingRequiredFields` whose message starts with `missing required fields: region` and
  explains that the price depends on the region, that a deployment does not carry its account's
  location, and that region must be set to the account's location. The same message surfaces as `InvalidArgument` on
  cost, spec, and estimate RPCs, as `Supports` `reason`, and in `DryRun` `configuration_errors`.

### Type recognition, inputs, and provider mapping (`internal/pricing/cognitiveservices.go`)

- Match `cognitiveservices/Deployment`, `azure:cognitive/deployment:Deployment`, and
  `azure-native:cognitiveservices:Deployment` by exact case-insensitive comparison only. Near-miss
  tokens (`Account`, `AIServices`, `CommitmentPlan`, `OnlineDeployment`, `EndpointDeployment`)
  stay `Unimplemented`.
- Deployment type reads `sku.name`, descriptor `Sku`, or tag `sku` (ignoring collapsed
  `{"capacity": N}` single-field objects so missing `name` reports missing `sku`). Accept
  `GlobalProvisionedManaged`, `DataZoneProvisionedManaged`, and `ProvisionedManaged`. Refuse
  pay-per-token types (`Standard`, `GlobalStandard`, `DataZoneStandard`, `GlobalBatch`,
  `DataZoneBatch`, `DeveloperTier`) as `InvalidArgument` explaining that they are billed by tokens
  used and the plan does not hold token usage, never returning a zero quote. Refuse any other SKU
  name listing the three accepted provisioned names.
- Units read `sku.capacity` or tag `capacity` as a positive integer up to `1,000,000`.
- Model provider reads dotted `model.format` or `properties.model.format` (never the collapsed
  `model` tag) and maps exact documented names ignoring case: `OpenAI` (`Azure OpenAI`),
  `DeepSeek` (`Azure Deepseek Models`), `Meta` (`Azure Llama Models`), `Mistral AI`
  (`Azure Mistral Models`), `xAI` (`Azure Grok Models`), and `Microsoft` (`MAI Models`) only when
  `model.name` or `properties.model.name` starts with `MAI-` (checked with constant ASCII prefix
  length, never slicing by a lower-cased offset). Every other format or non-MAI Microsoft model is
  `InvalidArgument`.
- Query `ServiceName = "Foundry Models"`, `ProductName`, and `SkuName` (`Provisioned Managed
  Global`, `Provisioned Managed Data Zone`, `Provisioned Managed Regional`) so one page answers a
  quote in one HTTP request. Select exact open `Consumption` `1/Hour` meters (`... Unit`) via
  `selectExactMeter`. Monthly cost is `units * rate * 730` under component `provisioned_units`.

### PricingSpec, FOCUS, and EstimateCost unknowns

- `GetPricingSpec` sets `specRateFromUnitPrice = true` with `unitPrice = units * rate`, returning
  `per_hour` / `hour` so `rate * 730` equals projected monthly cost, with usage hint `sku.capacity`
  (`count`) and an assumption stating the rate covers all deployed units.
- FOCUS maps `cognitiveservices/Deployment` to `Azure AI Services` /
  `FOCUS_SERVICE_CATEGORY_MACHINE_LEARNING` / `AI Platforms` (per finops-toolkit `Services.csv` for
  `microsoft.cognitiveservices/accounts`). `focusPricingBasis` maps `1/Hour` to `Units/Hour` with
  quantity `window hours * units` and unit price `meter.price` ONLY when
  `meter.key == "provisioned_units"`, leaving Cosmos DB (`ru`) and Application Gateway (`fixed`)
  `1/Hour` records untouched (`Hours` with unit price 0).
- `attributeText` in `internal/pricing/network_meter.go` walks dot-separated segments so two-level
  native `properties.model.format` and whole `model`/`properties` objects are checked by
  `refuseUnknownEstimateInputs` without altering 0-dot or 1-dot behavior for existing types.

## Verification

- Unit tests in `internal/pricing/cognitiveservices_test.go` verify all three deployment types for
  OpenAI and DeepSeek against every decoy, all six providers, regionless Global (equal, differing,
  empty), regionless Data Zone and Regional across all six RPCs with zero HTTP calls, every
  pay-per-token SKU, capacity bounds and errors, all input shapes, `EstimateCost` unknowns,
  tag-only `GetActualCost`, near-miss tokens, single-request caching, and Cosmos DB FOCUS parity.
- Live integration tests in `examples/cognitiveservices_integration_test.go` verify OpenAI Global
  without a region, OpenAI Regional in `eastus`, and DeepSeek Data Zone in `swedencentral` under
  `-tags=integration`.
