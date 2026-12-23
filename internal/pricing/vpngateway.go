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
	kindVPNGateway = "vpngateway"

	vpnGatewayServiceName  = "VPN Gateway"
	vpnGatewayProductName  = "VPN Gateway"
	vpnGatewaySegment      = "network/virtualnetworkgateway"
	canonicalVPNGateway    = "network/VirtualNetworkGateway"
	classicVPNGatewayLower = "azure:network/virtualnetworkgateway:virtualnetworkgateway"
	nativeVPNGatewayLower  = "azure-native:network:virtualnetworkgateway"

	vpnGatewaySKUBasic    = "Basic"
	vpnGatewayMeterBasic  = "Basic Gateway"
	vpnGatewayComponentGW = "gateway"
)

type vpnGatewaySpec struct {
	sku       string
	meterName string
}

func (c *Calculator) quoteVPNGateway(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID string,
) (monthlyQuote, error) {
	spec, err := resolveVPNGatewaySpec(resource)
	if err != nil {
		return monthlyQuote{}, err
	}
	region := descriptorRegion(resource)
	if reqErr := requireRegionAndField(region, spec.sku, tagSKU); reqErr != nil {
		return monthlyQuote{}, reqErr
	}
	primary := vpnGatewayMeterSpec(spec)
	page, priceRegion, err := c.fetchNetworkProductPage(
		ctx,
		region,
		descriptorCurrency(resource),
		vpnGatewayServiceName,
		vpnGatewayProductName,
		primary,
		taskID,
	)
	if err != nil {
		return monthlyQuote{}, err
	}
	return buildNetworkHourlyQuote(resource, page, networkHourlyQuoteSpec{
		serviceLabel:     vpnGatewayServiceName,
		skuLabel:         spec.sku,
		primaryComponent: vpnGatewayComponentGW,
		primaryMeter:     primary,
		detail:           vpnGatewayDetail(region, priceRegion, spec.sku),
	})
}

func resolveVPNGatewaySpec(resource *finfocusv1.ResourceDescriptor) (vpnGatewaySpec, error) {
	if err := validateVPNGatewayType(resource); err != nil {
		return vpnGatewaySpec{}, err
	}
	raw := declaredSKU(resource, "sku.name")
	if raw == "" {
		return vpnGatewaySpec{}, nil
	}
	return parseVPNGatewaySKU(raw)
}

func validateVPNGatewayType(resource *finfocusv1.ResourceDescriptor) error {
	tags := resource.GetTags()
	raw := pulumiTag(tags, "gatewayType")
	if raw == "" {
		// Read generic tag "type" only for VirtualNetworkGateway, and ignore it
		// when legacy GetActualCost passed the resource type token under "type".
		candidate := pulumiTag(tags, "type")
		if candidate != "" && !strings.EqualFold(candidate, strings.TrimSpace(resource.GetResourceType())) {
			raw = candidate
		}
	}
	if raw == "" || strings.EqualFold(raw, "Vpn") {
		return nil
	}
	if strings.EqualFold(raw, "ExpressRoute") || strings.EqualFold(raw, "LocalGateway") {
		return status.Errorf(
			codes.InvalidArgument,
			"virtual network gateway type %q is not priced; only VPN gateways (Vpn) are priced",
			raw,
		)
	}
	return status.Errorf(
		codes.InvalidArgument,
		"unsupported virtual network gateway type %q; only VPN gateways (Vpn) are priced",
		raw,
	)
}

func parseVPNGatewaySKU(raw string) (vpnGatewaySpec, error) {
	switch strings.ToLower(raw) {
	case "basic":
		return vpnGatewaySpec{sku: vpnGatewaySKUBasic, meterName: vpnGatewayMeterBasic}, nil
	case "vpngw1":
		return vpnGatewaySpec{sku: "VpnGw1", meterName: "VpnGw1"}, nil
	case "vpngw2":
		return vpnGatewaySpec{sku: "VpnGw2", meterName: "VpnGw2"}, nil
	case "vpngw3":
		return vpnGatewaySpec{sku: "VpnGw3", meterName: "VpnGw3"}, nil
	case "vpngw4":
		return vpnGatewaySpec{sku: "VpnGw4", meterName: "VpnGw4"}, nil
	case "vpngw5":
		return vpnGatewaySpec{sku: "VpnGw5", meterName: "VpnGw5"}, nil
	case "vpngw1az":
		return vpnGatewaySpec{sku: "VpnGw1AZ", meterName: "VpnGw1AZ"}, nil
	case "vpngw2az":
		return vpnGatewaySpec{sku: "VpnGw2AZ", meterName: "VpnGw2AZ"}, nil
	case "vpngw3az":
		return vpnGatewaySpec{sku: "VpnGw3AZ", meterName: "VpnGw3AZ"}, nil
	case "vpngw4az":
		return vpnGatewaySpec{sku: "VpnGw4AZ", meterName: "VpnGw4AZ"}, nil
	case "vpngw5az":
		return vpnGatewaySpec{sku: "VpnGw5AZ", meterName: "VpnGw5AZ"}, nil
	case "ergw1az", "ergw2az", "ergw3az", "ergwscale", "ultraperformance",
		aksTierStandard, "highperformance":
		return vpnGatewaySpec{}, status.Errorf(
			codes.InvalidArgument,
			"virtual network gateway sku %q is not priced; only VPN gateways are priced "+
				"(accepted SKUs: Basic, VpnGw1-5, VpnGw1AZ-5AZ)",
			raw,
		)
	default:
		return vpnGatewaySpec{}, status.Errorf(
			codes.InvalidArgument,
			"unsupported VPN Gateway sku %q; accepted SKUs are "+
				"Basic, VpnGw1, VpnGw2, VpnGw3, VpnGw4, VpnGw5, VpnGw1AZ, VpnGw2AZ, VpnGw3AZ, VpnGw4AZ, VpnGw5AZ",
			raw,
		)
	}
}

func vpnGatewayMeterSpec(spec vpnGatewaySpec) exactMeterSpec {
	return exactMeterSpec{
		service:     vpnGatewayServiceName,
		product:     vpnGatewayProductName,
		sku:         spec.sku,
		exactSKU:    true,
		meter:       spec.meterName,
		unit:        appServiceUnitHour,
		notFoundFor: vpnGatewayServiceName,
	}
}

func vpnGatewayDetail(region, priceRegion, sku string) string {
	return fmt.Sprintf(
		"VPN Gateway %s in %s. Tunnels above 10, point-to-site connections above 128, "+
			"data transfer, and public IPs are not included.",
		sku,
		formatPriceLocation(region, priceRegion),
	)
}

func isVPNGatewayResourceType(lower string) bool {
	switch lower {
	case vpnGatewaySegment, classicVPNGatewayLower, nativeVPNGatewayLower:
		return true
	default:
		return false
	}
}
