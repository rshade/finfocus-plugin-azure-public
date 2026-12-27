# resource-mapping Specification

## Purpose

Turn a FinFocus `ResourceDescriptor` into an Azure Retail Prices `PriceQuery`: accept the Azure
providers and Pulumi type tokens, resolve region and SKU from fields, tags, and attributes, and
reject incomplete or unsupported descriptors with the right error.

## Requirements

### Requirement: Supported types map to Azure services

`MapDescriptorToQuery` SHALL map each supported canonical resource type to its Azure service name
(`compute/VirtualMachine` to `Virtual Machines`, `storage/ManagedDisk` to `Managed Disks`,
`storage/BlobStorage` to `Storage`), SHALL pass the region and SKU through without normalization
(`Standard_D2s_v3` stays `Standard_D2s_v3`), and SHALL default the currency to `USD`.
`SupportedResourceTypes` SHALL list exactly the thirty-two canonical types, sorted:
`authorization/RoleAssignment`, `cache/ManagedRedis`, `cache/Redis`,
`cognitiveservices/Deployment`, `compute/VirtualMachine`,
`containerregistry/Registry`, `containerservice/KubernetesCluster`, `core/ResourceGroup`,
`cosmosdb/Account`, `database/MySQLFlexibleServer`, `database/PostgreSQLFlexibleServer`,
`managedidentity/UserAssignedIdentity`, `network/ApplicationGateway`, `network/AzureFirewall`,
`network/BastionHost`, `network/LoadBalancer`, `network/NatGateway`, `network/NetworkInterface`,
`network/NetworkSecurityGroup`, `network/NetworkSecurityRule`, `network/PublicIPAddress`,
`network/Route`, `network/RouteTable`, `network/Subnet`, `network/VirtualNetwork`,
`network/VirtualNetworkGateway`, `sql/Database`, `storage/BlobStorage`, `storage/ManagedDisk`,
`storage/StorageAccount`, `web/AppServicePlan`, `web/FunctionApp`.
Zero-cost types have no Retail Prices API query, so `MapDescriptorToQuery` SHALL continue
returning `ErrUnsupportedResourceType` for them.

#### Scenario: Virtual machine query

- **WHEN** a descriptor has provider `azure`, type `compute/VirtualMachine`, region `eastus`, and
  SKU `Standard_B1s`
- **THEN** the query has `ArmRegionName` `eastus`, `ArmSkuName` `Standard_B1s`, service
  `Virtual Machines`, and currency `USD`

Tested by: TestMapDescriptorToQuery_ValidVM, TestMapDescriptorToQuery_DiskResources, TestSupportedResourceTypes, TestZeroCostRPCs_AllTokens_ReturnZeroWithoutHTTP

### Requirement: Case-insensitive types and Pulumi type tokens

Resource type matching SHALL be case-insensitive. The classifier SHALL accept classic (`azure:`)
and Azure Native (`azure-native:`) Pulumi type tokens for every supported type, including
`azure:compute/linuxVirtualMachine:LinuxVirtualMachine`,
`azure:compute/windowsVirtualMachine:WindowsVirtualMachine`, `azure-native:compute:VirtualMachine`,
`azure-native:compute:VirtualMachineScaleSet`, `azure:compute/managedDisk:ManagedDisk`,
`azure-native:compute:Disk`, `azure:storage/account:Account`,
`azure-native:storage:StorageAccount`, `azure:appservice/servicePlan:ServicePlan`,
`azure-native:web:AppServicePlan`, `azure:mssql/database:Database`, `azure-native:sql:Database`,
`azure-native:documentdb:DatabaseAccount`, `azure:lb/loadBalancer:LoadBalancer`,
`azure-native:network:LoadBalancer`, `azure:network/natGateway:NatGateway`,
`azure-native:network:NatGateway`, `azure:network/publicIp:PublicIp`,
`azure-native:network:PublicIPAddress`, `azure:network/applicationGateway:ApplicationGateway`,
`azure-native:network:ApplicationGateway`, `azure:network/firewall:Firewall`,
`azure-native:network:AzureFirewall`, `azure:compute/bastionHost:BastionHost`,
`azure-native:network:BastionHost`,
`azure:network/virtualNetworkGateway:VirtualNetworkGateway`,
`azure-native:network:VirtualNetworkGateway`, `azure:postgresql/flexibleServer:FlexibleServer`,
`azure-native:dbforpostgresql:Server`, `azure:mysql/flexibleServer:FlexibleServer`,
`azure-native:dbformysql:Server`, `azure:redis/cache:Cache`, `azure-native:cache:Redis`,
`azure-native:redis:Redis`, `azure:managedredis/managedRedis:ManagedRedis`,
`azure-native:cache:RedisEnterprise`, `azure-native:redisenterprise:RedisEnterprise`,
`azure:containerservice/registry:Registry`, `azure-native:containerregistry:Registry`,
`azure:cognitive/deployment:Deployment`, and `azure-native:cognitiveservices:Deployment`. `azure-native:web:WebApp` SHALL be a Function App only when
tag `kind` is `FunctionApp`; without it, and for `azure-native:networkcloud:VirtualMachine`, the
classifier SHALL return `Unimplemented`. Per-type Pulumi SKU properties (classic
`storageAccountType`, `skuName`, `skuTier`, `accountTier` plus `accountReplicationType`, native
`sku.tier`) SHALL satisfy the SKU requirement, while inputs the quote cannot price (native AKS
`Base` with no tier, `Automatic`, native SQL `GP_Gen5` with no vCore count, plan `osType`
`WindowsContainer`, `workerCount` 0, native storage `kind` `BlobStorage`) SHALL return an error.
A request SHALL get the same answer from every cost RPC whether its provider is `azure` or
`azure-native`.

