## MODIFIED Requirements

### Requirement: Supported types map to Azure services

`MapDescriptorToQuery` SHALL map each supported canonical resource type to its Azure service name
(`compute/VirtualMachine` to `Virtual Machines`, `storage/ManagedDisk` to `Managed Disks`,
`storage/BlobStorage` to `Storage`), SHALL pass the region and SKU through without normalization
(`Standard_D2s_v3` stays `Standard_D2s_v3`), and SHALL default the currency to `USD`.
`SupportedResourceTypes` SHALL list exactly the twenty-eight canonical types, sorted:
`authorization/RoleAssignment`, `compute/VirtualMachine`, `containerservice/KubernetesCluster`,
`core/ResourceGroup`, `cosmosdb/Account`, `database/MySQLFlexibleServer`,
`database/PostgreSQLFlexibleServer`, `managedidentity/UserAssignedIdentity`,
`network/ApplicationGateway`, `network/AzureFirewall`, `network/BastionHost`,
`network/LoadBalancer`, `network/NatGateway`, `network/NetworkInterface`,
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
`azure-native:dbforpostgresql:Server`, `azure:mysql/flexibleServer:FlexibleServer`, and
`azure-native:dbformysql:Server`. `azure-native:web:WebApp` SHALL be a Function App only when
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
