package pricing

import (
	"context"
	"fmt"
	"strings"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	kindFirewall = "firewall"

	firewallServiceName  = "Azure Firewall"
	firewallProductName  = "Azure Firewall"
	firewallSegment      = "network/azurefirewall"
	canonicalFirewall    = "network/AzureFirewall"
	classicFirewallLower = "azure:network/firewall:firewall"
	nativeFirewallLower  = "azure-native:network:azurefirewall"

	firewallFieldTier = "tier"

	firewallTierBasic    = "Basic"
	firewallTierStandard = "Standard"
	firewallTierPremium  = "Premium"

	firewallPlacementVNet = "AZFW_VNet"
	firewallPlacementHub  = "AZFW_Hub"

	firewallSKUHubBasic    = "Basic Secured Virtual Hub"
	firewallSKUHubStandard = "Standard Secure Virtual Hub"
	firewallSKUHubPremium  = "Premium Secured Virtual Hub"

	firewallComponentDeployment = "deployment"
	firewallComponentData       = "data_processed"
	firewallDataOmittedNote     = "data processed omitted"
)

type firewallSpec struct {
	tier        string
	placement   string
	assumedVNet bool
	retailSKU   string
	deployMeter string
	dataMeter   string
	dataGB      float64
	dataSet     bool
}

func (c *Calculator) quoteFirewall(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID string,
) (monthlyQuote, error) {
	spec, err := resolveFirewallSpec(resource)
	if err != nil {
		return monthlyQuote{}, err
	}
	region := descriptorRegion(resource)
	if reqErr := requireRegionAndField(region, spec.tier, firewallFieldTier); reqErr != nil {
		return monthlyQuote{}, reqErr
	}
	primary := firewallMeterSpec(spec, spec.deployMeter, appServiceUnitHour)
	page, priceRegion, err := c.fetchNetworkProductPage(
		ctx,
		region,
		descriptorCurrency(resource),
		firewallServiceName,
		firewallProductName,
		primary,
		taskID,
	)
	if err != nil {
		return monthlyQuote{}, err
	}
	var addon *networkAddonSpec
	if spec.dataSet && spec.dataGB > 0 {
		addon = &networkAddonSpec{
			component:  firewallComponentData,
			meter:      firewallMeterSpec(spec, spec.dataMeter, loadBalancerUnitData),
			multiplier: spec.dataGB,
		}
	}
	return buildNetworkHourlyQuote(resource, page, networkHourlyQuoteSpec{
		serviceLabel:     firewallServiceName,
		skuLabel:         spec.retailSKU,
		primaryComponent: firewallComponentDeployment,
		primaryMeter:     primary,
		addon:            addon,
		detail:           firewallDetail(region, priceRegion, spec),
	})
}

func resolveFirewallSpec(resource *finfocusv1.ResourceDescriptor) (firewallSpec, error) {
	tags := resource.GetTags()
	dataGB, dataSet, err := parseDataProcessedGB(tags)
	if err != nil {
		return firewallSpec{}, err
	}
	explicitTier := pulumiTag(tags, "skuTier", "sku.tier", firewallFieldTier)
	explicitPlacement := pulumiTag(tags, "skuName", "sku.name")
	genericSKU := declaredSKU(resource)

	placement, err := resolveFirewallPlacement(explicitPlacement, genericSKU)
	if err != nil {
		return firewallSpec{}, err
	}
	tier, err := resolveFirewallTier(explicitTier, explicitPlacement, genericSKU)
	if err != nil {
		return firewallSpec{}, err
	}
	if tier == "" {
		return firewallSpec{placement: placement, dataGB: dataGB, dataSet: dataSet}, nil
	}
	retailSKU := firewallRetailSKU(tier, placement)
	_, genericPlacement := normalizeFirewallPlacement(genericSKU)
	return firewallSpec{
		tier:        tier,
		placement:   placement,
		assumedVNet: explicitPlacement == "" && !genericPlacement,
		retailSKU:   retailSKU,
		deployMeter: retailSKU + " Deployment",
		dataMeter:   retailSKU + " Data Processed",
		dataGB:      dataGB,
		dataSet:     dataSet,
	}, nil
}

