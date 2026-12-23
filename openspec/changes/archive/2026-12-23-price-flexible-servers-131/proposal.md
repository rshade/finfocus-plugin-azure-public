# Proposal: Price Azure Database for PostgreSQL and MySQL Flexible Server (#131)

## Why

Issue #131 adds retail cost estimation for Azure Database for PostgreSQL Flexible Server and Azure
Database for MySQL Flexible Server. Both services are common Pulumi workloads whose pricing combines
compute, provisioned storage, and optional high availability from the public Azure Retail Prices
API.

## What Changes

- Add `internal/pricing/flexibleserver.go` implementing PostgreSQL Flexible Server
  (`database/PostgreSQLFlexibleServer`, `azure:postgresql/flexibleServer:FlexibleServer`,
  `azure-native:dbforpostgresql:Server`) and MySQL Flexible Server
  (`database/MySQLFlexibleServer`, `azure:mysql/flexibleServer:FlexibleServer`,
  `azure-native:dbformysql:Server`) pricing across whole-size, per-vCore, Burstable BS, Burstable
  v2, M-series, and Confidential Compute rows while rejecting decoys (Single Server, Cosmos DB for
  PostgreSQL, HorizonDB, Extended Support, Backup Storage, Tuning Service, `Compute - Free`,
  `Storage ZRS`, IOPS, throughput, Paid IO, accelerated logs, and PMD).
- Generalize `refuseUnknownNetworkInputs` in `internal/pricing/network_meter.go` to
  `refuseUnknownEstimateInputs` with per-kind field lists, keeping the six fixed-fee networking
  types identical and refusing unknown region, size, tier, storage, and HA inputs on Flexible
  Server `EstimateCost` requests.
- Wire both types across `mapper.go`, `cost.go`, `pricingspec.go`, `focus.go`, and `calculator.go`,
  and regenerate `manifest.json` and `manifest.yaml`.
- Add unit tests in `internal/pricing/flexibleserver_test.go`, update supported-type coverage
  tables in `mapper_test.go`, `dry_run_test.go`, `pricing_spec_test.go`, `focus_test.go`, and
  `discovery_test.go`, and add live integration tests in
  `examples/flexible_server_integration_test.go`.
- Update `docs/focus-mapping.md`, `README.md`, `CLAUDE.md`, and tick #131 in `ROADMAP.md`.

## Non-Goals

- Single Server, Cosmos DB for PostgreSQL, HorizonDB, or database child resources (stay
  `Unimplemented`).
- `PremiumV2_LRS`, `UltraSSD_LRS`, extra IOPS, throughput, performance tiers, backup storage, read
  replicas, or extended support charges.
- Terraform `azurerm_*` mappings in `pkg/typeregistry`.
- Editing `CHANGELOG.md`, `testdata/oracle`, or `testdata/pulumi-real`.
- Changing any existing resource type's output, message, or error code.

## Capabilities

### New Capabilities

- `flexible-server-pricing`: Price Azure Database for PostgreSQL and MySQL Flexible Server compute,
  storage, and high availability across all six RPCs.

### Modified Capabilities

- `resource-mapping`: Expand `SupportedResourceTypes()` to 28 canonical types and recognize classic
  and Azure Native PostgreSQL and MySQL Flexible Server tokens.
- `focus-record`: Map PostgreSQL Flexible Server to `Azure DB for PostgreSQL` and MySQL Flexible
  Server to `Azure DB for MySQL`, both under Database / `Relational Databases`.
- `pricing-spec`: Document `per_hour` / `hour`, `size_gb` metric hint, and missing-`size_gb`
  `InvalidArgument` behavior for both Flexible Server types.

## Impact

- New files: `internal/pricing/flexibleserver.go`, `internal/pricing/flexibleserver_test.go`,
  `examples/flexible_server_integration_test.go`,
  `openspec/specs/flexible-server-pricing/spec.md`.
- Modified: `internal/pricing/network_meter.go`, `internal/pricing/calculator.go`,
  `internal/pricing/mapper.go`, `internal/pricing/cost.go`, `internal/pricing/pricingspec.go`,
  `internal/pricing/focus.go`, `internal/pricing/mapper_test.go`,
  `internal/pricing/dry_run_test.go`, `internal/pricing/pricing_spec_test.go`,
  `internal/pricing/focus_test.go`, `internal/pricing/discovery_test.go`, `manifest.json`,
  `manifest.yaml`, `docs/focus-mapping.md`, `README.md`, `CLAUDE.md`, `ROADMAP.md`.
