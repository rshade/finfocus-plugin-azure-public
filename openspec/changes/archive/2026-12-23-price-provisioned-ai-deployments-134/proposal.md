# Proposal: Price Provisioned Azure AI Model Deployments (#134)

## Why

Issue #134 adds retail cost estimation for provisioned Azure AI model deployments
(`cognitiveservices/Deployment`) from the public Azure Retail Prices API under service
`Foundry Models`.

## What Changes

- Add `internal/pricing/cognitiveservices.go` implementing deployment type, provisioned unit count,
  and model provider validation, regionless Global and regional queries by service, product, and
  `SkuName`, exact Consumption `1/Hour` meter selection, and monthly cost calculation
  (`units * rate * 730`).
- Extend `unknownEstimateFields` and `attributeText` in `internal/pricing/network_meter.go` so
  `EstimateCost` refuses Pulumi unknowns in two-level native `properties.model.format` as well as
  whole `model` and `properties` objects without changing any existing type's behavior.
- Wire `cognitiveservices/Deployment` into `mapper.go`, `cost.go`, `pricingspec.go`, and
  `focus.go` (`Azure AI Services` / AI and Machine Learning / `AI Platforms` with `Units/Hour`
  only for `provisioned_units`, keeping Cosmos DB and Application Gateway `1/Hour` FOCUS records
  unchanged).
- Add unit tests in `internal/pricing/cognitiveservices_test.go`, update catalog tests
  (`mapper_test.go`, `dry_run_test.go`, `pricing_spec_test.go`, `focus_test.go`), regenerate
  `manifest.json` and `manifest.yaml`, and add live integration tests in
  `examples/cognitiveservices_integration_test.go`.
- Update `docs/focus-mapping.md`, `README.md`, `CLAUDE.md`, and tick #134 in `ROADMAP.md`.

## Non-Goals

- Pay-per-token deployment types (`Standard`, `GlobalStandard`, `DataZoneStandard`, `GlobalBatch`,
  `DataZoneBatch`, `DeveloperTier`), which return `InvalidArgument` rather than a zero quote.
- Near-miss Cognitive Services and Machine Learning types (`Account`, `AIServices`,
  `CommitmentPlan`, `OnlineDeployment`, `EndpointDeployment`), which stay `Unimplemented`.
- Unlisted model providers or non-MAI Microsoft models (`InvalidArgument`; no product guessing).
- Reservations or Terraform `azurerm_*` mappings.
- Editing `CHANGELOG.md`, `testdata/oracle`, or `testdata/pulumi-real`.
- Changing any existing resource type's result, message, error code, or shared helper behavior.

## Capabilities

### New Capabilities

- `provisioned-ai-pricing`: Price provisioned Azure AI model deployments across all six RPCs.

### Modified Capabilities

- `resource-mapping`: Expand `SupportedResourceTypes()` to 32 canonical types, recognize exact
  classic and Azure Native deployment tokens, and support regionless `GlobalProvisionedManaged`.
- `supports-dry-run`: Accept regionless `GlobalProvisionedManaged` and report the explanatory
  missing-region message for regionless Data Zone and Regional deployments.
- `pricing-spec`: Return `per_hour` / `hour` at `units * rate` (`specRateFromUnitPrice`) with
  `sku.capacity` (`count`) metric hint.
- `focus-record`: Map `cognitiveservices/Deployment` to `Azure AI Services` / AI and Machine
  Learning / `AI Platforms` and map `1/Hour` to `Units/Hour` only for `provisioned_units`.

## Impact

- New files: `internal/pricing/cognitiveservices.go`, `internal/pricing/cognitiveservices_test.go`,
  `examples/cognitiveservices_integration_test.go`, `openspec/specs/provisioned-ai-pricing/spec.md`.
- Modified: `internal/pricing/network_meter.go`, `internal/pricing/mapper.go`,
  `internal/pricing/cost.go`, `internal/pricing/pricingspec.go`, `internal/pricing/focus.go`,
  `internal/pricing/mapper_test.go`, `internal/pricing/dry_run_test.go`,
  `internal/pricing/pricing_spec_test.go`, `internal/pricing/focus_test.go`, `manifest.json`,
  `manifest.yaml`, `docs/focus-mapping.md`, `README.md`, `CLAUDE.md`, `ROADMAP.md`.
