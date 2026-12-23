package pricing

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	kindBastion = "bastion"

	bastionServiceName  = "Azure Bastion"
	bastionProductName  = "Azure Bastion"
	bastionSegment      = "network/bastionhost"
	canonicalBastion    = "network/BastionHost"
	classicBastionLower = "azure:compute/bastionhost:bastionhost"
	nativeBastionLower  = "azure-native:network:bastionhost"

	bastionSKUDeveloper = "Developer"
	bastionSKUBasic     = "Basic"
	bastionSKUStandard  = "Standard"
	bastionSKUPremium   = "Premium"

	bastionMeterBasicGateway        = "Basic Gateway"
	bastionMeterStandardGateway     = "Standard Gateway"
	bastionMeterStandardAdditional  = "Standard Additional Gateway"
	bastionMeterPremiumGateway      = "Premium Gateway"
	bastionMeterPremiumAdditional   = "Premium Additional Gateway"
	bastionComponentGateway         = "gateway"
	bastionComponentAdditionalUnits = "additional_scale_units"

	bastionTagScaleUnits      = "scaleUnits"
	bastionIncludedScaleUnits = 2
	bastionMaxScaleUnits      = 50
)

type bastionSpec struct {
	sku             string
	skuAssumed      bool
	gatewayMeter    string
	additionalMeter string
	scaleUnits      int
}

func (c *Calculator) quoteBastion(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID string,
) (monthlyQuote, error) {
	spec, err := resolveBastionSpec(resource)
	if err != nil {
		return monthlyQuote{}, err
	}
	region := descriptorRegion(resource)
	if reqErr := requireRegionAndField(region, spec.sku, tagSKU); reqErr != nil {
		return monthlyQuote{}, reqErr
	}
	if spec.sku == bastionSKUDeveloper {
		return bastionDeveloperQuote(resource, region), nil
	}
	primary := bastionMeterSpec(spec.sku, spec.gatewayMeter)
	page, priceRegion, err := c.fetchNetworkProductPage(
		ctx,
		region,
		descriptorCurrency(resource),
		bastionServiceName,
		bastionProductName,
		primary,
		taskID,
	)
	if err != nil {
		return monthlyQuote{}, err
	}
	var addon *networkAddonSpec
	if spec.scaleUnits > bastionIncludedScaleUnits {
		addon = &networkAddonSpec{
			component:  bastionComponentAdditionalUnits,
			meter:      bastionMeterSpec(spec.sku, spec.additionalMeter),
			multiplier: float64(spec.scaleUnits-bastionIncludedScaleUnits) * pluginsdk.HoursPerMonth,
		}
	}
	return buildNetworkHourlyQuote(resource, page, networkHourlyQuoteSpec{
		serviceLabel:     bastionServiceName,
		skuLabel:         spec.sku,
		primaryComponent: bastionComponentGateway,
		primaryMeter:     primary,
		addon:            addon,
		detail:           bastionDetail(region, priceRegion, spec),
	})
}

func resolveBastionSpec(resource *finfocusv1.ResourceDescriptor) (bastionSpec, error) {
	scaleUnits, err := parseBastionScaleUnits(resource.GetTags())
	if err != nil {
		return bastionSpec{}, err
	}
	raw := declaredSKU(resource, "sku.name")
	assumed := false
	if raw == "" {
		if strings.EqualFold(strings.TrimSpace(resource.GetResourceType()), nativeBastionLower) {
			return bastionSpec{scaleUnits: scaleUnits}, nil
		}
		raw = bastionSKUBasic
		assumed = true
	}
	spec, err := parseBastionSKU(raw)
	if err != nil {
		return bastionSpec{}, err
	}
	if (spec.sku == bastionSKUBasic || spec.sku == bastionSKUDeveloper) &&
		scaleUnits > bastionIncludedScaleUnits {
		return bastionSpec{}, status.Errorf(
			codes.InvalidArgument,
			"%s Azure Bastion supports only %d scale units, not %d",
			spec.sku,
			bastionIncludedScaleUnits,
			scaleUnits,
		)
	}
	spec.skuAssumed = assumed
	spec.scaleUnits = scaleUnits
	return spec, nil
}

