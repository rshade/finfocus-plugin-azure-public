# estimate-cost Specification

## Purpose

Price a resource from a resource type and a free-form attribute map, for callers that have no
`ResourceDescriptor`, using the same Azure Retail Prices quotes as projected cost.

## Requirements

### Requirement: Virtual machine estimate

`EstimateCost` SHALL price a virtual machine as the on-demand Linux hourly `retailPrice` times 730,
with pricing category `FOCUS_PRICING_CATEGORY_STANDARD` and the price currency. An empty
`resource_type` SHALL be routed to the virtual machine path. When the price page holds Windows or
Low Priority rows first, the on-demand Linux row SHALL be selected.

#### Scenario: Hourly to monthly

- **WHEN** `EstimateCost` receives type `azure:compute/virtualMachine:VirtualMachine`, `location`
  `eastus`, `vmSize` `Standard_B1s`, and the price is 0.02 per hour
- **THEN** `cost_monthly` is 14.6 and the pricing category is Standard

#### Scenario: Empty resource type

- **WHEN** `resource_type` is empty and the attributes name a region and VM size
- **THEN** the virtual machine price is returned

#### Scenario: On-demand Linux row

- **WHEN** the `eastus` `Standard_D2s_v3` page starts with a Windows Low Priority row at 0.075
- **THEN** `cost_monthly` is 0.096 times 730

Tested by: TestEstimateCost_ValidRequest_ReturnsCostMonthlyEqualToHourlyTimes730, TestEstimateCost_ValidRequest_SetsPricingCategoryStandard, TestEstimateCost_EmptyResourceType_Succeeds, TestEstimateCost_Disk_ResourceTypeRouting, TestEstimateCostUsesCachedClient, TestEstimateCostD2sV3UsesOnDemandLinux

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

### Requirement: Virtual machine attribute aliases

The region SHALL be read from `location` or `region`, the SKU from `vmSize`, `sku`, or
`armSkuName`, and the currency from `currency` or `currencyCode`, defaulting to `USD`. The service
SHALL be `Virtual Machines`. Missing fields SHALL be reported together as
`missing required field(s): region`, `... sku`, or `... region, sku`.

#### Scenario: armSkuName alias

- **WHEN** the attributes are `location=eastus` and `armSkuName=Standard_B4ms`
- **THEN** the query SKU is `Standard_B4ms` and the currency is `USD`

Tested by: TestEstimateQueryFromRequest_AliasHandling, TestEstimateQueryFromRequest_ValidInput_ReturnsQuery, TestEstimateQueryFromRequest_MissingRegion_ReturnsError, TestEstimateQueryFromRequest_MissingBoth_ReturnsError

### Requirement: Missing VM fields are InvalidArgument

A virtual machine request missing the region, the SKU, or both SHALL return `InvalidArgument`
naming each missing field.

#### Scenario: No attributes

- **WHEN** `EstimateCost` receives a VM type and no attributes
- **THEN** the status is `InvalidArgument` and the message names `region` and `sku`

Tested by: TestEstimateCost_MissingRegion_ReturnsInvalidArgument, TestEstimateCost_MissingSKU_ReturnsInvalidArgument, TestEstimateCost_MissingBothFields_ReturnsInvalidArgument

### Requirement: Unsupported types are Unimplemented

A non-empty `resource_type` that is not a supported type, such as `custom/Widget` or
`azure:compute/virtualMachineScaleSet:VirtualMachineScaleSet`, SHALL return `Unimplemented` with
a message containing `unsupported resource type`. A calculator created without a pricing client
SHALL return `Unimplemented`.

#### Scenario: Unknown type

- **WHEN** `resource_type` is `custom/Widget`
- **THEN** the status is `Unimplemented` and the message contains `unsupported resource type`

Tested by: TestEstimateCost_UnsupportedResourceType_ReturnsUnimplemented, TestEstimateCost_VirtualMachineScaleSet_ReturnsUnimplemented, TestEstimateCostReturnsUnimplemented

### Requirement: Every mapped type is served

`EstimateCost` SHALL serve every type in `SupportedResourceTypes` over gRPC: none SHALL return
`Unimplemented`. A type that is not a VM or managed disk SHALL use the projected-cost quote, so an
`azure-native:web:WebApp` with attribute `kind=FunctionApp` SHALL be priced as a Consumption
Function App from `executions` and `gb_seconds` after the free grant, and a zero-cost type SHALL
return `cost_monthly` 0 without requiring attributes, calling Azure, or filling license or
lifecycle fields.

#### Scenario: Native Function App

- **WHEN** `EstimateCost` receives `azure-native:web:WebApp` with `kind=FunctionApp`,
  `executions`, and `gb_seconds`
- **THEN** `cost_monthly` is the billable executions divided by 10 times the execution price plus
  the billable GB-seconds times the execution-time price

Tested by: TestEstimateCostEveryMappedTypeOverGRPC, TestEstimateCostNativeFunctionWebApp, TestZeroCostRPCs_AllTokens_ReturnZeroWithoutHTTP

### Requirement: VM priority selects Spot or on-demand

