package bicepparse

import "strings"

const (
	providerAzure        = "azure"
	armDeploymentType    = "microsoft.resources/deployments"
	armResourceGroupType = "microsoft.resources/resourcegroups"
	functionAppToken     = "azure:appservice/functionApp:FunctionApp"
)

// armType describes one supported ARM/Bicep resource type.
type armType struct {
	name       string // Canonical ARM casing, without @api-version.
	pulumiType string // FinFocus Pulumi type token.
	zeroCost   bool   // No direct charge, so no region is required.
	// inlineField is the list property holding child resources of type
	// name/inlineField.
	inlineField string
}

func armTypes() []armType {
	return []armType{
		// Compute
		{name: "Microsoft.Compute/virtualMachines", pulumiType: "azure-native:compute:VirtualMachine"},
		{name: "Microsoft.Compute/virtualMachineScaleSets", pulumiType: "azure-native:compute:VirtualMachineScaleSet"},
		{name: "Microsoft.Compute/disks", pulumiType: "azure-native:compute:Disk"},

		// Storage
		{name: "Microsoft.Storage/storageAccounts", pulumiType: "azure-native:storage:StorageAccount"},

		// App Service & Functions
		{name: "Microsoft.Web/serverfarms", pulumiType: "azure-native:web:AppServicePlan"},
		{name: "Microsoft.Web/sites", pulumiType: functionAppToken},

		// Containers
		{
			name:       "Microsoft.ContainerService/managedClusters",
			pulumiType: "azure-native:containerservice:ManagedCluster",
		},
		{name: "Microsoft.ContainerRegistry/registries", pulumiType: "azure-native:containerregistry:Registry"},

		// Databases & Caches
		{name: "Microsoft.Sql/servers/databases", pulumiType: "azure-native:sql:Database"},
		{name: "Microsoft.DBforPostgreSQL/flexibleServers", pulumiType: "azure-native:dbforpostgresql:Server"},
		{name: "Microsoft.DBforMySQL/flexibleServers", pulumiType: "azure-native:dbformysql:Server"},
		{name: "Microsoft.DocumentDB/databaseAccounts", pulumiType: "azure-native:documentdb:DatabaseAccount"},
		{name: "Microsoft.Cache/redis", pulumiType: "azure-native:cache:Redis"},
		{name: "Microsoft.Cache/redisEnterprise", pulumiType: "azure-native:cache:RedisEnterprise"},

		// AI Model Deployments
		{name: aiDeploymentType, pulumiType: "azure-native:cognitiveservices:Deployment"},

		// Networking (priced)
		{name: "Microsoft.Network/loadBalancers", pulumiType: "azure-native:network:LoadBalancer"},
		{name: "Microsoft.Network/natGateways", pulumiType: "azure-native:network:NatGateway"},
		{name: "Microsoft.Network/publicIPAddresses", pulumiType: "azure-native:network:PublicIPAddress"},
		{name: "Microsoft.Network/applicationGateways", pulumiType: "azure-native:network:ApplicationGateway"},
		{name: "Microsoft.Network/azureFirewalls", pulumiType: "azure-native:network:AzureFirewall"},
		{name: "Microsoft.Network/bastionHosts", pulumiType: "azure-native:network:BastionHost"},
		{name: "Microsoft.Network/virtualNetworkGateways", pulumiType: "azure-native:network:VirtualNetworkGateway"},

		// Zero-cost
		{
			name:       "Microsoft.Resources/resourceGroups",
			pulumiType: "azure-native:resources:ResourceGroup",
			zeroCost:   true,
		},
		{
			name: "Microsoft.Network/virtualNetworks", pulumiType: "azure-native:network:VirtualNetwork",
			zeroCost: true, inlineField: "subnets",
		},
		{name: "Microsoft.Network/virtualNetworks/subnets", pulumiType: "azure-native:network:Subnet", zeroCost: true},
		{
			name:       "Microsoft.Network/networkInterfaces",
			pulumiType: "azure-native:network:NetworkInterface",
			zeroCost:   true,
		},
		{
			name: "Microsoft.Network/networkSecurityGroups", pulumiType: "azure-native:network:NetworkSecurityGroup",
			zeroCost: true, inlineField: "securityRules",
		},
		{
			name:       "Microsoft.Network/networkSecurityGroups/securityRules",
			pulumiType: "azure-native:network:SecurityRule", zeroCost: true,
		},
		{
			name: "Microsoft.Network/routeTables", pulumiType: "azure-native:network:RouteTable",
			zeroCost: true, inlineField: "routes",
		},
		{name: "Microsoft.Network/routeTables/routes", pulumiType: "azure-native:network:Route", zeroCost: true},
		{
			name:       "Microsoft.ManagedIdentity/userAssignedIdentities",
			pulumiType: "azure-native:managedidentity:UserAssignedIdentity", zeroCost: true,
		},
		{
			name:       "Microsoft.Authorization/roleAssignments",
			pulumiType: "azure-native:authorization:RoleAssignment", zeroCost: true,
		},
	}
}

// ARMMappings returns a fresh copy of the static table mapping supported
// Microsoft.* ARM/Bicep resource types (without @api-version) to FinFocus
// Pulumi type tokens. Keys preserve canonical ARM casing; lookups in Parse are
// case-insensitive.
func ARMMappings() map[string]string {
	types := armTypes()
	out := make(map[string]string, len(types))
	for _, t := range types {
		out[t.name] = t.pulumiType
	}
	return out
}

func armTypesByLowerName() map[string]armType {
	types := armTypes()
	out := make(map[string]armType, len(types))
	for _, t := range types {
		out[strings.ToLower(t.name)] = t
	}
	return out
}

func isFunctionAppKind(kind string) bool {
	hasFunc := false
	for _, tok := range strings.Split(strings.ToLower(kind), ",") {
		switch strings.TrimSpace(tok) {
		case "functionapp":
			hasFunc = true
		case "workflowapp":
			return false
		}
	}
	return hasFunc
}

const aiDeploymentType = "Microsoft.CognitiveServices/accounts/deployments"

func isRegionlessDeployment(rawType string, attrs map[string]any) bool {
	return strings.EqualFold(rawType, aiDeploymentType) &&
		strings.EqualFold(extractSKU(attrs), "GlobalProvisionedManaged")
}
