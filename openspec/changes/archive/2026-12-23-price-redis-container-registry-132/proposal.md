# Proposal: Price Azure Cache for Redis, Azure Managed Redis, and Azure Container Registry (#132)

## Why

Issue #132 adds retail cost estimation for Azure Cache for Redis (`cache/Redis`), Azure Managed
Redis (`cache/ManagedRedis`), and Azure Container Registry (`containerregistry/Registry`) from the
public Azure Retail Prices API.

## What Changes

- Add `DaysPerMonth = HoursPerMonth / 24.0` to `internal/estimation/cost.go` with unit tests in
  `internal/estimation/cost_test.go`.
- Add `internal/pricing/rediscache.go`, `internal/pricing/managedredis.go`, and
  `internal/pricing/containerregistry.go` implementing pricing, validation, and exact Consumption
  meter selection in the resource's region without Global fallback.
- Extend `unknownEstimateFields` in `internal/pricing/network_meter.go`, wire all three types in
  `mapper.go`, `cost.go`, `pricingspec.go`, and `focus.go`, add `per_day` to `specBillingModes()`
  and `1/Day` -> `Units/Day` to `focusPricingBasis`, and regenerate `manifest.json` and
  `manifest.yaml`.
- Add unit tests in `rediscache_test.go`, `managedredis_test.go`, and `containerregistry_test.go`,
  update catalog tests (`mapper_test.go`, `dry_run_test.go`, `pricing_spec_test.go`,
  `focus_test.go`, `manifest_test.go`), and add live integration tests in
  `examples/redis_registry_integration_test.go`.
- Update `docs/focus-mapping.md`, `README.md`, `CLAUDE.md`, and tick #132 in `ROADMAP.md`.

## Non-Goals

- Enterprise and Enterprise Flash Redis tiers (`InvalidArgument`).
- Near-miss Redis and Container Registry child resources (`Unimplemented`).
- Container Registry build tasks, geo-replication charges, connected registry, or data transfer.
- Terraform `azurerm_*` mappings in `pkg/typeregistry`.
- Editing `CHANGELOG.md`, `testdata/oracle`, or `testdata/pulumi-real`.
- Changing any existing resource type's output, message, or error code.

## Capabilities

### New Capabilities

- `redis-registry-pricing`: Price Azure Cache for Redis, Azure Managed Redis, and Azure Container
  Registry across all six RPCs.

### Modified Capabilities

- `resource-mapping`: Expand `SupportedResourceTypes()` to 31 canonical types and recognize classic
  and Azure Native Redis, Managed Redis, and Container Registry tokens.
- `pricing-spec`: Add `per_day` / `day` for Container Registry, `per_hour` at the running rate for
  both Redis types, and usage metric hints.
- `manifest`: Include `per_day` in `specBillingModes()` and regenerate `manifest.json` and
  `manifest.yaml`.
- `focus-record`: Map `1/Day` meters to `Units/Day` with quantity `hours / 24`, both Redis types to
  `Azure Cache for Redis` / Database / `Caching`, and Container Registry to
  `Azure Container Registry` / Compute / `Containers`.
- `cost-utilities`: Export `DaysPerMonth = HoursPerMonth / 24.0`.

## Impact

- New files: `internal/pricing/rediscache.go`, `internal/pricing/rediscache_test.go`,
  `internal/pricing/managedredis.go`, `internal/pricing/managedredis_test.go`,
  `internal/pricing/containerregistry.go`, `internal/pricing/containerregistry_test.go`,
  `examples/redis_registry_integration_test.go`, `openspec/specs/redis-registry-pricing/spec.md`.
- Modified: `internal/estimation/cost.go`, `internal/estimation/cost_test.go`,
  `internal/pricing/network_meter.go`, `internal/pricing/mapper.go`, `internal/pricing/cost.go`,
  `internal/pricing/pricingspec.go`, `internal/pricing/focus.go`, `internal/pricing/mapper_test.go`,
  `internal/pricing/dry_run_test.go`, `internal/pricing/pricing_spec_test.go`,
  `internal/pricing/focus_test.go`, `internal/pricing/manifest_test.go`, `manifest.json`,
  `manifest.yaml`, `docs/focus-mapping.md`, `README.md`, `CLAUDE.md`, `ROADMAP.md`.
