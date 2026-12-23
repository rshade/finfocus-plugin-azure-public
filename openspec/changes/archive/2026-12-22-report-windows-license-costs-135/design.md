# Design: Windows VM Licence-Included and Hybrid Benefit Costs (#135)

## Context

The Azure Retail Prices page fetched for a VM SKU and region already includes both the base
(non-Windows) and Windows rows for on-demand and Spot priorities (as well as Low Priority rows,
which are ignored). Verified live rows for `eastus` `Standard_D2s_v5` on 2026-12-23: base 0.096,
Windows 0.188, Spot base 0.020266, Spot Windows 0.039687.

## Decisions

### Shared `licenseCosts` value type (`internal/pricing/license_costs.go`)

- `licenseCosts` holds `model` (`finfocusv1.LicenseModel`), `included` (`*float64`), and `byol`
  (`*float64`), and is carried directly on `monthlyQuote` as a value field so SQL Database can
  populate it later without altering the response wiring.
- `hasFields()` reports whether any licence field is set. `projectedOption()` and `estimateOption()`
  wrap `pluginsdk.WithProjectedCostLicense` and `pluginsdk.WithEstimateLicense` with empty
  publisher, product, and edition hints.
- `vmLicenseCosts` reuses the `windows` (`vmOSWindows`) and `hybrid` (`vmHybridLicense`) booleans
  already computed by the caller; there is no second Hybrid Benefit detector.
- `vmLicenseRowMonthly` calls `selectVMProduct(items, spot, windows)` on the already-fetched page,
  extracts the unit price via `unitPriceAndCurrency`, verifies the price is finite and strictly
  positive (`> 0`) and matches the selected currency, and returns `unit * 730 * float64(count)`.
  - A missing row or a row with no positive retail or unit price returns `nil`, never zero.
  - A row with a positive price and `count == 0` returns a non-nil pointer to `0`.
  - For the selected model, the formula matches `quoteVM` and `estimateVMCost` bit-for-bit.
- Linux guests return an empty `licenseCosts{}` so all licence fields stay unset.
- `GetProjectedCost` clears `quote.license` when `req.GetDryRun()` is true so dry-run responses
  never set licence fields while keeping `cost_per_month` unchanged. `projectedFieldMappings` maps
  FOCUS columns only (`pluginsdk.FocusFieldNames()`), none of which are licence fields, so it stays
  unchanged.

### Fixing Windows guest detection in `estimateVMCost`

- `estimateVMCost` previously called `selectVMItem`, which always picked Linux. Routing
  `estimateVMCost` through `quoteVM` would alter `EstimateCost`'s existing error messages
  (`missing required field(s)` vs `missing required fields`), nil-client message, `productName`
  attribute support, empty `resource_type` handling, and log messages.
- Instead, `estimateVMCost` stays in place and builds a descriptor with `descriptorFromEstimate`,
  then calls `vmOSWindows`, `vmHybridLicense`, `selectVMProduct`, and `vmLicenseCosts`.
- `descriptorFromEstimate` renders nested maps with `fmt.Sprint`, which preserves
  `map[windowsConfiguration:map[]]` for an empty `windowsConfiguration: {}` object and
  `map[windowsConfiguration:<nil>]` for `null` (unlike `withAttributeTags`, which collapses a
  single-key `osProfile: {windowsConfiguration: {}}` to `map[]` and drops the key).
- `hasBlockTag` in `internal/pricing/vm_input.go` also treats `"[]"` as unset so an empty list
  (`osProfileWindowsConfig: []` or `osProfile.windowsConfiguration: []`) stays Linux.
- `newEstimateResponse` accepts `license licenseCosts`, so both `estimateVMCost` and
  `estimateQuotedCost` (classic Windows VMs and scale sets) attach the licence fields and pass
  `pluginsdk.ValidateEstimateCostResponse`.

## Verification

- `internal/pricing/license_costs_test.go` verifies `GetProjectedCost` and `EstimateCost` across
  Windows with and without `licenseType` (`Windows_Server`, `Windows_Client`, mixed case, `None`),
  Linux guests, Spot Windows (both rows Spot, Low Priority ignored), scale sets with count > 1 and
  count 0, missing Windows/base rows, zero-priced rows, positive `UnitPrice` fallback, currency
  mismatch, native and classic types via dotted tags and `attributes`, the native `EstimateCost`
  Windows bug (nested, empty `{}`, `null`, `[]`, dotted, legacy `osProfileWindowsConfig`, and
  `NotFound` when no Windows row exists), dry-run unset licence fields, no extra API queries, and
  SDK response/licence validators.
