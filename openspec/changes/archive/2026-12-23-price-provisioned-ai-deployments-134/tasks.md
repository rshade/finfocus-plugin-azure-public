# Tasks: Price Provisioned Azure AI Model Deployments (#134)

## 1. Tests first

- [x] 1.1 Write failing unit tests in `internal/pricing/cognitiveservices_test.go` covering all three deployment types on decoy-filled pages, all six model providers, regionless Global (equal, differing, empty), regionless Data Zone and Regional on all six RPCs without HTTP, every pay-per-token SKU, capacity errors, all input shapes, `EstimateCost` unknowns (including two-level `properties.model.format`), tag-only `GetActualCost`, near-miss tokens, single-request caching, and Cosmos DB FOCUS invariance.

## 2. Implementation and wiring

- [x] 2.1 Implement `internal/pricing/cognitiveservices.go`.
- [x] 2.2 Extend `unknownEstimateFields` and `attributeText` in `internal/pricing/network_meter.go`, and wire `cognitiveservices/Deployment` into `mapper.go`, `cost.go`, `pricingspec.go`, and `focus.go`.
- [x] 2.3 Update catalog test tables (`mapper_test.go`, `dry_run_test.go`, `pricing_spec_test.go`, `focus_test.go`) and regenerate `manifest.json` and `manifest.yaml`.

## 3. OpenSpec, docs, integration tests, and verification

- [x] 3.1 Add `openspec/specs/provisioned-ai-pricing/spec.md`, update `resource-mapping`, `supports-dry-run`, `pricing-spec`, and `focus-record`, and archive `openspec/changes/archive/2026-12-23-price-provisioned-ai-deployments-134/`.
- [x] 3.2 Update `docs/focus-mapping.md`, `README.md`, `CLAUDE.md`, and tick #134 in `ROADMAP.md`.
- [x] 3.3 Add live integration tests in `examples/cognitiveservices_integration_test.go` and run `go build ./...`, `go vet ./...`, `go vet -tags=integration ./...`, `go test -race ./...`, `golangci-lint run --timeout=9m ./...`, `make spec-check`, and `markdownlint-cli2`.
