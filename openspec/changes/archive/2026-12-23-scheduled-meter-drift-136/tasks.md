# Tasks: Scheduled Azure Retail Price Meter Drift Check (#136)

## 1. Tests first

- [x] 1.1 Write failing offline unit tests in `internal/meterdrift/meterdrift_test.go`, `internal/meterdrift/report_script_test.go`, and `cmd/meter-drift/main_test.go` covering type coverage, table exactness, drift/duplicate/tier/closed/Reservation/price-change rules, inconclusive errors, invalid-response retry, unlisted quote ambiguity, report formatting/escaping, CLI exit codes, and `scripts/report-meter-drift.sh`.

## 2. Implementation

- [x] 2.1 Implement `internal/meterdrift/{check,cases,report}.go`.
- [x] 2.2 Implement `cmd/meter-drift/main.go`.
- [x] 2.3 Add `scripts/report-meter-drift.sh` and `.github/workflows/meter-drift.yml`.

## 3. OpenSpec, documentation, and verification

- [x] 3.1 Add `openspec/specs/meter-drift/spec.md` and archive `openspec/changes/archive/2026-12-23-scheduled-meter-drift-136/`.
- [x] 3.2 Update `README.md`, `CLAUDE.md`, and tick #136 in `ROADMAP.md`.
- [x] 3.3 Run `go build ./...`, `go vet ./...`, `go vet -tags=integration ./...`, `go test -race ./...`, `golangci-lint run --timeout=9m ./...`, `make spec-check`, `actionlint`, `shellcheck`, and `markdownlint-cli2`.
