## MODIFIED Requirements

### Requirement: Windows guests and Hybrid Benefit

A Windows guest (for example the classic `windowsVirtualMachine` token, or native
`osProfile.windowsConfiguration`) with no Hybrid Benefit `licenseType` SHALL be priced from the
product whose name contains Windows and SHALL NOT fall back to the Linux row; with only a Linux
row available it SHALL return `NotFound`. `licenseType=Windows_Server` SHALL price the Linux
(base) rate and SHALL add a `billing_detail` note that the licence is already paid. An unset
Terraform block, sent as an empty list (`osProfileWindowsConfig` or
`osProfile.windowsConfiguration`), SHALL NOT make a guest Windows.

#### Scenario: Windows token

- **WHEN** a `azure:compute/windowsVirtualMachine:WindowsVirtualMachine` is quoted with Linux row
  0.096 and Windows row 0.188
- **THEN** `cost_per_month` is `0.188 * 730`

#### Scenario: Hybrid Benefit

- **WHEN** a native Windows VM has `licenseType=Windows_Server`
- **THEN** `cost_per_month` is the Linux rate times 730
- **AND** `billing_detail` contains the Azure Hybrid Benefit note

#### Scenario: Linux guest from a Terraform plan

- **WHEN** a planned `azurerm_virtual_machine` has `os_profile_linux_config` set and
  `os_profile_windows_config` is `[]`
- **THEN** the quote is the Linux row times 730

Tested by: TestWindowsVMQuoteIsNotLinuxPrice, TestWindowsWithoutLicenseDoesNotUseLinuxMeter, TestHybridBenefitUsesLinuxRateAndNote, TestVMOSWindows_WindowsBlock_DetectedOnlyWhenPresent, TestGetProjectedCost_RealTerraformPlan_MatchesRetailPrices
