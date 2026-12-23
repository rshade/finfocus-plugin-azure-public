# Tasks: Price NAT Gateway and public IP addresses (#130, slice 1)

## 1. Behavior-preserving refactor

- [x] 1.1 Extract `fetchRegionalOrGlobal` and `selectExactMeter` into `internal/pricing/network_meter.go` and wire Load Balancer to use them with all Load Balancer tests passing unmodified.
- [x] 1.2 Replace per-type booleans on `mappedResource` in `internal/pricing/mapper.go` with one kind value and share `recognizePricedKind` with `classifyResource`, with all mapper tests passing unmodified.

## 2. Tests first

- [x] 2.1 Write failing unit tests in `internal/pricing/natgateway_test.go` and `internal/pricing/publicip_test.go` covering every live row, decoy row, ambiguity error, regional and Global pages, NAT query count (`<= 2`), flat/dotted/attributes input shapes across all six RPCs, FOCUS, PricingSpec, and near-miss tokens. Verify tests fail before implementation.

## 3. Implementation and wiring

- [x] 3.1 Implement `internal/pricing/natgateway.go` and `internal/pricing/publicip.go` using `fetchRegionalOrGlobal`, `selectExactMeter`, `pulumiTag`, and `declaredSKU`.
- [x] 3.2 Wire `kindNATGateway` and `kindPublicIP` into `cost.go`, `mapper.go`, `pricingspec.go`, `focus.go`, and `pulumi_sku.go`.
- [x] 3.3 Update supported-type tables in `mapper_test.go`, `dry_run_test.go`, `pricing_spec_test.go`, `focus_test.go`, remove only public IPs and NAT gateways from `zerocost_test.go`, and regenerate `manifest.json` and `manifest.yaml`.

## 4. OpenSpec, docs, integration tests, and verification

- [x] 4.1 Add `openspec/specs/network-fixed-fee-pricing/spec.md`, update `resource-mapping`, `zero-cost`, `focus-record`, and `pricing-spec`, and archive `openspec/changes/archive/2026-12-23-price-nat-gateway-public-ip-130/`.
- [x] 4.2 Update `docs/focus-mapping.md`, `README.md`, and `CLAUDE.md` (leave `ROADMAP.md` #130 unticked, and leave `CHANGELOG.md`, `testdata/oracle`, and `testdata/pulumi-real` untouched).
- [x] 4.3 Add live integration tests in `examples/network_fixed_fee_integration_test.go` and run `go build ./...`, `go vet ./...`, `go vet -tags=integration ./...`, `go test -race ./...`, `golangci-lint run --timeout=9m ./...`, `make spec-check`, and `markdownlint-cli2`.
