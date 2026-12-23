# Tasks: Report Windows VM Licence-Included and Hybrid Benefit Costs (#135)

## 1. Tests first

- [x] 1.1 Write unit tests in `internal/pricing/license_costs_test.go` covering Windows with and without `licenseType` (case-insensitive and non-AHB values), Linux, Spot, scale sets (count > 1 and count 0), missing rows, zero-priced rows, native and classic dotted tags and attributes, the native `EstimateCost` Windows bug, dry run, query count, and SDK validators. Verify tests fail before implementation.

## 2. Implementation

- [x] 2.1 Add `internal/pricing/license_costs.go` with `licenseCosts` and `vmLicenseCosts`, and carry `license` on `monthlyQuote`.
- [x] 2.2 Wire `WithProjectedCostLicense` in `projectedOptions` (`internal/pricing/cost.go`) and `WithEstimateLicense` in `newEstimateResponse` (`internal/pricing/alternatives.go`), clearing licence fields on projected dry-run requests.
- [x] 2.3 Fix `estimateVMCost` (`internal/pricing/calculator.go`) to reuse `descriptorFromEstimate`, `vmOSWindows`, `vmHybridLicense`, `selectVMProduct`, and `vmLicenseCosts`, and treat `"[]"` as unset in `hasBlockTag` (`internal/pricing/vm_input.go`).

## 3. OpenSpec, docs, and verification

- [x] 3.1 Archive this OpenSpec change and update `openspec/specs/vm-pricing/spec.md` and `openspec/specs/estimate-cost/spec.md`.
- [x] 3.2 Update `CLAUDE.md`, `README.md`, and `ROADMAP.md` (tick #135; leave `CHANGELOG.md` untouched).
- [x] 3.3 Run `go build ./...`, `go vet ./...`, `go test -race ./internal/pricing/...`, `golangci-lint run --timeout=9m ./internal/pricing/...`, `make spec-check`, and `markdownlint-cli2` on changed markdown files.
