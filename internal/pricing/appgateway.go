package pricing

import (
	"context"
	"fmt"
	"strings"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	kindAppGateway = "appgateway"

	appGatewayServiceName  = "Application Gateway"
	appGatewaySegment      = "network/applicationgateway"
	canonicalAppGateway    = "network/ApplicationGateway"
	classicAppGatewayLower = "azure:network/applicationgateway:applicationgateway"
	nativeAppGatewayLower  = "azure-native:network:applicationgateway"

	appGatewaySKUStandardV2 = "Standard_v2"
	appGatewaySKUWAFV2      = "WAF_v2"
	appGatewaySKUBasic      = "Basic"

	appGatewayProductStandardV2 = "Application Gateway Standard v2"
	appGatewayProductWAFV2      = "Application Gateway WAF v2"
	appGatewayProductBasicV2    = "Application Gateway Basic v2"

	appGatewayRetailSKUStandard = "Standard"
	appGatewayRetailSKUBasic    = "Basic"

	appGatewayMeterStandardFixed    = "Standard Fixed Cost"
	appGatewayMeterStandardCapacity = "Standard Capacity Units"
	appGatewayMeterBasicFixed       = "Basic Fixed Cost"
	appGatewayMeterBasicCapacity    = "Basic Capacity Units"

	appGatewayComponentFixed    = "fixed"
	appGatewayComponentCapacity = "capacity_units"

	appGatewayTagMinCapacity = "autoscaleConfiguration.minCapacity"

	appGatewayCapacityUnitsPerInstance = 10
	appGatewayMaxInstances             = 125
)

type appGatewaySpec struct {
	sku           string
	product       string
	retailSKU     string
	fixedMeter    string
	capacityMeter string
	instances     int
	instancesSet  bool
}

func (c *Calculator) quoteAppGateway(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID string,
) (monthlyQuote, error) {
	spec, err := resolveAppGatewaySpec(resource)
	if err != nil {
		return monthlyQuote{}, err
	}
	region := descriptorRegion(resource)
	if reqErr := requireRegionAndField(region, spec.sku, tagSKU); reqErr != nil {
		return monthlyQuote{}, reqErr
	}
	primary := appGatewayMeterSpec(spec, spec.fixedMeter)
	page, priceRegion, err := c.fetchNetworkProductPage(
		ctx,
		region,
		descriptorCurrency(resource),
		appGatewayServiceName,
		spec.product,
		primary,
		taskID,
	)
	if err != nil {
		return monthlyQuote{}, err
	}
	var addon *networkAddonSpec
	if spec.instancesSet && spec.instances > 0 {
		addon = &networkAddonSpec{
			component:  appGatewayComponentCapacity,
			meter:      appGatewayMeterSpec(spec, spec.capacityMeter),
			multiplier: float64(spec.instances*appGatewayCapacityUnitsPerInstance) * pluginsdk.HoursPerMonth,
		}
	}
	return buildNetworkHourlyQuote(resource, page, networkHourlyQuoteSpec{
		serviceLabel:     appGatewayServiceName,
		skuLabel:         spec.sku,
		primaryComponent: appGatewayComponentFixed,
		primaryMeter:     primary,
		addon:            addon,
		detail:           appGatewayDetail(region, priceRegion, spec),
	})
}

func resolveAppGatewaySpec(resource *finfocusv1.ResourceDescriptor) (appGatewaySpec, error) {
	instances, instancesSet, err := parseAppGatewayInstances(resource.GetTags())
	if err != nil {
		return appGatewaySpec{}, err
	}
	raw := appGatewayRawSKU(resource)
	if raw == "" {
		return appGatewaySpec{instances: instances, instancesSet: instancesSet}, nil
	}
	spec, err := parseAppGatewaySKU(raw)
	if err != nil {
		return appGatewaySpec{}, err
	}
	spec.instances = instances
	spec.instancesSet = instancesSet
	return spec, nil
}

func appGatewayRawSKU(resource *finfocusv1.ResourceDescriptor) string {
	tags := resource.GetTags()
	raw := declaredSKU(resource, "sku.name", "sku.tier")
	capVal := pulumiTag(tags, skuCapacityTag)
	// Native attributes {"sku": {"capacity": N}} with no name or tier collapse the
	// one-field object to tags["sku"] == tags["sku.capacity"], so treat SKU as unset.
	if raw != "" &&
		capVal != "" &&
		pulumiTag(tags, "sku.name") == "" &&
		pulumiTag(tags, "sku.tier") == "" &&
		strings.EqualFold(raw, capVal) &&
		strings.EqualFold(pulumiTag(tags, tagSKU), capVal) {
		return ""
	}
	return raw
}

