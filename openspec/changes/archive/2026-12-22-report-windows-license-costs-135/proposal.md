# Proposal: Report Windows VM Licence-Included and Hybrid Benefit Costs (#135)

## Why

Windows VMs previously returned only the single selected monthly rate (`cost_per_month` or
`cost_monthly`). Callers evaluating Azure Hybrid Benefit could not see both the Windows
licence-included cost and the bring-your-own (base) cost side by side. With `finfocus-spec` v0.8.8
pinned, `GetProjectedCostResponse` and `EstimateCostResponse` carry `license_model`,
`license_included_monthly_cost`, and `bring_your_own_monthly_cost`.

In addition, `EstimateCost` for `azure-native:compute:VirtualMachine` with
`osProfile.windowsConfiguration` set always called `selectVMItem` and priced the Linux row instead
of the Windows row, diverging from `GetProjectedCost` and the `vm-pricing` spec.

## What Changes

- Add `internal/pricing/license_costs.go` with a reusable `licenseCosts` value type carried on
  `monthlyQuote` (so SQL Database can populate it later without adding a second path).
- Compute `license_model` (`LICENSE_MODEL_BRING_YOUR_OWN` when `vmHybridLicense` applies, else
  `LICENSE_MODEL_INCLUDED`), `license_included_monthly_cost` (Windows row), and
  `bring_your_own_monthly_cost` (base non-Windows row) for Windows guests (`vmOSWindows`) from the
  already-fetched price page with no extra API query, for the same size, region, priority (Spot or
  on-demand), and currency, each multiplied by 730 times the instance count.
- Leave publisher, product, and edition hints empty. Leave any missing or non-positive row unset
  (`nil`), never zero; treat an instance count of 0 as a real zero cost for a row that exists.
- Leave all licence fields unset for Linux guests and on dry-run projected cost requests. Keep
  `GetProjectedCost` `cost_per_month` unchanged for all inputs. Keep `projectedFieldMappings`
  unchanged because it maps FOCUS fields only.
- Fix `estimateVMCost` to reuse `vmOSWindows` and `vmHybridLicense` on the descriptor from
  `descriptorFromEstimate` (and treat empty `[]` blocks as unset in `hasBlockTag`) so native
  `osProfile.windowsConfiguration` (including empty `{}` and null/`[]`) and legacy
  `osProfileWindowsConfig` match `quoteVM` while keeping Linux estimates, empty resource type,
  error codes, and log lines unchanged.
- Add unit tests in `internal/pricing/license_costs_test.go` covering both RPCs and SDK validation.

## Non-Goals

- Populating licence cost fields for SQL Database (tracked separately).
- Linux subscription licences, licence inventory, or licence ownership cost.
- Editing `internal/pricing/testdata/oracle` or `testdata/pulumi-real/plan-expected.json`.

## Capabilities

### Modified Capabilities

- `vm-pricing`: Report `license_model`, `license_included_monthly_cost`, and
  `bring_your_own_monthly_cost` for Windows guests on `GetProjectedCost` and `EstimateCost` from
  the already-fetched price page, with instance-count scaling, missing/zero-row handling, and SDK
  validation.
- `estimate-cost`: Price Windows guests (including native `osProfile.windowsConfiguration` and
  legacy `osProfileWindowsConfig`) with the same Windows and Hybrid Benefit rules as `quoteVM` and
  populate the licence fields on `EstimateCostResponse`.

## Impact

- New files: `internal/pricing/license_costs.go`, `internal/pricing/license_costs_test.go`.
- Modified: `internal/pricing/cost.go`, `internal/pricing/calculator.go`,
  `internal/pricing/alternatives.go`, `internal/pricing/vm_input.go`, `CLAUDE.md`, `README.md`,
  `ROADMAP.md`.
- No `finfocus-spec` or manifest change required.