Attribute `priority` `Spot` SHALL select the Linux Spot row and pricing category Dynamic. An empty
priority SHALL stay on-demand with category Standard. Any other value, such as `LowPriority`,
SHALL return `InvalidArgument` naming the value.

#### Scenario: Spot

- **WHEN** `EstimateCost` receives `Standard_D2s_v3` in `eastus` with `priority=Spot`
- **THEN** `cost_monthly` is the Spot hourly price times 730 (about 13.74)
- **AND** the pricing category is `FOCUS_PRICING_CATEGORY_DYNAMIC`

Tested by: TestEstimateCostSpotD2sV3Eastus

### Requirement: Not found and caching

An empty price page SHALL return `NotFound`. A repeated identical request SHALL be served from the
cache: the first VM quote sends four upstream requests (selected page, preview, reservation, other
regions), and the second sends none and returns the same cost.

#### Scenario: Second call is a cache hit

- **WHEN** the same VM estimate is requested twice
- **THEN** the cache records four misses and four hits
- **AND** both responses have the same `cost_monthly`

Tested by: TestEstimateCost_NotFoundSKU_ReturnsNotFound, TestEstimateCost_RepeatedQuery_UsesCacheOnSecondCall, TestEstimateCost_CacheStats_RecordsHitAndMiss

### Requirement: Managed disk estimate

A managed disk type SHALL read `location`, `disk_type`, and `size_gb`, and SHALL return
`InvalidArgument` naming every missing one (`region, disk_type, size_gb`), for `size_gb` of 0 or
less (`size_gb must be greater than 0`), and for a disk type outside `Standard_LRS`,
`StandardSSD_LRS`, `Premium_SSD_LRS`, `Standard_ZRS`, `StandardSSD_ZRS`, and `Premium_ZRS`
(`unsupported disk type`, for example `UltraSSD_LRS` or `PremiumV2_LRS`). The size SHALL map to
the smallest tier at least that size (100 GB is P10, 128.5 GB is P15, 0.5 GB is P1, 32767 GB is
the largest tier). A size above the largest tier SHALL return `NotFound`. The tier meter
`{tier} {LRS|ZRS} Disk` `retailPrice` SHALL be returned as `cost_monthly` without multiplying by
730, with category Standard.

#### Scenario: Ceiling tier

- **WHEN** `EstimateCost` receives `azure:storage/managedDisk:ManagedDisk` with
  `disk_type=Premium_SSD_LRS` and `size_gb=100`
- **THEN** `cost_monthly` is the `P10 LRS Disk` price (19.71)

#### Scenario: Too large

- **WHEN** `size_gb` is 99999
- **THEN** the status is `NotFound`

Tested by: TestEstimateCost_Disk_Success, TestEstimateCost_Disk_ValidationErrors, TestEstimateCost_Disk_AllTypes, TestEstimateCost_Disk_UnsupportedTypes, TestEstimateCost_Disk_SizeScaling, TestEstimateCost_Disk_SizeEdgeCases, TestTierForSize

### Requirement: Nested attributes on shared-quote estimates

For every type that uses the `GetProjectedCost` quote, `EstimateCost` SHALL read nested attributes
such as native `sku.name`, `sku.capacity`, `sku.tier`, and `agentPoolProfiles` the way
`GetProjectedCost` reads descriptor `attributes`, and SHALL return the same monthly cost for the
same known inputs. An AKS tier that is the Pulumi unknown placeholder SHALL be `InvalidArgument`,
not the default Free tier. An empty Windows block SHALL stay a Windows guest when another field of
the same object is unknown.

#### Scenario: Native SKU object

- **WHEN** `EstimateCost` receives a native SQL database, load balancer, App Service plan, storage
  account, or scale set whose `sku` is an object
- **THEN** `cost_monthly` equals `cost_per_month` from `GetProjectedCost` for the same attributes

#### Scenario: Unknown AKS tier

- **WHEN** `EstimateCost` receives an AKS cluster whose `skuTier` or `sku.tier` is the unknown
  placeholder
- **THEN** the status is `InvalidArgument`

#### Scenario: Native AKS cluster with nested attributes and `kubernetesVersion`

- **WHEN** `EstimateCost` receives `azure-native:containerservice:ManagedCluster` with `location`,
  `sku: {name: "Base", tier: "Standard"}`, `agentPoolProfiles`, and `kubernetesVersion: "1.30"`
- **THEN** `cost_monthly` equals the control plane plus node pools and `support_lifecycle` carries
  `STANDARD` and `EXTENDED` monthly costs matching `GetProjectedCost`

Tested by: TestEstimateCost_NativeSKUObject_MatchesProjectedCost, TestEstimateCost_UnknownTierInput_ReturnsInvalidArgument, TestEstimateCost_EmptyWindowsBlock_StaysWindows, TestAKSSupportLifecycle_TiersWithVersion_ReportsStandardAndExtendedWindows, TestAKSSupportLifecycle_NodePools_IncludedInBothWindows, TestAKSSupportLifecycle_ProviderInputsAndNonAKS_MatchesScope
