# Tasks

## 1. Failing tests

- [x] 1.1 Table-test product names against both guests.
  Verify: `go test ./internal/pricing -run TestVMProductMatches_ProductNames`.
  Break check: fails before 2.1 on the `Srs Win` rows.
- [x] 1.2 Quote Linux and Windows guests, Regular and Spot, in both row orders.
  Verify: `go test ./internal/pricing -run TestVMQuote_WinProductName`.
  Break check: fails before 2.1 with the Windows price for Linux and `NotFound` for Windows.
- [x] 1.3 Compare licence-included and Hybrid Benefit costs for the size.
  Verify: `go test ./internal/pricing -run TestVMLicenseCosts_WinProductName`.
  Break check: fails before 2.1.

## 2. Implementation

- [x] 2.1 Add the Windows product helper and use it in `vmProductMatches`.
  Verify: `go test -race ./internal/pricing`.
  Break check: the tests in group 1 fail without it.

## 3. Documentation and live check

- [x] 3.1 Document the rule in `CLAUDE.md`.
  Verify: `markdownlint-cli2 CLAUDE.md`.
  Break check: none (documentation).
- [x] 3.2 Quote the size against live prices in `eastus2` and `westeurope`.
  Verify: the eight results equal the Correct column of issue #163. Done on 2026-12-27.
  Break check: the issue records the wrong results from 0.3.0.