#### Scenario: Upper-case canonical type

- **WHEN** the resource type is `COMPUTE/VIRTUALMACHINE`
- **THEN** the query service is `Virtual Machines`

#### Scenario: Native web app that is not a function

- **WHEN** the type is `azure-native:web:WebApp` and tag `kind` is absent
- **THEN** `Supports` reports unsupported
- **AND** classification fails with `Unimplemented`

#### Scenario: Provider does not change the answer

- **WHEN** an Azure Native resource from the real Pulumi plan is sent with provider `azure` and
  again with provider `azure-native`
- **THEN** `GetProjectedCost`, `Supports`, `DryRun`, and `GetPricingSpec` return equal responses
  or the same error code and message

Tested by: TestMapDescriptorToQuery_CaseInsensitiveResourceType, TestSupportsRealPulumiTokens, TestAzureNativeVMQuoteMatchesAzure, TestCostRPCs_AzureNativeTokens_SameForBothProviders, TestMapDescriptorToQuery_RealPulumiProperties_AcceptsPerTypeSKU, TestMapDescriptorToQuery_UnpriceablePulumiInput_ReturnsError

### Requirement: Tag fallback and primary-field precedence

When the descriptor `Region` or `Sku` is empty, the mapper SHALL read tag `region` or tag `sku`.
A non-empty primary field SHALL take precedence over the tag.

#### Scenario: Tags fill empty fields

- **WHEN** `Region` and `Sku` are empty and tags are `region=eastus`, `sku=Standard_B1s`
- **THEN** the query region is `eastus` and the SKU is `Standard_B1s`

#### Scenario: Primary fields win

- **WHEN** `Region` is `eastus`, `Sku` is `Standard_B1s`, and tags name `westus2` and
  `Standard_D2s_v3`
- **THEN** the query uses `eastus` and `Standard_B1s`

Tested by: TestMapDescriptorToQuery_TagFallback, TestMapDescriptorToQuery_PrimaryFieldTakesPrecedence

### Requirement: Missing fields are reported together as InvalidArgument

A nil descriptor, or one whose required fields (region, SKU, or type-specific required fields) are
missing or empty after tag fallback, SHALL return an error wrapping `ErrMissingRequiredFields` that
names every missing field. For `cognitiveservices/Deployment`, `GlobalProvisionedManaged` SHALL NOT
require a region, while `DataZoneProvisionedManaged` and `ProvisionedManaged` without a region
SHALL wrap `ErrMissingRequiredFields` starting with `missing required fields: region` and explain
that the price depends on the region and that region must be set to the account's location. The
status SHALL be
`InvalidArgument` with message `missing required field(s): region, sku` when both are missing on
standard resources, and the field list SHALL survive wrapping.

#### Scenario: Both fields missing

- **WHEN** a VM descriptor has no region, no SKU, and no tags
- **THEN** the error wraps `ErrMissingRequiredFields`
- **AND** the message names both `region` and `sku`

