## MODIFIED Requirements

### Requirement: On-demand Linux meter priced at 730 hours

`GetProjectedCost` for a virtual machine SHALL select the Linux on-demand row (a product that is
not a Windows product, and whose SKU or meter name does not contain the whole word `Spot`) and
SHALL return `cost_per_month` equal to `retailPrice * 730`. The response SHALL put
that amount under the `compute` breakdown key, SHALL use pricing category
`FOCUS_PRICING_CATEGORY_STANDARD`, and SHALL carry a non-empty `billing_detail`. Classic
(`azure:compute/virtualMachine:VirtualMachine`) and native (`azure-native:compute:VirtualMachine`)
tokens SHALL produce the same quote. A row with an empty product name SHALL still be priceable.
A Cloud Services product SHALL NOT be selected for any guest OS: it lists the same size names at
the Windows price without naming Windows. A product is a Windows product when its name contains
`windows` or has `win` as a whole word, in any case; `win` inside another word SHALL NOT count.
The selected row SHALL NOT depend on the order Azure returns the rows of the two products.

#### Scenario: `Standard_B1s` in `eastus`

- **WHEN** `GetProjectedCost` is called for `Standard_B1s` in `eastus` and the row costs 0.0104
- **THEN** `cost_per_month` is `0.0104 * 730`
- **AND** `cost_breakdown["compute"]` equals `cost_per_month` and the category is Standard

#### Scenario: Spot word inside another word

- **WHEN** the candidate rows are a `Spotlight` row and a real `Spot` row and Spot is requested
- **THEN** the real `Spot` row is selected

#### Scenario: Windows product named `Win`

- **WHEN** `Standard_NCC40ads_H100_v5` in `eastus2` has row 6.98 under
  `Virtual Machines NCCadsv5 Srs` and row 8.82 under `Virtual Machines NCCadsv5 Srs Win`, in either
  order
- **THEN** a Linux guest is priced at `6.98 * 730`

Tested by: TestGetProjectedCostVMIncludesBreakdownAndCategory, TestAzureNativeVMQuoteMatchesAzure, TestSelectVMItemSkipsWindowsAndEmbeddedSpot, TestSelectVMItemEmptyProductNamePricesItem, TestVMQuote_CloudServicesRowFirst_UsesVirtualMachinePrice, TestVMProductMatches_ProductNames_MatchGuestOS, TestVMQuote_WinProductName_PricesGuestRowInAnyOrder

### Requirement: Windows guests and Hybrid Benefit

A Windows guest (for example the classic `windowsVirtualMachine` or `windowsVirtualMachineScaleSet`
token, native `osProfile.windowsConfiguration`, native scale-set
`virtualMachineProfile.osProfile.windowsConfiguration` in dotted tags or `attributes`, or native
scale-set `virtualMachineProfile.storageProfile.osDisk.osType` equal to `Windows` in any case)
with no Hybrid Benefit `licenseType` SHALL be priced from the Windows product (its name contains
`windows` or has `win` as a whole word, in any case) and SHALL NOT fall back to the Linux
row; with only a Linux row available it SHALL return
`NotFound`. `licenseType` or `virtualMachineProfile.licenseType` equal to `Windows_Server` or
`Windows_Client` (any case) on a Windows guest SHALL price the Linux (base) rate and SHALL add a
`billing_detail` note that the licence is already paid. Top-level `licenseType` SHALL win when
both are set, and the Pulumi unknown placeholder SHALL read as not set. An unset, `null`, or
empty-list (`[]`) Windows block, a Linux profile, or a user string elsewhere in the profile
containing `windowsConfiguration` SHALL NOT make a guest Windows. `virtualMachineProfile` sent only as
one collapsed string SHALL NOT be read.

#### Scenario: Windows token

- **WHEN** a `azure:compute/windowsVirtualMachine:WindowsVirtualMachine` is quoted with Linux row
  0.096 and Windows row 0.188
- **THEN** `cost_per_month` is `0.188 * 730`

#### Scenario: Native Windows scale set with capacity 3

- **WHEN** `azure-native:compute:VirtualMachineScaleSet` has `sku` `{name: Standard_D2s_v5, capacity: 3}`
  and `virtualMachineProfile.osProfile.windowsConfiguration` set (or
  `virtualMachineProfile.storageProfile.osDisk.osType=Windows`), with base row 0.096 and Windows
  row 0.188
- **THEN** `GetProjectedCost` and `EstimateCost` price `0.188 * 730 * 3` (411.72) with
  `license_model` `LICENSE_MODEL_INCLUDED`, `license_included_monthly_cost` 411.72, and
  `bring_your_own_monthly_cost` 210.24
- **AND** with `virtualMachineProfile.licenseType=Windows_Server`, both RPCs price `0.096 * 730 * 3`
  (210.24) with `license_model` `LICENSE_MODEL_BRING_YOUR_OWN` and the Azure Hybrid Benefit note

#### Scenario: Hybrid Benefit

- **WHEN** a native Windows VM has `licenseType=Windows_Server`
- **THEN** `cost_per_month` is the Linux rate times 730
- **AND** `billing_detail` contains the Azure Hybrid Benefit note

#### Scenario: Linux guest from a Terraform plan

- **WHEN** a planned `azurerm_virtual_machine` has `os_profile_linux_config` set and
  `os_profile_windows_config` is `[]`
- **THEN** the quote is the Linux row times 730

#### Scenario: Windows guest of a product named `Win`

- **WHEN** a Windows guest of `Standard_NCC40ads_H100_v5` in `eastus2` has base row 6.98 and row
  8.82 under `Virtual Machines NCCadsv5 Srs Win`
- **THEN** `cost_per_month` is `8.82 * 730`, and `6.98 * 730` with `licenseType=Windows_Server`

Tested by: TestWindowsVMQuoteIsNotLinuxPrice, TestWindowsWithoutLicenseDoesNotUseLinuxMeter, TestHybridBenefitUsesLinuxRateAndNote, TestVMOSWindows_WindowsBlock_DetectedOnlyWhenPresent, TestGetProjectedCost_RealTerraformPlan_MatchesRetailPrices, TestVMOSWindows_NativeScaleSetProfiles_DetectsWindowsAndRejectsNonWindows, TestVMHybridLicense_NativeScaleSet_PrecedenceAndUnknown, TestNativeWindowsScaleSet_ProjectedAndEstimate_PricesWindowsAndLicenseFields, TestVMQuote_WinProductName_PricesGuestRowInAnyOrder, TestVMLicenseCosts_WinProductName_ReportsBothCosts