func resolveFirewallPlacement(explicitPlacement, genericSKU string) (string, error) {
	if explicitPlacement != "" {
		if placement, ok := normalizeFirewallPlacement(explicitPlacement); ok {
			return placement, nil
		}
		return "", status.Errorf(
			codes.InvalidArgument,
			"unsupported Azure Firewall sku name %q; accepted values are AZFW_VNet, AZFW_Hub",
			explicitPlacement,
		)
	}
	if placement, ok := normalizeFirewallPlacement(genericSKU); ok {
		return placement, nil
	}
	return firewallPlacementVNet, nil
}

func resolveFirewallTier(explicitTier, explicitPlacement, genericSKU string) (string, error) {
	if explicitTier != "" {
		return validateExplicitFirewallTier(explicitTier, explicitPlacement, genericSKU)
	}
	if genericSKU == "" {
		return "", nil
	}
	if tier, ok := normalizeFirewallTier(genericSKU); ok {
		return tier, nil
	}
	if _, ok := normalizeFirewallPlacement(genericSKU); ok {
		return "", nil
	}
	return "", status.Errorf(
		codes.InvalidArgument,
		"unsupported Azure Firewall tier %q; accepted tiers are Basic, Standard, Premium",
		genericSKU,
	)
}

func validateExplicitFirewallTier(explicitTier, explicitPlacement, genericSKU string) (string, error) {
	tier, ok := normalizeFirewallTier(explicitTier)
	if !ok {
		return "", status.Errorf(
			codes.InvalidArgument,
			"unsupported Azure Firewall tier %q; accepted tiers are Basic, Standard, Premium",
			explicitTier,
		)
	}
	if explicitPlacement != "" || genericSKU == "" {
		return tier, nil
	}
	if _, isTier := normalizeFirewallTier(genericSKU); isTier {
		return tier, nil
	}
	if _, isPlacement := normalizeFirewallPlacement(genericSKU); isPlacement {
		return tier, nil
	}
	return "", status.Errorf(
		codes.InvalidArgument,
		"unsupported Azure Firewall sku %q; accepted placements are AZFW_VNet, AZFW_Hub",
		genericSKU,
	)
}

func normalizeFirewallTier(raw string) (string, bool) {
	switch strings.ToLower(raw) {
	case strings.ToLower(firewallTierBasic):
		return firewallTierBasic, true
	case strings.ToLower(firewallTierStandard):
		return firewallTierStandard, true
	case strings.ToLower(firewallTierPremium):
		return firewallTierPremium, true
	default:
		return "", false
	}
}

func normalizeFirewallPlacement(raw string) (string, bool) {
	switch strings.ToLower(raw) {
	case strings.ToLower(firewallPlacementVNet):
		return firewallPlacementVNet, true
	case strings.ToLower(firewallPlacementHub):
		return firewallPlacementHub, true
	default:
		return "", false
	}
}

func firewallRetailSKU(tier, placement string) string {
	if placement != firewallPlacementHub {
		return tier
	}
	switch tier {
	case firewallTierBasic:
		return firewallSKUHubBasic
	case firewallTierStandard:
		return firewallSKUHubStandard
	default:
		return firewallSKUHubPremium
	}
}

func firewallMeterSpec(spec firewallSpec, meter, unit string) exactMeterSpec {
	return exactMeterSpec{
		service:     firewallServiceName,
		product:     firewallProductName,
		sku:         spec.retailSKU,
		exactSKU:    true,
		meter:       meter,
		unit:        unit,
		notFoundFor: firewallServiceName,
	}
}

func firewallDetail(region, priceRegion string, spec firewallSpec) string {
	dataNote := firewallDataOmittedNote
	if spec.dataSet {
		dataNote = fmt.Sprintf("%g GB data processed", spec.dataGB)
	}
	placementNote := ""
	if spec.assumedVNet {
		placementNote = " (sku name not set, assumed " + firewallPlacementVNet + ")"
	}
	return fmt.Sprintf(
		"Azure Firewall %s%s in %s. %s. Capacity units are billed only when prescaling is turned on and are not included.",
		spec.retailSKU,
		placementNote,
		formatPriceLocation(region, priceRegion),
		dataNote,
	)
}

func isFirewallResourceType(lower string) bool {
	switch lower {
	case firewallSegment, classicFirewallLower, nativeFirewallLower:
		return true
	default:
		return false
	}
}
