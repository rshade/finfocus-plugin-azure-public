# Tasks: Price Application Gateway v2, Azure Firewall, Azure Bastion, and VPN Gateway (#130, slice 2)

## 1. Tests first

- [x] 1.1 Write failing unit tests in `internal/pricing/appgateway_test.go`, `internal/pricing/firewall_test.go`, `internal/pricing/bastion_test.go`, and `internal/pricing/vpngateway_test.go` covering every live row, decoy row, regional and Global pages, input shapes, refused inputs across all six RPCs, mixed currency, query counts, Bastion Developer zero flow, and near-miss tokens. Verify tests fail before implementation.

## 2. Implementation and wiring

- [x] 2.1 Add shared product-page and hourly-plus-addon quote helpers in `internal/pricing/network_meter.go` without altering existing shared helpers.
- [x] 2.2 Implement `internal/pricing/appgateway.go`, `internal/pricing/firewall.go`, `internal/pricing/bastion.go`, and `internal/pricing/vpngateway.go`.
- [x] 2.3 Wire the four kinds into `mapper.go`, `cost.go`, `pricingspec.go`, `focus.go`, and `zerocost.go`.
- [x] 2.4 Update supported-type tables in `mapper_test.go`, `dry_run_test.go`, `pricing_spec_test.go`, `focus_test.go`, remove only `VirtualNetworkGateway` from `zerocost_test.go`, and regenerate `manifest.json` and `manifest.yaml`.

## 3. OpenSpec, docs, integration tests, and verification

- [x] 3.1 Extend `openspec/specs/network-fixed-fee-pricing/spec.md`, update `resource-mapping`, `zero-cost`, `focus-record`, and `pricing-spec`, and archive `openspec/changes/archive/2026-12-23-price-network-gateways-130/`.
- [x] 3.2 Update `docs/focus-mapping.md`, `README.md`, `CLAUDE.md`, and tick #130 in `ROADMAP.md`.
- [x] 3.3 Add live integration tests in `examples/network_fixed_fee_integration_test.go` and run `go build ./...`, `go vet ./...`, `go vet -tags=integration ./...`, `go test -race ./...`, `golangci-lint run --timeout=9m ./...`, `make spec-check`, and `markdownlint-cli2`.
