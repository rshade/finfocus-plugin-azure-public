# type-resolution Specification

## Purpose

Translate Terraform `azurerm_*` resource types into classic `azure:` Pulumi type tokens through
`ResolveResourceTypes` so FinFocus core can price OpenTofu and Terraform plans with this plugin.

## Requirements

### Requirement: Resolve supported `azurerm` Terraform types

`ResolveResourceTypes` SHALL serve the static `azurerm_*` to classic `azure:` Pulumi token table
from `pkg/typeregistry` under `SOURCE_FORMAT_TERRAFORM` with a 24-hour `expires_at` caching hint.
The table SHALL map:

- `azurerm_linux_virtual_machine` to `azure:compute/linuxVirtualMachine:LinuxVirtualMachine`
- `azurerm_windows_virtual_machine` to `azure:compute/windowsVirtualMachine:WindowsVirtualMachine`
- `azurerm_virtual_machine` to `azure:compute/virtualMachine:VirtualMachine`
- `azurerm_linux_virtual_machine_scale_set` to `azure:compute/linuxVirtualMachineScaleSet:LinuxVirtualMachineScaleSet`
- `azurerm_windows_virtual_machine_scale_set` to `azure:compute/windowsVirtualMachineScaleSet:WindowsVirtualMachineScaleSet`
- `azurerm_orchestrated_virtual_machine_scale_set` to `azure:compute/orchestratedVirtualMachineScaleSet:OrchestratedVirtualMachineScaleSet`
- `azurerm_managed_disk` to `azure:compute/managedDisk:ManagedDisk`
- `azurerm_service_plan` to `azure:appservice/servicePlan:ServicePlan`
- `azurerm_lb` to `azure:lb/loadBalancer:LoadBalancer`
- `azurerm_kubernetes_cluster` to `azure:containerservice/kubernetesCluster:KubernetesCluster`
- `azurerm_storage_account` to `azure:storage/account:Account`
- `azurerm_mssql_database` to `azure:mssql/database:Database`
- `azurerm_cosmosdb_account` to `azure:cosmosdb/account:Account`
- `azurerm_nat_gateway` to `azure:network/natGateway:NatGateway`
- `azurerm_public_ip` to `azure:network/publicIp:PublicIp`
- `azurerm_application_gateway` to `azure:network/applicationGateway:ApplicationGateway`
- `azurerm_firewall` to `azure:network/firewall:Firewall`
- `azurerm_bastion_host` to `azure:compute/bastionHost:BastionHost`
- `azurerm_virtual_network_gateway` to `azure:network/virtualNetworkGateway:VirtualNetworkGateway`
- `azurerm_container_registry` to `azure:containerservice/registry:Registry`
- `azurerm_postgresql_flexible_server` to `azure:postgresql/flexibleServer:FlexibleServer`
- `azurerm_mysql_flexible_server` to `azure:mysql/flexibleServer:FlexibleServer`
- `azurerm_redis_cache` to `azure:redis/cache:Cache`
- `azurerm_managed_redis` to `azure:managedredis/managedRedis:ManagedRedis`
- `azurerm_cognitive_deployment` to `azure:cognitive/deployment:Deployment`
- `azurerm_resource_group` to `azure:core/resourceGroup:ResourceGroup`
- `azurerm_virtual_network` to `azure:network/virtualNetwork:VirtualNetwork`
- `azurerm_subnet` to `azure:network/subnet:Subnet`
- `azurerm_network_interface` to `azure:network/networkInterface:NetworkInterface`
- `azurerm_network_security_group` to `azure:network/networkSecurityGroup:NetworkSecurityGroup`
- `azurerm_network_security_rule` to `azure:network/networkSecurityRule:NetworkSecurityRule`
- `azurerm_route_table` to `azure:network/routeTable:RouteTable`
- `azurerm_route` to `azure:network/route:Route`
- `azurerm_user_assigned_identity` to `azure:authorization/userAssignedIdentity:UserAssignedIdentity`
- `azurerm_role_assignment` to `azure:authorization/assignment:Assignment`

Unknown resource types and non-Terraform source formats SHALL be omitted from the response map
without returning an error. Every Pulumi token in the table SHALL be recognized by the plugin's
resource classifier or its zero-cost table. Every type in `SupportedResourceTypes` SHALL have a
Terraform entry, except `web/FunctionApp` and `storage/BlobStorage`.

#### Scenario: Known Terraform types resolve over gRPC

- **WHEN** `ResolveResourceTypes` is called over gRPC with `SOURCE_FORMAT_TERRAFORM` and the 35
  `azurerm_*` types
- **THEN** all 35 resolve to their classic `azure:` Pulumi tokens
- **AND** `expires_at` is set to roughly 24 hours in the future

#### Scenario: Unknown type is omitted without error

- **WHEN** `ResolveResourceTypes` is called with `azurerm_key_vault`
- **THEN** the RPC succeeds with no error
- **AND** `azurerm_key_vault` is absent from `mappings`

#### Scenario: Registry tokens match classifier

- **WHEN** every Pulumi token in `typeregistry.TerraformMappings()` is passed to the resource
  classifier
- **THEN** every token is recognized as a priced or zero-cost Azure resource type

#### Scenario: Supported type without a Terraform entry

- **WHEN** a type is added to `SupportedResourceTypes` with no Terraform entry and no listed reason
- **THEN** the coverage test fails and names the type

#### Scenario: Planned resources are priced through resolution

- **WHEN** each resource of the Terraform plan fixture, or of its state files, is resolved and
  quoted
- **THEN** its monthly cost matches the Retail Prices rows recorded with the fixture
- **AND** `azurerm_storage_account`, `azurerm_cosmosdb_account`, and `azurerm_mssql_database`
  return `InvalidArgument` naming a missing input
- **AND** a regional `azurerm_cognitive_deployment` returns `InvalidArgument` naming `region`

Tested by: TestNew_TerraformTypes_ResolveToExpectedTokens, TestNew_UnknownTypesAndFormats_OmittedWithoutError, TestTerraformMappings_MutatedCopy_LeavesTableUnchanged, TestResolveResourceTypes_OverGRPC_ResolvesAndOmitsUnknown, TestResolveResourceTypes_AllMappedTokens_RecognizedByClassifier, TestTerraformMappings_SupportedTypes_HaveEntryOrReason, TestGetProjectedCost_RealTerraformPlan_MatchesRetailPrices, TestGetProjectedCost_TerraformState_MatchesRetailPrices
