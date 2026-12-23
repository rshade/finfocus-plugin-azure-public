# Tasks: Price Azure Database for PostgreSQL and MySQL Flexible Server (#131)

## 1. Tests first

- [x] 1.1 Audit and expand `internal/pricing/flexibleserver_test.go` covering every PostgreSQL and MySQL row shape on decoy-filled pages, whole-size non-multiplication, HA, extra storage feature notes, all input shapes, ambiguity/not-found/currency/bounds errors, every refusal across all six RPCs, near-miss tokens, and `EstimateCost` unknown inputs. Verify tests fail before implementation.

## 2. Implementation and wiring

- [x] 2.1 Implement `internal/pricing/flexibleserver.go`.
- [x] 2.2 Generalize `refuseUnknownNetworkInputs` to `refuseUnknownEstimateInputs` in `internal/pricing/network_meter.go` with per-kind field lists without altering networking behavior.
- [x] 2.3 Wire PostgreSQL and MySQL Flexible Server into `calculator.go`, `mapper.go`, `cost.go`, `pricingspec.go`, and `focus.go`.
- [x] 2.4 Update supported-type tables in `mapper_test.go`, `dry_run_test.go`, `pricing_spec_test.go`, `focus_test.go`, and `discovery_test.go`, and regenerate `manifest.json` and `manifest.yaml`.

## 3. OpenSpec, docs, integration tests, and verification

- [x] 3.1 Add `openspec/specs/flexible-server-pricing/spec.md`, update `resource-mapping`, `focus-record`, and `pricing-spec`, and archive `openspec/changes/archive/2026-12-23-price-flexible-servers-131/`.
- [x] 3.2 Update `docs/focus-mapping.md`, `README.md`, `CLAUDE.md`, and tick #131 in `ROADMAP.md`.
- [x] 3.3 Add live integration tests in `examples/flexible_server_integration_test.go` and run `go build ./...`, `go vet ./...`, `go vet -tags=integration ./...`, `go test -race ./...`, `golangci-lint run --timeout=9m ./...`, `make spec-check`, and `markdownlint-cli2`.
