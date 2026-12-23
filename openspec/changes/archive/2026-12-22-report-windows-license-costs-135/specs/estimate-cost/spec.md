## ADDED Requirements

### Requirement: Windows virtual machine estimate and licence fields

`EstimateCost` for a virtual machine SHALL apply the same Windows guest and Hybrid Benefit rules
as `GetProjectedCost` (`vmOSWindows` and `vmHybridLicense`). A Windows guest (classic
`windowsVirtualMachine` or `windowsVirtualMachineScaleSet`, native
`osProfile.windowsConfiguration` including an empty object `{}` or dotted keys, or legacy
`osProfileWindowsConfig`) with no Hybrid Benefit `licenseType` SHALL price the Windows row and
SHALL NOT fall back to Linux (returning `NotFound` when no Windows row exists). A `null` or empty
list (`[]`) configuration block SHALL stay Linux. `licenseType` `Windows_Server` or
`Windows_Client` (any case) on a Windows guest SHALL price the base row. Windows VM estimates
SHALL fill `license_model`, `license_included_monthly_cost`, and `bring_your_own_monthly_cost`
from the already-fetched price page and SHALL pass `ValidateEstimateCostResponse` and
`ValidateEstimateLicense`. Linux estimates and an empty `resource_type` without Windows blocks
SHALL stay unchanged with all licence fields unset.

#### Scenario: Native Windows VM with osProfile.windowsConfiguration

- **WHEN** `EstimateCost` receives `azure-native:compute:VirtualMachine` in `eastus` for
  `Standard_D2s_v5` with `osProfile.windowsConfiguration` set (non-empty or `{}`) and rows 0.096
  (base) and 0.188 (Windows)
- **THEN** `cost_monthly` is `0.188 * 730` (137.24), `license_model` is `LICENSE_MODEL_INCLUDED`,
  `license_included_monthly_cost` is 137.24, and `bring_your_own_monthly_cost` is 70.08
- **AND** when only the Linux row is present, `EstimateCost` returns `NotFound`

#### Scenario: Null or empty-list Windows block stays Linux

- **WHEN** `EstimateCost` receives `azure-native:compute:VirtualMachine` with
  `osProfile.windowsConfiguration` set to `null` or `[]`, or legacy `osProfileWindowsConfig` set
  to `null` or `[]`
- **THEN** `cost_monthly` is the Linux row times 730 and all licence fields stay unset

Tested by: TestEstimateCost_NativeWindowsVM_MatchesProjectedAndDetectsBlocks, TestVMLicenseCosts_WindowsWithAndWithoutLicenseType_ReportsBothCosts, TestVMLicenseCosts_LinuxGuest_LeavesLicenseFieldsUnset, TestVMLicenseCosts_SpotWindows_UsesSpotRowsForBothModels, TestVMLicenseCosts_ScaleSetInstances_ScalesBothCostsIncludingZero, TestVMLicenseCosts_MissingOrZeroRow_LeavesFieldUnset
