package pricing

import (
	"regexp"
	"strings"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	kindZeroCost              = "zerocost"
	canonicalNetworkInterface = "network/NetworkInterface"
	canonicalSubnet           = "network/Subnet"
	canonicalVirtualNetwork   = "network/VirtualNetwork"
	tagAuxiliarySKU           = "auxiliarySku"
	tagAuxiliaryMode          = "auxiliaryMode"
	auxiliaryNoneValue        = "None"

	zeroCostVNetSource = "https://learn.microsoft.com/en-us/azure/virtual-network/virtual-networks-overview"
	zeroCostVMSource   = "https://learn.microsoft.com/en-us/azure/virtual-machines/overview"
	// Accepted answer from a Microsoft employee.
	zeroCostRouteSource = "https://learn.microsoft.com/en-us/answers/questions/1160561/" +
		"azure-network-security-group-(nsg)-can-be-attached"
)

type zeroCostResource struct {
	canonical string
	classic   string
	native    string
	source    string
	detail    string
}

// zeroCostResources lists Azure resources that carry no direct Azure charge.
// Matching is a case-insensitive exact comparison of the whole type string
// against canonical, classic, or native. Paid networking types (private
// endpoints, peerings, public IP prefixes, DDoS protection plans, CDN routes,
// Azure Stack HCI NICs) are excluded; public IPs, NAT gateways, Application
// Gateways, Azure Firewalls, Azure Bastions, and VPN Gateways are priced
// separately.
//
//nolint:gochecknoglobals // Static lookup table; immutable after init.
var zeroCostResources = []zeroCostResource{
	{
		// Accepted Microsoft Q&A answer, not a product page.
		canonical: "core/ResourceGroup",
		classic:   "azure:core/resourceGroup:ResourceGroup",
		native:    "azure-native:resources:ResourceGroup",
		source: "https://learn.microsoft.com/en-us/answers/questions/5871083/" +
			"will-i-incur-any-charges-for-the-resource-group",
		detail: "no direct charge for core/ResourceGroup; resources inside the group are billed separately",
	},
	{
		canonical: canonicalVirtualNetwork,
		classic:   "azure:network/virtualNetwork:VirtualNetwork",
		native:    "azure-native:network:VirtualNetwork",
		source:    zeroCostVNetSource,
		detail: "no direct charge for network/VirtualNetwork; peering, gateways, public IPs, " +
			"standard service endpoints, and data transfer are billed separately",
	},
	{
		// Same source as virtual network: a subnet is part of the virtual network;
		// no page names it separately.
		canonical: canonicalSubnet,
		classic:   "azure:network/subnet:Subnet",
		native:    "azure-native:network:Subnet",
		source:    zeroCostVNetSource,
		detail: "no direct charge for network/Subnet; standard service endpoints and " +
			"attached NAT gateways or private endpoints are billed separately",
	},
	{
		canonical: canonicalNetworkInterface,
		classic:   "azure:network/networkInterface:NetworkInterface",
		native:    "azure-native:network:NetworkInterface",
		source:    zeroCostVMSource,
		detail: "no direct charge for network/NetworkInterface; attached public IPs, data transfer, " +
			"and Accelerated Connections auxiliary SKUs are billed separately",
	},
	{
		canonical: "network/NetworkSecurityGroup",
		classic:   "azure:network/networkSecurityGroup:NetworkSecurityGroup",
		native:    "azure-native:network:NetworkSecurityGroup",
		source:    zeroCostVMSource,
		detail: "no direct charge for network/NetworkSecurityGroup; " +
			"flow logs and traffic analytics are billed separately",
	},
	{
		// Same source as the security group.
		canonical: "network/NetworkSecurityRule",
		classic:   "azure:network/networkSecurityRule:NetworkSecurityRule",
		native:    "azure-native:network:SecurityRule",
		source:    zeroCostVMSource,
		detail: "no direct charge for network/NetworkSecurityRule; " +
			"flow logs and traffic analytics are billed separately",
	},
	{
		// Accepted answer from a Microsoft employee.
		canonical: "network/RouteTable",
		classic:   "azure:network/routeTable:RouteTable",
		native:    "azure-native:network:RouteTable",
		source:    zeroCostRouteSource,
		detail: "no direct charge for network/RouteTable; " +
			"routed appliances, gateways, and data transfer are billed separately",
	},
	{
		// Same source as the route table.
		canonical: "network/Route",
		classic:   "azure:network/route:Route",
		native:    "azure-native:network:Route",
		source:    zeroCostRouteSource,
		detail: "no direct charge for network/Route; " +
			"routed appliances, gateways, and data transfer are billed separately",
	},
	{
		canonical: "managedidentity/UserAssignedIdentity",
		classic:   "azure:authorization/userAssignedIdentity:UserAssignedIdentity",
		native:    "azure-native:managedidentity:UserAssignedIdentity",
		source:    "https://learn.microsoft.com/en-us/entra/identity/managed-identities-azure-resources/overview",
		detail:    "no direct charge for managedidentity/UserAssignedIdentity",
	},
	{
		canonical: "authorization/RoleAssignment",
		classic:   "azure:authorization/assignment:Assignment",
		native:    "azure-native:authorization:RoleAssignment",
		source:    "https://learn.microsoft.com/en-us/azure/role-based-access-control/overview",
		detail:    "no direct charge for authorization/RoleAssignment",
	},
}