Tested by: TestMapDescriptorToQuery_MissingRegion, TestMapDescriptorToQuery_MissingSKU, TestMapDescriptorToQuery_BothFieldsMissing, TestMapDescriptorToQuery_EmptyStringTreatedAsMissing, TestMapDescriptorToQuery_NilDescriptor, TestMissingFieldsError_Wrapped_KeepsStatusAndFields, TestMapToGRPCStatus_WrappedMissingRequiredFields

### Requirement: Unsupported types and providers

An unknown resource type, or a provider other than `azure` or `azure-native`, SHALL make
`MapDescriptorToQuery` return an error wrapping `ErrUnsupportedResourceType` that names the type or
provider. `MapToGRPCStatus` SHALL map that error, wrapped or not, to `Unimplemented` and keep the
message. The cost RPCs check the provider before the mapper runs, so this mapper error reaches a
caller only as the reason in a `Supports` or `DryRun` response; the codes the cost RPCs return are
in "Unpriced providers and types return documented status codes".

#### Scenario: Unknown type

- **WHEN** the type is `custom/Widget`
- **THEN** the error wraps `ErrUnsupportedResourceType` and contains `custom/Widget`

#### Scenario: Another cloud

- **WHEN** the provider is `aws`
- **THEN** the error wraps `ErrUnsupportedResourceType` and contains `aws`

Tested by: TestMapDescriptorToQuery_UnsupportedResourceType, TestMapDescriptorToQuery_NonAzureProvider, TestMapToGRPCStatus, TestMapToGRPCStatus_WrappedUnsupportedResourceType

### Requirement: Pulumi unknown placeholder is skipped

The Pulumi unknown value `04da6b54-80e4-46f7-96ec-b56ff0331ba9` SHALL be treated as absent wherever
it appears: an attribute value containing it SHALL produce no tag, and a per-type SKU property
holding it SHALL fall through to the next source. A VM whose region or size is only that
placeholder SHALL fail with `InvalidArgument` naming `region` or `sku` without calling Azure.

#### Scenario: Unknown location attribute

- **WHEN** attribute `location` is the placeholder and `hardwareProfile.vmSize` is `Standard_B2s`
- **THEN** `GetProjectedCost` returns `InvalidArgument` naming `region`
- **AND** no price request is sent

#### Scenario: Unknown disk property

- **WHEN** tag `storageAccountType` is the placeholder and `disk_type` is `Standard_LRS`
- **THEN** the disk SKU is `Standard_LRS`

Tested by: TestAttributeTags_UnknownPlaceholder_SkipsEveryValueContainingIt, TestDiskSKU_RealPulumiProperties_ResolvesDiskType, TestGetProjectedCost_UnknownAttributes_MatchTagOnlyResults, TestGetProjectedCost_NativeScaleSetUnknownCapacity_FallsBackToTag

### Requirement: Attributes merge into tags

Descriptor `attributes` SHALL be flattened into tags the way FinFocus core formats them: nested
keys joined with `.` (`sku.name`, `sku.capacity`), the parent key of an object also set to a
summary value (`sku` is `GP_Gen5` for `{name: GP_Gen5, capacity: 4}`, `hardwareProfile` is the
`vmSize`), lists joined with `,` and indexed (`zones.0`), and keys starting with `__` skipped.
On a key conflict the attribute value SHALL win; tag-only keys SHALL be kept and the request
descriptor SHALL NOT be modified. A descriptor without attributes SHALL be returned unchanged.

#### Scenario: Attribute overrides a stale tag

- **WHEN** tag `sku.capacity` is `2` and attribute `sku.capacity` is `5`
- **THEN** the merged tag `sku.capacity` is `5`
- **AND** the original descriptor tag is still `2`

Tested by: TestAttributeTags_Flatten_MatchesCoreTagFormat, TestAttributeTags_ValueShapes_MatchCoreConvertValueToString, TestWithAttributeTags_NoAttributes_ReturnsSameDescriptor, TestWithAttributeTags_Conflict_AttributesWin, TestGetProjectedCost_NativeScaleSetCapacityInAttributes_PricesInstances

### Requirement: Attribute and tag size limits

