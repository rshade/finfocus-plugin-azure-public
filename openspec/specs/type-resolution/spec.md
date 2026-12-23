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

Unknown resource types and non-Terraform source formats SHALL be omitted from the response map
without returning an error. Every Pulumi token in the table SHALL be recognized by the plugin's
resource classifier.

#### Scenario: Known Terraform types resolve over gRPC

- **WHEN** `ResolveResourceTypes` is called over gRPC with `SOURCE_FORMAT_TERRAFORM` and the 13
  `azurerm_*` types
- **THEN** all 13 resolve to their classic `azure:` Pulumi tokens
- **AND** `expires_at` is set to roughly 24 hours in the future

#### Scenario: Unknown type is omitted without error

- **WHEN** `ResolveResourceTypes` is called with `azurerm_nat_gateway`
- **THEN** the RPC succeeds with no error
- **AND** `azurerm_nat_gateway` is absent from `mappings`

#### Scenario: Registry tokens match classifier

- **WHEN** every Pulumi token in `typeregistry.TerraformMappings()` is passed to the resource
  classifier
- **THEN** every token is recognized as a supported Azure resource type

#### Scenario: Planned resources are priced through resolution

- **WHEN** each resource of the Terraform plan fixture, or of its state files, is resolved and
  quoted
- **THEN** its monthly cost matches the Retail Prices rows recorded with the fixture
- **AND** `azurerm_storage_account`, `azurerm_cosmosdb_account`, and `azurerm_mssql_database`
  return `InvalidArgument` naming a missing input

Tested by: TestNew_TerraformTypes_ResolveToExpectedTokens, TestNew_UnknownTypesAndFormats_OmittedWithoutError, TestTerraformMappings_MutatedCopy_LeavesTableUnchanged, TestResolveResourceTypes_OverGRPC_ResolvesAndOmitsUnknown, TestResolveResourceTypes_AllMappedTokens_RecognizedByClassifier, TestGetProjectedCost_RealTerraformPlan_MatchesRetailPrices, TestGetProjectedCost_TerraformState_MatchesRetailPrices
