## MODIFIED Requirements

### Requirement: Supported types map to Azure services

`MapDescriptorToQuery` SHALL map each supported canonical resource type to its Azure service name
(`compute/VirtualMachine` to `Virtual Machines`, `storage/ManagedDisk` to `Managed Disks`,
`storage/BlobStorage` to `Storage`), SHALL pass the region and SKU through without normalization
(`Standard_D2s_v3` stays `Standard_D2s_v3`), and SHALL default the currency to `USD`.
`SupportedResourceTypes` SHALL list exactly the twenty canonical types, sorted:
`authorization/RoleAssignment`, `compute/VirtualMachine`, `containerservice/KubernetesCluster`,
`core/ResourceGroup`, `cosmosdb/Account`, `managedidentity/UserAssignedIdentity`,
`network/LoadBalancer`, `network/NetworkInterface`, `network/NetworkSecurityGroup`,
`network/NetworkSecurityRule`, `network/Route`, `network/RouteTable`, `network/Subnet`,
`network/VirtualNetwork`, `sql/Database`, `storage/BlobStorage`, `storage/ManagedDisk`,
`storage/StorageAccount`, `web/AppServicePlan`, `web/FunctionApp`.
Zero-cost types have no Retail Prices API query, so `MapDescriptorToQuery` SHALL continue
returning `ErrUnsupportedResourceType` for them.

#### Scenario: Virtual machine query

- **WHEN** a descriptor has provider `azure`, type `compute/VirtualMachine`, region `eastus`, and
  SKU `Standard_B1s`
- **THEN** the query has `ArmRegionName` `eastus`, `ArmSkuName` `Standard_B1s`, service
  `Virtual Machines`, and currency `USD`

Tested by: TestMapDescriptorToQuery_ValidVM, TestMapDescriptorToQuery_DiskResources, TestSupportedResourceTypes, TestZeroCostRPCs_AllTokens_ReturnZeroWithoutHTTP