func parseBastionSKU(raw string) (bastionSpec, error) {
	switch strings.ToLower(raw) {
	case strings.ToLower(bastionSKUDeveloper):
		return bastionSpec{sku: bastionSKUDeveloper}, nil
	case strings.ToLower(bastionSKUBasic):
		return bastionSpec{
			sku:          bastionSKUBasic,
			gatewayMeter: bastionMeterBasicGateway,
		}, nil
	case strings.ToLower(bastionSKUStandard):
		return bastionSpec{
			sku:             bastionSKUStandard,
			gatewayMeter:    bastionMeterStandardGateway,
			additionalMeter: bastionMeterStandardAdditional,
		}, nil
	case strings.ToLower(bastionSKUPremium):
		return bastionSpec{
			sku:             bastionSKUPremium,
			gatewayMeter:    bastionMeterPremiumGateway,
			additionalMeter: bastionMeterPremiumAdditional,
		}, nil
	default:
		return bastionSpec{}, status.Errorf(
			codes.InvalidArgument,
			"unsupported Azure Bastion sku %q; accepted SKUs are Developer, Basic, Standard, Premium",
			raw,
		)
	}
}

func parseBastionScaleUnits(tags map[string]string) (int, error) {
	raw := pulumiTag(tags, bastionTagScaleUnits, "scale_units")
	if raw == "" {
		return bastionIncludedScaleUnits, nil
	}
	units, err := strconv.Atoi(raw)
	if err != nil || units < bastionIncludedScaleUnits || units > bastionMaxScaleUnits {
		return 0, status.Errorf(
			codes.InvalidArgument,
			"invalid %s %q; must be an integer between %d and %d",
			bastionTagScaleUnits,
			raw,
			bastionIncludedScaleUnits,
			bastionMaxScaleUnits,
		)
	}
	return units, nil
}

func bastionDeveloperQuote(resource *finfocusv1.ResourceDescriptor, region string) monthlyQuote {
	detail := fmt.Sprintf(
		"Azure Bastion Developer in %s. Developer SKU is free on Microsoft's pricing page and has no retail meter; "+
			"data transfer is not included.",
		region,
	)
	return monthlyQuote{
		unitPrice:     0,
		monthly:       0,
		currency:      descriptorCurrency(resource),
		billingDetail: detail,
		components:    map[string]float64{bastionComponentGateway: 0},
		region:        region,
		sku:           bastionSKUDeveloper,
		resourceType:  resource.GetResourceType(),
		meters: []quoteMeter{{
			key:   bastionComponentGateway,
			price: 0,
			unit:  appServiceUnitHour,
		}},
	}
}

func bastionMeterSpec(sku, meter string) exactMeterSpec {
	return exactMeterSpec{
		service:     bastionServiceName,
		product:     bastionProductName,
		sku:         sku,
		exactSKU:    true,
		meter:       meter,
		unit:        appServiceUnitHour,
		notFoundFor: bastionServiceName,
	}
}

func bastionDetail(region, priceRegion string, spec bastionSpec) string {
	var parts []string
	if spec.skuAssumed {
		parts = append(parts, "sku not set, assumed Basic")
	}
	if spec.scaleUnits > bastionIncludedScaleUnits {
		parts = append(parts, fmt.Sprintf(
			"%d scale units (%d additional above the %d included)",
			spec.scaleUnits,
			spec.scaleUnits-bastionIncludedScaleUnits,
			bastionIncludedScaleUnits,
		))
	}
	note := ""
	if len(parts) > 0 {
		note = " (" + strings.Join(parts, ", ") + ")"
	}
	return fmt.Sprintf(
		"Azure Bastion %s%s in %s. Data transfer is not included.",
		spec.sku,
		note,
		formatPriceLocation(region, priceRegion),
	)
}

func isBastionResourceType(lower string) bool {
	switch lower {
	case bastionSegment, classicBastionLower, nativeBastionLower:
		return true
	default:
		return false
	}
}
