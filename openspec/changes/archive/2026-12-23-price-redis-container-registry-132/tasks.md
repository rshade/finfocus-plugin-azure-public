# Tasks: Price Azure Cache for Redis, Azure Managed Redis, and Azure Container Registry (#132)

## 1. Tests first

- [x] 1.1 Write failing unit tests in `internal/estimation/cost_test.go`, `internal/pricing/rediscache_test.go`, `internal/pricing/managedredis_test.go`, and `internal/pricing/containerregistry_test.go` covering every tier on decoy-filled pages, shards/replicas/HA, storage boundaries, exact `730/24` scaling, every refusal on all six RPCs, all input shapes, `EstimateCost` unknowns, `DryRun`, `GetPricingSpec`, FOCUS, and near-miss tokens.

## 2. Implementation and wiring

- [x] 2.1 Add `DaysPerMonth = HoursPerMonth / 24.0` to `internal/estimation/cost.go`.
- [x] 2.2 Implement `internal/pricing/rediscache.go`, `internal/pricing/managedredis.go`, and `internal/pricing/containerregistry.go`.
- [x] 2.3 Wire all three types into `network_meter.go`, `mapper.go`, `cost.go`, `pricingspec.go`, and `focus.go`.
- [x] 2.4 Update catalog test tables (`mapper_test.go`, `dry_run_test.go`, `pricing_spec_test.go`, `focus_test.go`, `manifest_test.go`) and regenerate `manifest.json` and `manifest.yaml`.

## 3. OpenSpec, docs, integration tests, and verification

- [x] 3.1 Add `openspec/specs/redis-registry-pricing/spec.md`, update `resource-mapping`, `pricing-spec`, `manifest`, `focus-record`, and `cost-utilities`, and archive `openspec/changes/archive/2026-12-23-price-redis-container-registry-132/`.
- [x] 3.2 Update `docs/focus-mapping.md`, `README.md`, `CLAUDE.md`, and tick #132 in `ROADMAP.md`.
- [x] 3.3 Add live integration tests in `examples/redis_registry_integration_test.go` and run `go build ./...`, `go vet ./...`, `go vet -tags=integration ./...`, `go test -race ./...`, `golangci-lint run --timeout=9m ./...`, `make spec-check`, and `markdownlint-cli2`.
