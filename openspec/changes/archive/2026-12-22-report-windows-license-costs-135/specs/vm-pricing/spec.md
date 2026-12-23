## ADDED Requirements

### Requirement: Windows VM licence-included and bring-your-own costs

For a Windows guest (`vmOSWindows`), `GetProjectedCost` and `EstimateCost` SHALL populate
`license_model`, `license_included_monthly_cost`, and `bring_your_own_monthly_cost`, and SHALL
leave `license_publisher`, `license_product`, and `license_edition` empty. `license_model` SHALL
be `LICENSE_MODEL_BRING_YOUR_OWN` when `vmHybridLicense` applies (`Windows_Server` or
`Windows_Client`, case-insensitive) and `LICENSE_MODEL_INCLUDED` otherwise.
`license_included_monthly_cost` SHALL be the Windows row and `bring_your_own_monthly_cost` SHALL
be the base (non-Windows) row from the already-fetched price page with no extra API query, for the
same size, region, priority (Spot or on-demand), and currency, ignoring Low Priority rows, each
multiplied by 730 times the instance count. The field for the selected model SHALL equal
`cost_per_month` or `cost_monthly` exactly when its row is positive. A missing row, or a row with
no positive retail or unit price, SHALL leave its field unset (`nil`), never zero; an instance
count of 0 SHALL produce a real zero cost (`0`) for a row that exists. Linux guests and dry-run
projected cost requests SHALL leave every licence field unset, including `license_model`. Responses
SHALL pass the SDK validators.

#### Scenario: Windows VM with and without Hybrid Benefit

- **WHEN** `Standard_D2s_v5` in `eastus` is priced for a Windows guest with base row 0.096 and
  Windows row 0.188
- **THEN** without `licenseType`, `license_model` is `LICENSE_MODEL_INCLUDED`,
  `license_included_monthly_cost` is `0.188 * 730` (matching `cost_per_month` / `cost_monthly`),
  and `bring_your_own_monthly_cost` is `0.096 * 730`, with no extra price query
- **AND** with `licenseType=Windows_Server` or `Windows_Client` (any case), `license_model` is
  `LICENSE_MODEL_BRING_YOUR_OWN`, `bring_your_own_monthly_cost` is `0.096 * 730` (matching the
  selected cost), and `license_included_monthly_cost` is `0.188 * 730`

#### Scenario: Spot Windows VM and scale set counts

- **WHEN** a Spot Windows VM is priced with Spot base 0.020266 and Spot Windows 0.039687
- **THEN** both licence costs use the Spot rows and ignore Low Priority rows
- **AND** a Windows scale set multiplies both licence costs by its instance count, producing a
  non-nil `0` for existing rows when the count is 0

#### Scenario: Missing or zero-priced row and Linux guest

- **WHEN** only the Windows row is present, or the base row has price 0
- **THEN** `bring_your_own_monthly_cost` is unset (`nil`), never zero
- **AND** a Linux guest leaves `license_model` unspecified and both licence costs unset

Tested by: TestVMLicenseCosts_WindowsWithAndWithoutLicenseType_ReportsBothCosts, TestVMLicenseCosts_LinuxGuest_LeavesLicenseFieldsUnset, TestVMLicenseCosts_SpotWindows_UsesSpotRowsForBothModels, TestVMLicenseCosts_ScaleSetInstances_ScalesBothCostsIncludingZero, TestVMLicenseCosts_MissingOrZeroRow_LeavesFieldUnset, TestVMLicenseCosts_NativeAndClassicInputs_DottedTagsAndAttributes, TestGetProjectedCost_DryRunWindowsVM_LeavesLicenseFieldsUnset
