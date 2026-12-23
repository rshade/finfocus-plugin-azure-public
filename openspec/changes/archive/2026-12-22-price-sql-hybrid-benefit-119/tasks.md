# Tasks: Price SQL Database Licence and Azure Hybrid Benefit (#119)

## 1. Fixture and tests first

- [x] 1.1 Commit the live `Global` and `US Gov` SQL licence rows in `internal/pricing/testdata/retail/sqldb/gp_license.json` and document the fixture in `internal/pricing/testdata/retail/README.md`.
- [x] 1.2 Add table-driven tests in `internal/pricing/sqldb_license_test.go` covering included, `BasePrice`, case insensitivity, invalid values, unknown placeholder, zone redundancy, `Global` vs `US Gov`, missing licence row, currency, `GetPricingSpec`, native and classic Pulumi types (dotted tags and `attributes`), and cache expiry. Verify tests fail before implementation.

## 2. Implementation

- [x] 2.1 Implement `internal/pricing/sqldb_license.go` and share `azureHybridBenefitNote` with `internal/pricing/vm_input.go`.
- [x] 2.2 Wire SQL licence pricing, `BasePrice` short-circuit, `unit_price`, `meters`, `billing_detail`, and earliest cache expiry in `internal/pricing/sqldb.go`, validate `licenseType` in `internal/pricing/mapper.go`, and update `specRate` and SQL assumptions in `internal/pricing/pricingspec.go`.
- [x] 2.3 Update fake SQL servers and expectations in existing unit tests (`sqldb_test.go`, `pricing_spec_test.go`, `golden_test.go`, `testdata/golden/sql_database.txt`, `attributes_test.go`, `pulumi_sku_test.go`, `focus_actual_test.go`).
- [x] 2.4 With the owner's approval, correct the four SQL cases in `testdata/oracle/expected.json`, read the licence offer in `scripts/calculator-values.py`, and regenerate `calculator-values.csv` with it.

## 3. OpenSpec, docs, and verification

- [x] 3.1 Archive this OpenSpec change and update `openspec/specs/sql-pricing/spec.md` and `openspec/specs/pricing-spec/spec.md`.
- [x] 3.2 Update `CLAUDE.md`, `README.md`, and `ROADMAP.md` (leaving `CHANGELOG.md` untouched).
- [x] 3.3 Run `go build ./...`, `go vet ./...`, `go test -race ./internal/pricing/...`, `golangci-lint run --timeout=9m ./internal/pricing/...`, `make spec-check`, and `markdownlint-cli2` on changed markdown files.
