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

func TestEstimateCost_NetworkUnknownSKUAlias_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	for _, resourceType := range []string{
		"azure:network/natGateway:NatGateway",
		"azure:network/publicIp:PublicIp",
		"azure:network/applicationGateway:ApplicationGateway",
		"azure:network/firewall:Firewall",
		"azure:compute/bastionHost:BastionHost",
		"azure:network/virtualNetworkGateway:VirtualNetworkGateway",
	} {
		for _, alias := range []string{"sku", "vmSize", "armSkuName", "disk_type", "diskType"} {
			t.Run(resourceType+" "+alias, func(t *testing.T) {
				t.Parallel()

				_, err := newAllNetworkCalc(t).EstimateCost(
					context.Background(),
					newEstimateCostRequest(t, resourceType, map[string]any{
						"location": "eastus",
						alias:      pulumiUnknownValue,
					}),
				)
				if status.Code(err) != codes.InvalidArgument ||
					!strings.Contains(err.Error(), alias+" is not known yet") {
					t.Fatalf("EstimateCost() error = %v, want InvalidArgument naming %s", err, alias)
				}
			})
		}
	}
}

func TestEstimateCost_NetworkUnknown_RefusedOnlyWhenKindReadsIt(t *testing.T) {
	t.Parallel()

	const (
		skuName   = "skuName"
		skuTier   = "skuTier"
		tier      = "tier"
		typeField = "type"
		capacity  = "sku.capacity"
		data      = "data_processed_gb"
	)
	for _, tc := range []struct {
		resourceType string
		sku          string
		read         []string
		unread       []string
	}{
		{
			"azure:network/natGateway:NatGateway", "Standard",
			[]string{"location", "region", "sku.name", skuName, data, "dataProcessedGb"},
			[]string{skuTier, tier, typeField, "gatewayType", "allocationMethod", "ipVersion", "scaleUnits", capacity},
		},
		{
			"azure:network/publicIp:PublicIp", "Standard",
			[]string{"location", "region", "sku.name", "sku.tier", skuTier, "publicIPAllocationMethod", "allocationMethod", "publicIPAddressVersion", "ipVersion"},
			[]string{skuName, tier, typeField, "gatewayType", "scaleUnits", data, capacity},
		},
		{
			"azure:network/applicationGateway:ApplicationGateway", "WAF_v2",
			[]string{"location", "region", "sku.name", "sku.tier", capacity, "autoscaleConfiguration.minCapacity"},
			[]string{skuName, skuTier, tier, typeField, "gatewayType", "allocationMethod", "ipVersion", "scaleUnits", data},
		},
		{
			"azure:network/firewall:Firewall", "Standard",
			[]string{"location", "region", "sku.name", skuName, skuTier, "sku.tier", tier, data, "dataProcessedGb"},
			[]string{typeField, "gatewayType", "allocationMethod", "ipVersion", "scaleUnits", capacity},
		},
		{
			"azure:compute/bastionHost:BastionHost", "Standard",
			[]string{"location", "region", "sku.name", "scaleUnits", "scale_units"},
			[]string{skuName, skuTier, tier, typeField, "gatewayType", "allocationMethod", "ipVersion", data, capacity},
		},
		{
			"azure:network/virtualNetworkGateway:VirtualNetworkGateway", "VpnGw1",
			[]string{"location", "region", "sku.name", "gatewayType", typeField},
			[]string{skuName, skuTier, tier, "allocationMethod", "ipVersion", "scaleUnits", data, capacity},
		},
	} {
		t.Run(tc.resourceType, func(t *testing.T) {
			t.Parallel()

			calc := newAllNetworkCalc(t)
			estimate := func(unknown string) (float64, error) {
				attributes := map[string]any{"location": "eastus", "sku": tc.sku}
				if unknown != "" {
					attributes[unknown] = pulumiUnknownValue
				}
				resp, err := calc.EstimateCost(
					context.Background(),
					newEstimateCostRequest(t, tc.resourceType, attributes),
				)
				return resp.GetCostMonthly(), err
			}

			want, err := estimate("")
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			for _, name := range tc.read {
				_, err = estimate(name)
				if status.Code(err) != codes.InvalidArgument ||
					!strings.Contains(err.Error(), name+" is not known yet") {
					t.Errorf("error with unknown %s = %v, want InvalidArgument naming it", name, err)
				}
			}
			for _, name := range tc.unread {
				got, unreadErr := estimate(name)
				if unreadErr != nil || got != want {
					t.Errorf("cost with unknown %s = %v, %v, want %v", name, got, unreadErr, want)
				}
			}
		})
	}
}
