# Tasks: Default AKS tier to Free and price `agentPoolProfiles` (#118)

## 1. Fixtures and tests first

- [x] 1.1 Commit the AICR cluster inputs fixture (`internal/pricing/testdata/pulumi-real/aicr-aks-inputs.json`) and live `eastus` Consumption rows (`internal/pricing/testdata/retail/aks/standard_d4s_v3_eastus.json`, `standard_nd96isr_h100_v5_eastus.json`), and document them in the folder READMEs.
- [x] 1.2 Update the two "missing tier" test cases in `internal/pricing/aks_test.go`, add `azure-native/aks` to `realPlanMustPass()` in `internal/pricing/real_plan_test.go`, and add table-driven tests in `internal/pricing/aks_pools_test.go`. Verify: new tests fail before implementation.

## 2. Implementation

- [x] 2.1 Implement `aksTierUnknown` and `sku.name` reading in `internal/pricing/pulumi_sku.go`, default omitted tier to Free in `internal/pricing/aks.go` and `internal/pricing/mapper.go`, and append the defaulted-tier and standalone `AgentPool` guidance notes.
- [x] 2.2 Add `internal/pricing/aks_pools.go` to parse `agentPoolProfiles.<i>.*` in numeric index order with OS, Spot priority, count/autoscaling rules, and truncation checks; extend `aksNodeResource` and `vmOSWindows` (`internal/pricing/vm_input.go`); keep `node_pool_N_*` tags as explicit override.
- [x] 2.3 Update `GetPricingSpec` AKS usage input hint (`internal/pricing/pricingspec.go`, `internal/pricing/cost.go`) and filter `serviceName`/`armSkuName` in `retailFakeItems` (`internal/pricing/cost_test.go`). Verify: `go test -race ./internal/pricing/...` passes.

## 3. OpenSpec, docs, and verification

- [x] 3.1 Create the archived OpenSpec change and update `openspec/specs/aks-pricing/spec.md` and `openspec/specs/pricing-spec/spec.md`.
- [x] 3.2 Update `CLAUDE.md`, `README.md`, and `ROADMAP.md` (leaving `CHANGELOG.md` untouched).
- [x] 3.3 Run `go build ./...`, `go vet ./...`, `go test -race ./internal/pricing/...`, `golangci-lint run --timeout=9m ./internal/pricing/...`, `make spec-check`, and `markdownlint-cli2` on changed markdown files.
