package pricing

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func newAllNetworkCalc(t *testing.T) *Calculator {
	t.Helper()

	rows := appGatewayFixture("eastus")
	rows = append(rows, firewallFixture("eastus")...)
	rows = append(rows, bastionFixture("eastus")...)
	rows = append(rows, vpnGatewayFixture("eastus", true)...)
	rows = append(rows, natGatewayGlobalFixture()...)
	rows = append(rows, publicIPFixture("eastus", false)...)
	return newRegionalGlobalCalc(t, rows, rows, nil)
}

func TestEstimateCost_NetworkUnknownInput_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	const (
		nat      = "azure:network/natGateway:NatGateway"
		publicIP = "azure:network/publicIp:PublicIp"
		appGW    = "azure-native:network:ApplicationGateway"
		firewall = "azure-native:network:AzureFirewall"
		bastion  = "azure:compute/bastionHost:BastionHost"
		vpn      = "azure:network/virtualNetworkGateway:VirtualNetworkGateway"
	)
	unknown := pulumiUnknownValue
	for _, tc := range []struct {
		name         string
		resourceType string
		attributes   map[string]any
		wantField    string
	}{
		{"nat sku", nat, map[string]any{"skuName": unknown}, "skuName"},
		{"nat data", nat, map[string]any{"data_processed_gb": unknown}, "data_processed_gb"},
		{"public ip sku", publicIP, map[string]any{"sku": unknown}, "sku"},
		{"public ip tier", publicIP, map[string]any{"sku": "Standard", "skuTier": unknown}, "skuTier"},
		{"public ip method", publicIP, map[string]any{"sku": "Basic", "allocationMethod": unknown}, "allocationMethod"},
		{"public ip version", publicIP, map[string]any{"ipVersion": unknown}, "ipVersion"},
		{"public ip region", publicIP, map[string]any{"location": unknown, "sku": "Standard"}, "location"},
		{
			"app gateway capacity", appGW,
			map[string]any{"sku": map[string]any{"name": "WAF_v2", "capacity": unknown}}, "sku.capacity",
		},
		{
			"app gateway minimum", appGW,
			map[string]any{
				"sku":                    map[string]any{"name": "WAF_v2"},
				"autoscaleConfiguration": map[string]any{"minCapacity": unknown, "maxCapacity": 5},
			},
			"autoscaleConfiguration.minCapacity",
		},
		{
			"app gateway autoscale block", appGW,
			map[string]any{"sku": map[string]any{"name": "WAF_v2"}, "autoscaleConfiguration": unknown},
			"autoscaleConfiguration.minCapacity",
		},
		{
			"firewall placement", firewall,
			map[string]any{"sku": map[string]any{"name": unknown, "tier": "Premium"}}, "sku.name",
		},
		{"bastion sku", bastion, map[string]any{"sku": unknown}, "sku"},
		{"bastion scale units", bastion, map[string]any{"sku": "Standard", "scaleUnits": unknown}, "scaleUnits"},
		{"vpn type", vpn, map[string]any{"sku": "VpnGw1", "type": unknown}, "type"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if _, ok := tc.attributes["location"]; !ok {
				tc.attributes["location"] = "eastus"
			}
			_, err := newAllNetworkCalc(t).EstimateCost(
				context.Background(),
				newEstimateCostRequest(t, tc.resourceType, tc.attributes),
			)
			if status.Code(err) != codes.InvalidArgument ||
				!strings.Contains(err.Error(), tc.wantField+" is not known yet") {
				t.Fatalf("EstimateCost() error = %v, want InvalidArgument naming %s", err, tc.wantField)
			}
		})
	}
}

func TestEstimateCost_NetworkUnpricedUnknown_StillPrices(t *testing.T) {
	t.Parallel()

	resp, err := newAllNetworkCalc(t).EstimateCost(
		context.Background(),
		newEstimateCostRequest(t, "azure-native:network:ApplicationGateway", map[string]any{
			"location":               "eastus",
			"publicIpAddressId":      pulumiUnknownValue,
			"sku":                    map[string]any{"tier": "WAF_v2", "capacity": 5},
			"autoscaleConfiguration": map[string]any{"maxCapacity": pulumiUnknownValue},
		}),
	)
	if err != nil {
		t.Fatalf("EstimateCost() error = %v", err)
	}
	if want := (0.36 + 0.0144*50) * pluginsdk.HoursPerMonth; math.Abs(resp.GetCostMonthly()-want) > 1e-9 {
		t.Fatalf("cost = %v, want %v", resp.GetCostMonthly(), want)
	}
}