func parseAppGatewaySKU(raw string) (appGatewaySpec, error) {
	switch strings.ToLower(raw) {
	case strings.ToLower(appGatewaySKUStandardV2):
		return appGatewaySpec{
			sku:           appGatewaySKUStandardV2,
			product:       appGatewayProductStandardV2,
			retailSKU:     appGatewayRetailSKUStandard,
			fixedMeter:    appGatewayMeterStandardFixed,
			capacityMeter: appGatewayMeterStandardCapacity,
		}, nil
	case strings.ToLower(appGatewaySKUWAFV2):
		return appGatewaySpec{
			sku:           appGatewaySKUWAFV2,
			product:       appGatewayProductWAFV2,
			retailSKU:     appGatewayRetailSKUStandard,
			fixedMeter:    appGatewayMeterStandardFixed,
			capacityMeter: appGatewayMeterStandardCapacity,
		}, nil
	case strings.ToLower(appGatewaySKUBasic):
		return appGatewaySpec{
			sku:           appGatewaySKUBasic,
			product:       appGatewayProductBasicV2,
			retailSKU:     appGatewayRetailSKUBasic,
			fixedMeter:    appGatewayMeterBasicFixed,
			capacityMeter: appGatewayMeterBasicCapacity,
		}, nil
	case "standard_small", "standard_medium", "standard_large",
		"waf_medium", "waf_large", aksTierStandard, "waf":
		return appGatewaySpec{}, status.Errorf(
			codes.InvalidArgument,
			"Application Gateway sku %q is a retired v1 SKU and is not priced; "+
				"accepted SKUs are Standard_v2, WAF_v2, Basic",
			raw,
		)
	default:
		return appGatewaySpec{}, status.Errorf(
			codes.InvalidArgument,
			"unsupported Application Gateway sku %q; accepted SKUs are Standard_v2, WAF_v2, Basic",
			raw,
		)
	}
}

func appGatewayProductForSKU(sku string) string {
	switch sku {
	case appGatewaySKUWAFV2:
		return appGatewayProductWAFV2
	case appGatewaySKUBasic:
		return appGatewayProductBasicV2
	default:
		return appGatewayProductStandardV2
	}
}

func parseAppGatewayInstances(tags map[string]string) (int, bool, error) {
	if raw := pulumiTag(tags, appGatewayTagMinCapacity); raw != "" {
		count, err := parseBoundedInt(appGatewayTagMinCapacity, raw, appGatewayMaxInstances)
		if err != nil {
			return 0, false, err
		}
		return count, true, nil
	}
	if raw := pulumiTag(tags, skuCapacityTag); raw != "" {
		count, err := parseBoundedInt(skuCapacityTag, raw, appGatewayMaxInstances)
		if err != nil {
			return 0, false, err
		}
		return count, true, nil
	}
	return 0, false, nil
}

func appGatewayMeterSpec(spec appGatewaySpec, meter string) exactMeterSpec {
	return exactMeterSpec{
		service:     appGatewayServiceName,
		product:     spec.product,
		sku:         spec.retailSKU,
		exactSKU:    true,
		meter:       meter,
		unit:        cosmosUnitPerHour,
		notFoundFor: appGatewayServiceName,
	}
}

func appGatewayDetail(region, priceRegion string, spec appGatewaySpec) string {
	var capacityNote string
	switch {
	case !spec.instancesSet:
		capacityNote = "Fixed cost only (capacity units were not provided)"
	case spec.instances == 0:
		capacityNote = "0 reserved instances (fixed cost only)"
	default:
		units := spec.instances * appGatewayCapacityUnitsPerInstance
		capacityNote = fmt.Sprintf("%d instances (%d reserved capacity units)", spec.instances, units)
	}
	return fmt.Sprintf(
		"Application Gateway %s in %s. %s. Capacity units used above the reserved ones are not included.",
		spec.sku,
		formatPriceLocation(region, priceRegion),
		capacityNote,
	)
}

func isAppGatewayResourceType(lower string) bool {
	switch lower {
	case appGatewaySegment, classicAppGatewayLower, nativeAppGatewayLower:
		return true
	default:
		return false
	}
}
