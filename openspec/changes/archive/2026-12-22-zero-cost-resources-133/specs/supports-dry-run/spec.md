## MODIFIED Requirements

### Requirement: Supports accepts complete supported descriptors

`Supports` SHALL return `supported=true` for a descriptor with provider `azure`, a supported type,
a region, and a SKU, including when the SKU is only in `attributes` (native SQL `sku.name` plus
`sku.capacity`). For zero-cost types without a paid setting
(see the `zero-cost` spec), `Supports` SHALL return `supported=true` without a
region or SKU.

#### Scenario: Managed disk

- **WHEN** `Supports` receives provider `azure`, type `storage/ManagedDisk`, SKU `Premium_LRS`,
  region `westus2`
- **THEN** `supported` is true

Tested by: TestSupports_ValidVM_ReturnsTrue, TestSupports_ManagedDisk_ReturnsTrue, TestSupportsAndDryRun_SkuOnlyInAttributes_AreSupported, TestZeroCostRPCs_AllTokens_ReturnZeroWithoutHTTP, TestZeroCostRPCs_NetworkInterfaceAuxiliarySKU_RejectsAcceleratedConnections

### Requirement: Empty provider is inferred from the type token

When the descriptor provider is empty, `DryRun` SHALL infer provider `azure` from an `azure:` or
`azure-native:` token or a bare canonical type, so the type-only request that
`finfocus plugin inspect <plugin> <type>` sends is a supported type with field mappings and a
configuration error naming `region` for retail-priced types, or configuration-valid with no errors
for zero-cost types.

#### Scenario: plugin inspect request

- **WHEN** `DryRun` is called over gRPC with only type `azure-native:documentdb:DatabaseAccount`
- **THEN** `resource_type_supported` is true and `configuration_valid` is false
- **AND** `configuration_errors` mention `region`

Tested by: TestDryRunDescriptor_EmptyProvider_InfersAzureForEveryPackage, TestHandleDryRun_PluginInspectRequest_ReturnsFieldMappings, TestZeroCostRPCs_CaseInsensitiveAndCurrency_HonourInput
