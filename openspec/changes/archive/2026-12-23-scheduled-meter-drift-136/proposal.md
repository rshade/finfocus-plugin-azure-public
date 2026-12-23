# Proposal: Scheduled Azure Retail Price Meter Drift Check (#136)

## Why

Azure occasionally renames, closes, or duplicates retail price meters in the public Azure Retail
Prices API. Without a scheduled check covering every estimator and meter-selection branch, drift
can go unnoticed until a user quote fails or returns an ambiguity error.

## What Changes

- Add `internal/meterdrift` with `Cases()` covering every priced type in
  `pricing.SupportedResourceTypes()` and every branch that selects a distinct meter, `Check()`
  running sequential cached meter lookups and `pricing.Calculator` quotes, `Report()` rendering
  deterministic Markdown, and `ExitCode()` mapping outcomes to CLI exit codes.
- Add `cmd/meter-drift` (`-report`, `-timeout`) logging JSON with zerolog to stderr and exiting
  `0` (ok), `1` (drift), `2` (inconclusive), or `3` (usage/internal error), excluded from
  `make build` and `.goreleaser.yaml`.
- Add `scripts/report-meter-drift.sh` and `.github/workflows/meter-drift.yml` to run weekly on
  Monday and on `workflow_dispatch`, write the report to `GITHUB_STEP_SUMMARY`, and maintain one
  open `meter-drift` GitHub issue on drift while warning and passing on inconclusive runs.
- Add offline unit tests in `internal/meterdrift/meterdrift_test.go`,
  `internal/meterdrift/report_script_test.go`, and `cmd/meter-drift/main_test.go`.
- Add `openspec/specs/meter-drift/spec.md`, update `README.md` and `CLAUDE.md`, and tick #136 in
  `ROADMAP.md`.

## Non-Goals

- Modifying any file under `internal/pricing/` or `internal/azureclient/`.
- Comparing live prices against stored expected prices or embedding a price catalog.
- Adding `cmd/meter-drift` to `make build` or GoReleaser release archives.
- Running live network requests during unit tests or PR CI (`test.yml`).

## Capabilities

### New Capabilities

- `meter-drift`: Scheduled and on-demand verification that every selected Azure retail price meter
  exists, is unambiguous, and quotes cleanly, with deterministic reporting and single-issue drift
  tracking.

## Impact

- New files: `internal/meterdrift/{check,cases,report}.go`,
  `internal/meterdrift/{meterdrift,report_script}_test.go`, `cmd/meter-drift/{main,main_test}.go`,
  `scripts/report-meter-drift.sh`, `.github/workflows/meter-drift.yml`,
  `openspec/specs/meter-drift/spec.md`.
- Modified: `README.md`, `CLAUDE.md`, `ROADMAP.md`.