Attributes larger than `pluginsdk.MaxAttributesBytes` SHALL be rejected with `InvalidArgument`.
Flattening SHALL stay bounded: at most `maxAttributeTags` tags and keys of at most
`maxAttributeDepth` segments, keeping shallow keys. A descriptor with more than 256 tags, or a tag
value longer than 2048 bytes, SHALL fail every cost RPC with `InvalidArgument` naming the limit
and SHALL NOT query Azure.

#### Scenario: Too many tags

- **WHEN** a descriptor carries 300 tags
- **THEN** `GetProjectedCost`, `GetActualCost`, and `GetPricingSpec` return `InvalidArgument`
  containing `tag count 300 exceeds maximum 256`
- **AND** no price request is sent

Tested by: TestWithAttributeTags_OverSizeLimit_ReturnsInvalidArgument, TestAttributeTags_DeepAndWide_StaysBounded, TestDescriptorLimits_EachRPC_RejectOverLimitTags

### Requirement: Unpriced providers and types return documented status codes

Served through the SDK, `GetProjectedCost`, `GetActualCost`, and
`GetPricingSpec` SHALL return `InvalidArgument` with a message containing
`unsupported provider: <provider>` when the descriptor's provider is not `azure`
or `azure-native`. FinFocus core's conformance check accepts only `NotFound` or
`InvalidArgument` for such a resource. An empty provider SHALL be
`InvalidArgument` naming `provider`, and `GetActualCost` without a descriptor,
which reads the provider from the request tags, SHALL apply the same rules.
They SHALL return `Unimplemented` with a
message containing `unsupported resource type` for an Azure type the plugin does
not price, and `EstimateCost`, whose request carries only a resource type, SHALL
return `Unimplemented` for a type it does not price. `Supports` SHALL answer
unsupported with a reason, and `DryRun` SHALL report the type unsupported, without
an error, for both inputs.

#### Scenario: Core conformance AWS resource

- **WHEN** `GetProjectedCost` is called with provider `aws`, type `invalid:resource`, region `us-east-1`, SKU `non-existent`
- **THEN** the status is `InvalidArgument` with message `unsupported provider: aws`
- **AND** `GetActualCost` and `GetPricingSpec` return the same code

#### Scenario: Unknown Azure type

- **WHEN** a cost RPC is called with provider `azure` and type `azure:foo/bar:Baz`
- **THEN** the status is `Unimplemented` with a message containing `unsupported resource type`

#### Scenario: Supports declines instead of failing

- **WHEN** `Supports` is called with either input
- **THEN** it returns `supported=false` with a non-empty reason and no error

Tested by: TestDescriptorRPCs_UnpricedInput_ReturnDocumentedCode

### Requirement: Terraform one-item blocks read as objects

Terraform sends a nested block as a list. For the blocks `sku`, `autoscaleConfiguration`,
`highAvailability`, `storage`, and `model`, every RPC that reads a descriptor, and `EstimateCost`,
SHALL read `<block>.0.<field>` as `<block>.<field>`. When the same source (tags or attributes) also
holds `<block>.<field>`, that value SHALL win. An attribute in either shape SHALL win over a tag in
either shape. A block with an entry `1`, and any other list, SHALL NOT be read this way. The request
descriptor SHALL NOT be modified.

#### Scenario: Application Gateway capacity from Terraform

- **WHEN** a `Standard_v2` Application Gateway in `westeurope` has `sku` as a list of one object with
  `capacity` 2
- **THEN** `cost_per_month` is 306.60, the same as for the Pulumi object

#### Scenario: High availability and storage from Terraform

- **WHEN** a MySQL Flexible Server has `storage` with `sizeGb` 128 and `highAvailability` with mode
  `ZoneRedundant`, each as a list of one object
- **THEN** storage is priced and `high_availability` is in the breakdown

#### Scenario: Stale tag

- **WHEN** tag `sku.capacity` is `9` and attribute `sku` is a list of one object with `capacity` 2
- **THEN** the merged tag `sku.capacity` is `2`

Tested by: TestWithAttributeTags_SingleBlock_ReadAsObject, TestGetProjectedCost_SingleBlockShapes_MatchObject, TestEstimateCost_SingleBlock_MatchesProjected, TestEstimateCost_SingleBlockUnknownValue_IsRefused, TestGetProjectedCost_RealTerraformPlan_MatchesRetailPrices, TestGetProjectedCost_TerraformState_MatchesRetailPrices
