# Tasks: Zero-cost Azure resources (#133)

## 1. Tests first

- [x] 1.1 Write failing unit tests in `internal/pricing/zerocost_test.go` covering a fail-on-request HTTP fixture server, all 30 tokens across all six RPCs without region or SKU, case insensitivity, currency override, near-miss and paid exclusions, `NetworkInterface` `auxiliarySku`/`auxiliaryMode` Accelerated Connections exception, foreign provider and descriptor limits, `GetActualCost` windows and silent FOCUS omission, HTTPS table sources, and gRPC through `pluginsdk.NewServer`. Verify tests fail before implementation.

## 2. Implementation

- [x] 2.1 Add `internal/pricing/zerocost.go` with the static 10-entry table, exact case-insensitive lookup, Accelerated Connections validation via `pulumiTag`, shared `checkZeroCostSupport`, and `quoteZeroCost`.
- [x] 2.2 Wire `kindZeroCost` into `internal/pricing/cost.go` (`classifyResource`, `quoteResourceWithOptions`, `projectedBreakdown`, `GetActualCost` `HIGH` confidence and silent FOCUS skip).
- [x] 2.3 Wire `checkZeroCostSupport` into `Supports` and `HandleDryRun`, and propagate `classifyResource` errors in `EstimateCost` (`internal/pricing/calculator.go`).
- [x] 2.4 Add zero-cost canonical types to `SupportedResourceTypes()` and document `MapDescriptorToQuery` in `internal/pricing/mapper.go`; emit `zero_cost` specs in `internal/pricing/pricingspec.go`.
- [x] 2.5 Update existing supported-type tests (`mapper_test.go`, `dry_run_test.go`, `pricing_spec_test.go`, `discovery_test.go`, `focus_test.go`) and regenerate `manifest.json` and `manifest.yaml`.

## 3. OpenSpec, docs, and verification

- [x] 3.1 Add `openspec/specs/zero-cost/spec.md`, update affected baseline specs, and archive `openspec/changes/archive/2026-12-22-zero-cost-resources-133/`.
- [x] 3.2 Update `README.md`, `CLAUDE.md`, `docs/focus-mapping.md`, `CONTEXT.md`, and `ROADMAP.md` (mark #133 done; leave `CHANGELOG.md`, `testdata/oracle`, and `testdata/pulumi-real` untouched).
- [x] 3.3 Run `go build ./...`, `go vet ./...`, `go test -race ./...`, `golangci-lint run --timeout=9m ./...`, `make spec-check`, and `markdownlint-cli2` on changed markdown files.
