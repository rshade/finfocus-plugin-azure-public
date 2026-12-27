// Package typeregistry holds the Terraform-to-Pulumi resource type table that
// finfocus-plugin-azure-public serves through the finfocus-spec
// ResolveResourceTypes RPC.
//
// Core sends Terraform resource types (e.g., "azurerm_linux_virtual_machine")
// to plugins that advertise the resolve_resource_types capability and maps them
// to classic Pulumi type tokens (e.g.,
// "azure:compute/linuxVirtualMachine:LinuxVirtualMachine"). The mappings are
// static and region-independent.
package typeregistry

import (
	"time"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

// defaultTTL is the caching hint applied to every Resolve() response.
// Type mappings are static within a plugin release, so a 24-hour TTL is
// appropriate; callers may apply their own maximum TTL policy.
const defaultTTL = 24 * time.Hour

// TerraformMappings returns a copy of the static table mapping supported
// azurerm_* Terraform resource types to classic azure: Pulumi type tokens.
// Types not listed here are omitted from ResolveResourceTypes responses without
// error. Each call returns a new map so callers cannot mutate the registry.
func TerraformMappings() map[string]string {
	return map[string]string{
		// Compute
		"azurerm_linux_virtual_machine":                  "azure:compute/linuxVirtualMachine:LinuxVirtualMachine",
		"azurerm_windows_virtual_machine":                "azure:compute/windowsVirtualMachine:WindowsVirtualMachine",
		"azurerm_virtual_machine":                        "azure:compute/virtualMachine:VirtualMachine",
		"azurerm_linux_virtual_machine_scale_set":        "azure:compute/linuxVirtualMachineScaleSet:LinuxVirtualMachineScaleSet",
		"azurerm_windows_virtual_machine_scale_set":      "azure:compute/windowsVirtualMachineScaleSet:WindowsVirtualMachineScaleSet",
		"azurerm_orchestrated_virtual_machine_scale_set": "azure:compute/orchestratedVirtualMachineScaleSet:OrchestratedVirtualMachineScaleSet",
		"azurerm_managed_disk":                           "azure:compute/managedDisk:ManagedDisk",

		// App Service
		"azurerm_service_plan": "azure:appservice/servicePlan:ServicePlan",

		// Networking
		"azurerm_lb":                      "azure:lb/loadBalancer:LoadBalancer",
		"azurerm_nat_gateway":             "azure:network/natGateway:NatGateway",
		"azurerm_public_ip":               "azure:network/publicIp:PublicIp",
		"azurerm_application_gateway":     "azure:network/applicationGateway:ApplicationGateway",
		"azurerm_firewall":                "azure:network/firewall:Firewall",
		"azurerm_bastion_host":            "azure:compute/bastionHost:BastionHost",
		"azurerm_virtual_network_gateway": "azure:network/virtualNetworkGateway:VirtualNetworkGateway",

		// Containers
		"azurerm_kubernetes_cluster": "azure:containerservice/kubernetesCluster:KubernetesCluster",
		"azurerm_container_registry": "azure:containerservice/registry:Registry",

		// Storage
		"azurerm_storage_account": "azure:storage/account:Account",

		// Databases
		"azurerm_mssql_database":             "azure:mssql/database:Database",
		"azurerm_cosmosdb_account":           "azure:cosmosdb/account:Account",
		"azurerm_postgresql_flexible_server": "azure:postgresql/flexibleServer:FlexibleServer",
		"azurerm_mysql_flexible_server":      "azure:mysql/flexibleServer:FlexibleServer",

		// Caches
		"azurerm_redis_cache":   "azure:redis/cache:Cache",
		"azurerm_managed_redis": "azure:managedredis/managedRedis:ManagedRedis",

		// AI model deployments
		"azurerm_cognitive_deployment": "azure:cognitive/deployment:Deployment",

		// No direct charge
		"azurerm_resource_group":         "azure:core/resourceGroup:ResourceGroup",
		"azurerm_virtual_network":        "azure:network/virtualNetwork:VirtualNetwork",
		"azurerm_subnet":                 "azure:network/subnet:Subnet",
		"azurerm_network_interface":      "azure:network/networkInterface:NetworkInterface",
		"azurerm_network_security_group": "azure:network/networkSecurityGroup:NetworkSecurityGroup",
		"azurerm_network_security_rule":  "azure:network/networkSecurityRule:NetworkSecurityRule",
		"azurerm_route_table":            "azure:network/routeTable:RouteTable",
		"azurerm_route":                  "azure:network/route:Route",
		"azurerm_user_assigned_identity": "azure:authorization/userAssignedIdentity:UserAssignedIdentity",
		"azurerm_role_assignment":        "azure:authorization/assignment:Assignment",
	}
}

// New creates a TypeRegistry pre-populated with the supported azurerm_*
// Terraform-to-Pulumi mappings and a 24-hour default expires_at caching hint.
// The returned registry is safe for concurrent reads after construction.
func New() *pluginsdk.TypeRegistry {
	registry := pluginsdk.NewTypeRegistry(pluginsdk.WithDefaultTTL(defaultTTL))
	registry.RegisterMappings(finfocusv1.SourceFormat_SOURCE_FORMAT_TERRAFORM, TerraformMappings())
	return registry
}
