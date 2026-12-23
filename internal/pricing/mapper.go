package pricing

import (
	"fmt"
	"sort"
	"strings"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

// defaultCurrency is the currency code used when no preference is specified.
const defaultCurrency = "USD"

// managedDisksService is the Azure Retail Prices service name for managed disks.
const managedDisksService = "Managed Disks"

// canonicalResourceTypes maps normalized keys back to their display form.
//
//nolint:gochecknoglobals // Static lookup table; immutable after init.
var canonicalResourceTypes = map[string]string{
	"compute/virtualmachine":      "compute/VirtualMachine",
	"storage/manageddisk":         "storage/ManagedDisk",
	"storage/blobstorage":         "storage/BlobStorage",
	storageAccountResourceSegment: "storage/StorageAccount",
	appServicePlanSegment:         canonicalAppServicePlan,
	functionAppSegment:            canonicalFunctionApp,
	aksResourceSegment:            canonicalKubernetesCluster,
	sqlDatabaseSegment:            canonicalSQLDatabase,
	postgresFlexSegment:           canonicalPostgreSQLFlex,
	mysqlFlexSegment:              canonicalMySQLFlex,
	redisCacheSegment:             canonicalRedisCache,
	managedRedisSegment:           canonicalManagedRedis,
	acrSegment:                    canonicalContainerRegistry,
	aiDeploymentSegment:           canonicalAIDeployment,
	cosmosAccountSegment:          canonicalCosmosAccount,
	loadBalancerSegment:           canonicalLoadBalancer,
	natGatewaySegment:             canonicalNATGateway,
	publicIPSegment:               canonicalPublicIP,
	appGatewaySegment:             canonicalAppGateway,
	firewallSegment:               canonicalFirewall,
	bastionSegment:                canonicalBastion,
	vpnGatewaySegment:             canonicalVPNGateway,
}

// MapDescriptorToQuery translates a finfocus ResourceDescriptor into an
// azureclient PriceQuery suitable for the Azure Retail Prices API.
//
// Validation is performed before mapping:
//   - Provider must be "azure", or "azure-native" from finfocus releases
//     before rshade/finfocus#1645 (case-insensitive)
//   - ResourceType must match a supported type (case-insensitive)
//   - Region must be resolvable (primary field or Tags["region"])
//   - SKU must be resolvable (primary field or Tags["sku"]), except a function
//     app, which may omit it
//
// Storage accounts also match a type that contains the storage/storageAccount
// segment, including a Pulumi form. When Sku and Tags["sku"] are empty, the
// SKU is Tags["tier"] or Tags["access_tier"] plus Tags["redundancy"]. The
// query leaves ArmSkuName empty and sets ProductName to General Block Blob v2.
// There is no ARM SKU to invent.
//
// App Service plans match web/appserviceplan and the Pulumi appservice/plan
// segment. Function apps match web/functionapp and appservice/functionapp.
// Both leave ArmSkuName empty: the short plan SKU is not an armSkuName filter.
// A function app may omit SKU when it is classic Consumption.
//
// AKS clusters match containerservice/kubernetescluster, including the Pulumi
// kubernetesCluster segment. ArmSkuName and ProductName stay empty. The tier
// is not an ARM SKU. Sku, Tags["sku"], or Tags["tier"] satisfies that check.
//
// SQL databases match sql/database, including Pulumi azure:sql/database:Database.
// ArmSkuName and ProductName stay empty. GP_Gen5_2 is not an ARM SKU. Sku,
// Tags["sku"], or tags tier, hardware, and vcores satisfy that check.
//
// Cosmos DB accounts match cosmosdb/account, including Pulumi
// azure:cosmosdb/account:Account. ArmSkuName and ProductName stay empty.
// Throughput is not an ARM SKU. Region is required. Sku may be empty.
//
// Load balancers match network/loadbalancer and the classic lb/loadbalancer
// token. ArmSkuName stays empty. Region is required. Sku may be empty and
// then means Standard. The price query may fall back to Global.
//
// Zero-cost resources (see zerocost.go) have no Retail Prices API query, so
// MapDescriptorToQuery returns ErrUnsupportedResourceType for them; Supports
// and DryRun check checkZeroCostSupport before calling MapDescriptorToQuery.
//
// Returns ErrUnsupportedResourceType for unknown providers or resource types.
// Returns ErrMissingRequiredFields naming all missing fields in a single error.
// MapDescriptorToQuery returns a PriceQuery whose CurrencyCode defaults to USD.
func MapDescriptorToQuery(desc *finfocusv1.ResourceDescriptor) (*azureclient.PriceQuery, error) {
	if desc == nil {
		return nil, fmt.Errorf("%w: descriptor is nil", ErrMissingRequiredFields)
	}

	// Validate provider (case-insensitive). Core copies azure-native from the token prefix.
	if !acceptedAzureProvider(desc.GetProvider()) {
		return nil, fmt.Errorf("unsupported provider: %s: %w", desc.GetProvider(), ErrUnsupportedResourceType)
	}

	// Look up resource type (case-insensitive).
	normalizedType := strings.ToLower(strings.TrimSpace(desc.GetResourceType()))
	mapped, ok := resolveMappedResource(normalizedType, desc.GetTags())
	if !ok {
		return nil, fmt.Errorf("unsupported resource type: %s: %w", desc.GetResourceType(), ErrUnsupportedResourceType)
	}
	if mapped.kind == kindAIDeployment {
		return mapAIDeploymentQuery(desc)
	}

	// Resolve fields with tag fallback.
	region := resolveField(desc.GetRegion(), "region", desc.GetTags())
	sku, err := mappedSKU(mapped, desc)
	if err != nil {
		return nil, err
	}

	// Validate required fields — report all missing in one error.
	var missing []string
	if region == "" {
		missing = append(missing, "region")
	}
	missing = append(missing, missingMappedSKU(mapped, sku, desc)...)
	if len(missing) > 0 {
		return nil, fmt.Errorf("%w: %s", ErrMissingRequiredFields, strings.Join(missing, ", "))
	}

	query := &azureclient.PriceQuery{
		ArmRegionName: region,
		ArmSkuName:    sku,
		ServiceName:   mapped.serviceName,
		CurrencyCode:  defaultCurrency,
	}
	applyMappedQueryShape(query, mapped.kind, sku)
	return query, nil
}

func applyMappedQueryShape(query *azureclient.PriceQuery, kind, sku string) {
	switch kind {
	case kindStorageAccount:
		query.ArmSkuName = ""
		query.ProductName = generalBlockBlobV2Product
	case kindNATGateway:
		query.ArmSkuName = ""
		query.ProductName = natGatewayProductName
	case kindPublicIP:
		query.ArmSkuName = ""
		query.ProductName = publicIPProductName
	case kindAppGateway:
		query.ArmSkuName = ""
		query.ProductName = appGatewayProductForSKU(sku)
	case kindFirewall:
		query.ArmSkuName = ""
		query.ProductName = firewallProductName
	case kindBastion:
		query.ArmSkuName = ""
		query.ProductName = bastionProductName
	case kindVPNGateway:
		query.ArmSkuName = ""
		query.ProductName = vpnGatewayProductName
	case kindRedisCache:
		query.ArmSkuName = ""
		query.ProductName = redisProductForSKU(sku)
	case kindManagedRedis:
		query.ArmSkuName = ""
		query.ProductName = managedRedisProductForSKU(sku)
	case kindContainerRegistry:
		query.ArmSkuName = ""
		query.ProductName = acrProductName
	case kindAppServicePlan, kindFunctionApp, kindAKS, kindSQLDatabase,
		kindPostgreSQLFlex, kindMySQLFlex, kindCosmosDB, kindLoadBalancer:
		query.ArmSkuName = ""
	}
}

type mappedResource struct {
	kind        string
	serviceName string
}

func recognizePricedKind(lower string, tags map[string]string) (string, bool) {
	switch {
	case isPricedVMResourceType(lower):
		return kindVM, true
	case isManagedDiskResourceType(lower):
		return kindDisk, true
	case isBlobStorageResourceType(lower):
		return kindBlob, true
	case isStorageAccountResourceType(lower):
		return kindStorageAccount, true
	case isAppServicePlanResourceType(lower):
		return kindAppServicePlan, true
	case isFunctionAppResourceType(lower) || isNativeFunctionWebApp(lower, tags):
		return kindFunctionApp, true
	case isAKSResourceType(lower):
		return kindAKS, true
	case isSQLDatabaseResourceType(lower):
		return kindSQLDatabase, true
	case isPostgreSQLFlexResourceType(lower):
		return kindPostgreSQLFlex, true
	case isMySQLFlexResourceType(lower):
		return kindMySQLFlex, true
	case isRedisCacheResourceType(lower):
		return kindRedisCache, true
	case isManagedRedisResourceType(lower):
		return kindManagedRedis, true
	case isContainerRegistryResourceType(lower):
		return kindContainerRegistry, true
	case isAIDeploymentResourceType(lower):
		return kindAIDeployment, true
	case isCosmosAccountResourceType(lower):
		return kindCosmosDB, true
	case isLoadBalancerResourceType(lower):
		return kindLoadBalancer, true
	case isNATGatewayResourceType(lower):
		return kindNATGateway, true
	case isPublicIPResourceType(lower):
		return kindPublicIP, true
	case isAppGatewayResourceType(lower):
		return kindAppGateway, true
	case isFirewallResourceType(lower):
		return kindFirewall, true
	case isBastionResourceType(lower):
		return kindBastion, true
	case isVPNGatewayResourceType(lower):
		return kindVPNGateway, true
	default:
		return "", false
	}
}

func serviceNameForKind(kind string) string {
	switch kind {
	case kindVM:
		return defaultServiceName
	case kindDisk:
		return managedDisksService
	case kindBlob, kindStorageAccount:
		return storageServiceName
	case kindAppServicePlan:
		return appServiceName
	case kindFunctionApp:
		return functionsServiceName
	case kindAKS:
		return aksServiceName
	case kindSQLDatabase:
		return sqlServiceName
	case kindPostgreSQLFlex:
		return postgresServiceName
	case kindMySQLFlex:
		return mysqlServiceName
	case kindRedisCache, kindManagedRedis:
		return redisServiceName
	case kindContainerRegistry:
		return acrServiceName
	case kindAIDeployment:
		return aiDeploymentServiceName
	case kindCosmosDB:
		return cosmosServiceName
	case kindLoadBalancer:
		return loadBalancerServiceName
	case kindNATGateway:
		return natGatewayServiceName
	case kindPublicIP:
		return publicIPServiceName
	case kindAppGateway:
		return appGatewayServiceName
	case kindFirewall:
		return firewallServiceName
	case kindBastion:
		return bastionServiceName
	case kindVPNGateway:
		return vpnGatewayServiceName
	default:
		return ""
	}
}

func resolveMappedResource(normalizedType string, tags map[string]string) (mappedResource, bool) {
	kind, ok := recognizePricedKind(normalizedType, tags)
	if !ok {
		return mappedResource{}, false
	}
	return mappedResource{
		kind:        kind,
		serviceName: serviceNameForKind(kind),
	}, true
}

// mappedSKU reads the SKU from the real Pulumi property for the type, so
// Supports and DryRun accept what GetProjectedCost prices.
func mappedSKU(mapped mappedResource, desc *finfocusv1.ResourceDescriptor) (string, error) {
	switch mapped.kind {
	case kindStorageAccount:
		return storageAccountSKU(desc)
	case kindSQLDatabase:
		if _, err := sqlLicenseIncludedValue(desc.GetTags()); err != nil {
			return "", err
		}
		return sqlDatabaseSKU(desc)
	case kindPostgreSQLFlex, kindMySQLFlex:
		spec, err := resolveFlexServerSpec(desc)
		if err != nil {
			return "", err
		}
		return spec.size, nil
	case kindRedisCache:
		spec, err := resolveRedisCacheSpec(desc)
		if err != nil {
			return "", err
		}
		return spec.fullSKU, nil
	case kindManagedRedis:
		spec, err := resolveManagedRedisSpec(desc)
		if err != nil {
			return "", err
		}
		return spec.fullSKU, nil
	case kindContainerRegistry:
		spec, err := resolveContainerRegistrySpec(desc)
		if err != nil {
			return "", err
		}
		return spec.tier, nil
	case kindAKS:
		return mappedAKSTier(desc)
	case kindAppServicePlan:
		if err := validateAppServicePlanInput(desc); err != nil {
			return "", err
		}
		return appServicePlanSKU(desc), nil
	case kindDisk:
		return diskSKU(desc), nil
	case kindVM:
		return vmSKU(desc), nil
	case kindNATGateway, kindPublicIP, kindAppGateway, kindFirewall, kindBastion, kindVPNGateway:
		return mappedNetworkSKU(mapped.kind, desc)
	default:
		return resolveField(desc.GetSku(), "sku", desc.GetTags()), nil
	}
}

func mappedNetworkSKU(kind string, desc *finfocusv1.ResourceDescriptor) (string, error) {
	switch kind {
	case kindNATGateway:
		return validateNATGatewayInput(desc)
	case kindPublicIP:
		spec, err := resolvePublicIPSpec(desc)
		if err != nil {
			return "", err
		}
		return spec.retailSKU, nil
	case kindAppGateway:
		spec, err := resolveAppGatewaySpec(desc)
		if err != nil {
			return "", err
		}
		return spec.sku, nil
	case kindFirewall:
		spec, err := resolveFirewallSpec(desc)
		if err != nil {
			return "", err
		}
		return spec.retailSKU, nil
	case kindBastion:
		spec, err := resolveBastionSpec(desc)
		if err != nil {
			return "", err
		}
		return spec.sku, nil
	case kindVPNGateway:
		spec, err := resolveVPNGatewaySpec(desc)
		if err != nil {
			return "", err
		}
		return spec.sku, nil
	default:
		return "", nil
	}
}

// mappedAKSTier returns the tier when aksControlPlane accepts it,
// defaulting an omitted tier to Free while rejecting an unknown placeholder,
// Base without a tier, or Automatic.
func mappedAKSTier(desc *finfocusv1.ResourceDescriptor) (string, error) {
	if aksTier(desc) == "" && aksTierUnknown(desc) {
		return "", nil
	}
	_, label, _, err := aksControlPlane(desc)
	if err != nil {
		return "", err
	}
	return label, nil
}

func missingMappedSKU(mapped mappedResource, sku string, desc *finfocusv1.ResourceDescriptor) []string {
	if sku != "" {
		return nil
	}
	tags := desc.GetTags()
	switch mapped.kind {
	case kindFunctionApp, kindCosmosDB, kindLoadBalancer, kindNATGateway, kindPublicIP:
		return nil
	case kindSQLDatabase:
		return sqlIdentityMissing(tags)
	case kindRedisCache:
		spec, err := resolveRedisCacheSpec(desc)
		if err != nil {
			return []string{tagSKU}
		}
		return missingRedisCacheFields(missingFieldRegion, spec)
	case kindAKS:
		return []string{aksTierTag}
	case kindFirewall:
		return []string{firewallFieldTier}
	default:
		return []string{tagSKU}
	}
}

// SupportedResourceTypes returns the list of supported canonical resource type
// identifiers (priced types mapped to Azure services plus zero-cost types),
// sorted alphabetically.
func SupportedResourceTypes() []string {
	types := make([]string, 0, len(canonicalResourceTypes)+len(zeroCostResources))
	for _, canonical := range canonicalResourceTypes {
		types = append(types, canonical)
	}
	for _, entry := range zeroCostResources {
		types = append(types, entry.canonical)
	}
	sort.Strings(types)
	return types
}

// resolveField returns the primary value if non-empty, otherwise falls back
// to the tag value identified by tagKey. Returns empty string if neither is
// available.
func resolveField(primary, tagKey string, tags map[string]string) string {
	if primary != "" {
		return primary
	}
	if tags != nil {
		return tags[tagKey]
	}
	return ""
}
