package pricing

import (
	"context"
	"fmt"
	"strings"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const (
	kindPublicIP = "publicip"

	publicIPServiceName  = "Virtual Network"
	publicIPProductName  = "IP Addresses"
	publicIPSegment      = "network/publicipaddress"
	canonicalPublicIP    = "network/PublicIPAddress"
	classicPublicIPLower = "azure:network/publicip:publicip"
	nativePublicIPLower  = "azure-native:network:publicipaddress"

	publicIPSKUStandard   = "Standard"
	publicIPSKUBasic      = "Basic"
	publicIPSKUStandardV2 = "StandardV2"
	publicIPSKUGlobal     = "Global"

	publicIPTierRegional = "Regional"
	publicIPTierGlobal   = "Global"

	publicIPMethodStatic  = "Static"
	publicIPMethodDynamic = "Dynamic"

	publicIPVersionIPv4 = "IPv4"
	publicIPVersionIPv6 = "IPv6"

	publicIPMeterStandardStatic = "Standard IPv4 Static Public IP"
	publicIPMeterGlobalStatic   = "Global IPv4 Static Public IP"
	publicIPMeterBasicStatic    = "Basic IPv4 Static Public IP"
	publicIPMeterBasicDynamic   = "Basic IPv4 Dynamic Public IP"

	publicIPComponent = "public_ip"
)

type publicIPSpec struct {
	sku              string
	skuAssumed       bool
	tier             string
	allocationMethod string
	retailSKU        string
	meterName        string
}

func (c *Calculator) quotePublicIP(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID string,
) (monthlyQuote, error) {
	region := descriptorRegion(resource)
	if region == "" {
		return monthlyQuote{}, missingFieldsError([]string{missingFieldRegion})
	}
	spec, err := resolvePublicIPSpec(resource)
	if err != nil {
		return monthlyQuote{}, err
	}
	page, priceRegion, err := c.publicIPPage(ctx, region, descriptorCurrency(resource), spec, taskID)
	if err != nil {
		return monthlyQuote{}, err
	}
	return publicIPQuote(resource, region, priceRegion, spec, page)
}

func resolvePublicIPSpec(resource *finfocusv1.ResourceDescriptor) (publicIPSpec, error) {
	tags := resource.GetTags()
	if err := validatePublicIPVersion(tags); err != nil {
		return publicIPSpec{}, err
	}
	tier, rawTier, err := parsePublicIPTier(tags)
	if err != nil {
		return publicIPSpec{}, err
	}
	sku, assumed, err := parsePublicIPSKU(resource, rawTier)
	if err != nil {
		return publicIPSpec{}, err
	}
	if sku == publicIPSKUBasic && tier == publicIPTierGlobal {
		return publicIPSpec{}, status.Error(codes.InvalidArgument, "Basic public IP does not support Global tier")
	}
	method, err := parsePublicIPAllocationMethod(tags, sku)
	if err != nil {
		return publicIPSpec{}, err
	}
	retailSKU, meterName := publicIPMeter(sku, tier, method)
	return publicIPSpec{
		sku:              sku,
		skuAssumed:       assumed,
		tier:             tier,
		allocationMethod: method,
		retailSKU:        retailSKU,
		meterName:        meterName,
	}, nil
}

func validatePublicIPVersion(tags map[string]string) error {
	raw := pulumiTag(tags, "publicIPAddressVersion", "ipVersion")
	if raw == "" || strings.EqualFold(raw, publicIPVersionIPv4) {
		return nil
	}
	if strings.EqualFold(raw, publicIPVersionIPv6) {
		return status.Errorf(codes.InvalidArgument, "public IP ipVersion %q has no published meter", raw)
	}
	return status.Errorf(codes.InvalidArgument, "unsupported public IP ipVersion %q; IPv4 is supported", raw)
}

func parsePublicIPTier(tags map[string]string) (string, string, error) {
	raw := pulumiTag(tags, "sku.tier", "skuTier")
	if raw == "" || strings.EqualFold(raw, publicIPTierRegional) {
		return publicIPTierRegional, raw, nil
	}
	if strings.EqualFold(raw, publicIPTierGlobal) {
		return publicIPTierGlobal, raw, nil
	}
	return "", "", status.Errorf(
		codes.InvalidArgument,
		"unsupported public IP sku tier %q; Regional and Global are supported",
		raw,
	)
}

func parsePublicIPSKU(resource *finfocusv1.ResourceDescriptor, rawTier string) (string, bool, error) {
	raw := publicIPRawSKU(resource, rawTier)
	switch {
	case raw == "":
		return publicIPSKUStandard, true, nil
	case strings.EqualFold(raw, publicIPSKUStandard):
		return publicIPSKUStandard, false, nil
	case strings.EqualFold(raw, publicIPSKUBasic):
		return publicIPSKUBasic, false, nil
	case strings.EqualFold(raw, publicIPSKUStandardV2):
		return "", false, status.Errorf(codes.InvalidArgument, "public IP sku %q has no published meter", raw)
	default:
		return "", false, status.Errorf(
			codes.InvalidArgument,
			"unsupported public IP sku %q; Standard and Basic are the priced skus",
			raw,
		)
	}
}

func publicIPRawSKU(resource *finfocusv1.ResourceDescriptor, rawTier string) string {
	tags := resource.GetTags()
	raw := declaredSKU(resource, "sku.name")
	// Native attributes {"sku": {"tier": ...}} with no name collapse the one-field
	// object to tags["sku"] == tags["sku.tier"], so treat that value as the tier only.
	if raw != "" &&
		rawTier != "" &&
		pulumiTag(tags, "sku.name") == "" &&
		strings.EqualFold(raw, rawTier) &&
		strings.EqualFold(pulumiTag(tags, "sku.tier"), rawTier) &&
		strings.EqualFold(pulumiTag(tags, tagSKU), rawTier) {
		return ""
	}
	return raw
}

func parsePublicIPAllocationMethod(tags map[string]string, sku string) (string, error) {
	raw := pulumiTag(tags, "publicIPAllocationMethod", "allocationMethod")
	if raw == "" {
		if sku == publicIPSKUBasic {
			return publicIPMethodDynamic, nil
		}
		return publicIPMethodStatic, nil
	}
	if strings.EqualFold(raw, publicIPMethodStatic) {
		return publicIPMethodStatic, nil
	}
	if strings.EqualFold(raw, publicIPMethodDynamic) {
		if sku == publicIPSKUStandard {
			return "", status.Error(
				codes.InvalidArgument,
				"Standard public IP requires Static allocation method, not Dynamic",
			)
		}
		return publicIPMethodDynamic, nil
	}
	return "", status.Errorf(
		codes.InvalidArgument,
		"unsupported public IP allocation method %q; Static and Dynamic are supported",
		raw,
	)
}

func publicIPMeter(sku, tier, method string) (string, string) {
	if sku == publicIPSKUBasic {
		if method == publicIPMethodStatic {
			return publicIPSKUBasic, publicIPMeterBasicStatic
		}
		return publicIPSKUBasic, publicIPMeterBasicDynamic
	}
	if tier == publicIPTierGlobal {
		return publicIPSKUGlobal, publicIPMeterGlobalStatic
	}
	return publicIPSKUStandard, publicIPMeterStandardStatic
}

func (c *Calculator) publicIPPage(
	ctx context.Context,
	region, currency string,
	spec publicIPSpec,
	taskID string,
) (azureclient.CachedResult, string, error) {
	return c.fetchRegionalOrGlobal(
		ctx,
		region,
		func(priceRegion string) azureclient.PriceQuery {
			return azureclient.PriceQuery{
				ArmRegionName: priceRegion,
				ServiceName:   publicIPServiceName,
				ProductName:   publicIPProductName,
				CurrencyCode:  currency,
			}
		},
		func(items []azureclient.PriceItem) bool {
			_, err := selectPublicIPMeter(items, spec)
			return pageHasMeterOrConflict(err)
		},
		taskID,
	)
}

func selectPublicIPMeter(items []azureclient.PriceItem, spec publicIPSpec) (azureclient.PriceItem, error) {
	return selectExactMeter(items, exactMeterSpec{
		service:     publicIPServiceName,
		product:     publicIPProductName,
		sku:         spec.retailSKU,
		exactSKU:    true,
		meter:       spec.meterName,
		unit:        appServiceUnitHour,
		notFoundFor: "public IP",
	})
}

func publicIPQuote(
	resource *finfocusv1.ResourceDescriptor,
	region, priceRegion string,
	spec publicIPSpec,
	page azureclient.CachedResult,
) (monthlyQuote, error) {
	item, err := selectPublicIPMeter(page.Items, spec)
	if err != nil {
		return monthlyQuote{}, loadBalancerStatus(err)
	}
	monthly := item.RetailPrice * pluginsdk.HoursPerMonth
	components := map[string]float64{publicIPComponent: monthly}
	quote := meterQuote(
		resource,
		spec.retailSKU,
		itemCurrency(item),
		publicIPDetail(region, priceRegion, spec),
		monthly,
		page.ExpiresAt,
		components,
	)
	quote.unitPrice = item.RetailPrice
	quote.meters = []quoteMeter{{
		key:   publicIPComponent,
		price: item.RetailPrice,
		unit:  item.UnitOfMeasure,
	}}
	return quote, nil
}

func publicIPDetail(region, priceRegion string, spec publicIPSpec) string {
	var parts []string
	if spec.skuAssumed {
		parts = append(parts, "sku not set, assumed Standard")
	}
	parts = append(parts, spec.tier, publicIPVersionIPv4+" "+spec.allocationMethod)
	return fmt.Sprintf(
		"Public IP %s (%s) in %s. DDoS protection and data transfer are not included.",
		spec.sku,
		strings.Join(parts, ", "),
		formatPriceLocation(region, priceRegion),
	)
}

func isPublicIPResourceType(lower string) bool {
	switch lower {
	case publicIPSegment, classicPublicIPLower, nativePublicIPLower:
		return true
	default:
		return false
	}
}