func lookupZeroCost(resourceType string) (zeroCostResource, bool) {
	trimmed := strings.TrimSpace(resourceType)
	if trimmed == "" {
		return zeroCostResource{}, false
	}
	for _, entry := range zeroCostResources {
		if strings.EqualFold(trimmed, entry.canonical) ||
			strings.EqualFold(trimmed, entry.classic) ||
			strings.EqualFold(trimmed, entry.native) {
			return entry, true
		}
	}
	return zeroCostResource{}, false
}

// validate rejects settings that Azure bills for on an otherwise free type:
// Accelerated Connections on a network interface (meters A1/A2/A4/A8 Management
// NIC), and a standard service endpoint on a subnet, declared on the subnet or
// inline on its virtual network (meter Standard Service Endpoint Virtual
// Network, billed per virtual network per hour; basic endpoints are free).
// https://learn.microsoft.com/en-us/azure/private-link/service-endpoint-standard-overview
func (e zeroCostResource) validate(resourceType string, tags map[string]string) error {
	var paid string
	switch {
	case e.canonical == canonicalNetworkInterface && hasAcceleratedConnections(tags):
		paid = "Accelerated Connections auxiliary SKU"
	case (e.canonical == canonicalSubnet || e.canonical == canonicalVirtualNetwork) &&
		hasStandardServiceEndpoint(tags):
		paid = "standard service endpoint"
	default:
		return nil
	}
	return status.Errorf(
		codes.Unimplemented,
		"unsupported resource type %s: %s is billed separately",
		resourceType,
		paid,
	)
}

// standardServiceEndpointKey matches serviceEndpoints[].networkIdentifier, the
// setting that makes a service endpoint standard, on a subnet or on a subnet
// declared inline on its virtual network.
var standardServiceEndpointKey = regexp.MustCompile(
	`(?i)^(subnets\.\d+\.)?serviceEndpoints\.\d+\.networkIdentifier(\.|$)`,
)

func hasStandardServiceEndpoint(tags map[string]string) bool {
	for key := range tags {
		if standardServiceEndpointKey.MatchString(key) && pulumiTag(tags, key) != "" {
			return true
		}
	}
	return false
}

func hasAcceleratedConnections(tags map[string]string) bool {
	for _, key := range []string{tagAuxiliarySKU, tagAuxiliaryMode} {
		val := pulumiTag(tags, key)
		if val != "" && !strings.EqualFold(val, auxiliaryNoneValue) {
			return true
		}
	}
	return false
}

// checkZeroCostSupport is the shared Supports and DryRun check for zero-cost
// types, which have no Retail Prices PriceQuery. It reports whether desc
// matched a zero-cost type under an accepted Azure provider, and a non-empty
// reason when validate finds a paid setting.
func checkZeroCostSupport(desc *finfocusv1.ResourceDescriptor) (bool, string) {
	if desc == nil || !acceptedAzureProvider(desc.GetProvider()) {
		return false, ""
	}
	entry, ok := lookupZeroCost(desc.GetResourceType())
	if !ok {
		return false, ""
	}
	if err := entry.validate(desc.GetResourceType(), desc.GetTags()); err != nil {
		return true, status.Convert(err).Message()
	}
	return true, ""
}

func quoteZeroCost(resource *finfocusv1.ResourceDescriptor) (monthlyQuote, error) {
	entry, ok := lookupZeroCost(resource.GetResourceType())
	if !ok {
		return monthlyQuote{}, status.Errorf(
			codes.Unimplemented,
			"unsupported resource type: %s",
			resource.GetResourceType(),
		)
	}
	if err := entry.validate(resource.GetResourceType(), resource.GetTags()); err != nil {
		return monthlyQuote{}, err
	}
	return monthlyQuote{
		unitPrice:     0,
		monthly:       0,
		currency:      descriptorCurrency(resource),
		billingDetail: entry.detail,
		region:        descriptorRegion(resource),
		sku:           descriptorSKU(resource),
		resourceType:  resource.GetResourceType(),
		zeroCost:      true,
	}, nil
}
