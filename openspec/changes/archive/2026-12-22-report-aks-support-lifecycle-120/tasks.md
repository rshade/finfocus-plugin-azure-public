# Tasks: Report AKS Support Lifecycle from kubernetesVersion (#120)

## 1. Tests first

- [x] 1.1 Write unit tests in `internal/pricing/aks_lifecycle_test.go` covering both RPCs, Free (declared and defaulted), Standard, Premium, Standard with `support=lts`, Spot and Windows node pools, no version, unknown placeholder, over-long version, every advisory failure on Free and Standard, currency, per-tier query counts with a fresh calculator per RPC, no extra queries on `GetActualCost`/`GetPricingSpec`/`Supports`/`DryRun`, native/classic/Terraform inputs, non-AKS exclusions, dry run, SDK validators, and `pluginsdk.MergeSupportLifecycle`. Verify tests fail before implementation.

## 2. Implementation

- [x] 2.1 Add `internal/pricing/aks_lifecycle.go` implementing `aksSupportLifecycle` and `aksExtendedMonthlyCost`, and carry `supportLifecycle` on `monthlyQuote`.
- [x] 2.2 Gate lifecycle building through `quoteOptions` in `internal/pricing/cost.go` and `internal/pricing/aks.go` so only non-dry-run `GetProjectedCost` and `EstimateCost` compute it.
- [x] 2.3 Wire `WithProjectedCostSupportLifecycle` in `projectedOptions`, `WithEstimateSupportLifecycle` in `newEstimateResponse`, and flatten nested attributes in `descriptorFromEstimate` (`internal/pricing/calculator.go`).
- [x] 2.4 Update `TestGetProjectedCost_AKSAICRCluster_PricesInlinePools` in `internal/pricing/aks_pools_test.go` for the versioned Free AICR fixture (`kubernetesVersion: "1.30"`).

## 3. OpenSpec, docs, and verification

- [x] 3.1 Archive this OpenSpec change and update `openspec/specs/aks-pricing/spec.md` and `openspec/specs/estimate-cost/spec.md`.
- [x] 3.2 Update `CLAUDE.md`, `README.md`, and `ROADMAP.md` (tick #120; leave `CHANGELOG.md` untouched).
- [x] 3.3 Run `go build ./...`, `go vet ./...`, `go test -race ./internal/pricing/...`, `golangci-lint run --timeout=9m ./internal/pricing/...`, `make spec-check`, and `markdownlint-cli2` on changed markdown files.
