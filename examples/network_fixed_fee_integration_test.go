//go:build integration

package examples

import (
	"testing"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

func TestGetProjectedCost_NATGatewayStandard_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'NAT Gateway' and productName eq 'NAT Gateway' and armRegionName eq 'Global'"+
			" and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.ProductName == "NAT Gateway" &&
				row.MeterName == "Standard Gateway" &&
				row.UnitOfMeasure == "1 Hour"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure-native:network:NatGateway",
		Region:       "eastus",
		Sku:          "Standard",
	})
	assertBreakdownKeys(t, resp, "gateway")
	assertMatchesLive(t, resp.GetCostPerMonth(), ref.RetailPrice*pluginsdk.HoursPerMonth)
	t.Logf("NAT Gateway Standard eastus (Global): $%.4f/month (live=%.4f/hr)",
		resp.GetCostPerMonth(), ref.RetailPrice)
}

func TestGetProjectedCost_PublicIPStandard_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'Virtual Network' and productName eq 'IP Addresses' and armRegionName eq 'eastus'"+
			" and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.ProductName == "IP Addresses" &&
				row.MeterName == "Standard IPv4 Static Public IP" &&
				row.UnitOfMeasure == "1 Hour"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure-native:network:PublicIPAddress",
		Region:       "eastus",
		Sku:          "Standard",
	})
	assertBreakdownKeys(t, resp, "public_ip")
	assertMatchesLive(t, resp.GetCostPerMonth(), ref.RetailPrice*pluginsdk.HoursPerMonth)
	t.Logf("Public IP Standard eastus: $%.4f/month (live=%.4f/hr)",
		resp.GetCostPerMonth(), ref.RetailPrice)
}

func TestGetProjectedCost_AppGatewayStandardV2_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'Application Gateway' and productName eq 'Application Gateway Standard v2'"+
			" and skuName eq 'Standard' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.ProductName == "Application Gateway Standard v2" &&
				row.MeterName == "Standard Fixed Cost" &&
				row.UnitOfMeasure == "1/Hour"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure-native:network:ApplicationGateway",
		Region:       "eastus",
		Sku:          "Standard_v2",
	})
	assertBreakdownKeys(t, resp, "fixed")
	assertMatchesLive(t, resp.GetCostPerMonth(), ref.RetailPrice*pluginsdk.HoursPerMonth)
	t.Logf("Application Gateway Standard_v2 eastus: $%.4f/month (live=%.4f/hr)",
		resp.GetCostPerMonth(), ref.RetailPrice)
}

func TestGetProjectedCost_FirewallStandard_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'Azure Firewall' and productName eq 'Azure Firewall'"+
			" and skuName eq 'Standard' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.ProductName == "Azure Firewall" &&
				row.MeterName == "Standard Deployment" &&
				row.UnitOfMeasure == "1 Hour"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure-native:network:AzureFirewall",
		Region:       "eastus",
		Tags:         map[string]string{"sku.name": "AZFW_VNet", "sku.tier": "Standard"},
	})
	assertBreakdownKeys(t, resp, "deployment")
	assertMatchesLive(t, resp.GetCostPerMonth(), ref.RetailPrice*pluginsdk.HoursPerMonth)
	t.Logf("Azure Firewall Standard eastus: $%.4f/month (live=%.4f/hr)",
		resp.GetCostPerMonth(), ref.RetailPrice)
}

func TestGetProjectedCost_BastionStandard_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'Azure Bastion' and productName eq 'Azure Bastion'"+
			" and skuName eq 'Standard' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.ProductName == "Azure Bastion" &&
				row.MeterName == "Standard Gateway" &&
				row.UnitOfMeasure == "1 Hour"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure-native:network:BastionHost",
		Region:       "eastus",
		Sku:          "Standard",
	})
	assertBreakdownKeys(t, resp, "gateway")
	assertMatchesLive(t, resp.GetCostPerMonth(), ref.RetailPrice*pluginsdk.HoursPerMonth)
	t.Logf("Azure Bastion Standard eastus: $%.4f/month (live=%.4f/hr)",
		resp.GetCostPerMonth(), ref.RetailPrice)
}

func TestGetProjectedCost_VPNGatewayVpnGw1_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'VPN Gateway' and productName eq 'VPN Gateway'"+
			" and skuName eq 'VpnGw1' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.ProductName == "VPN Gateway" &&
				row.MeterName == "VpnGw1" &&
				row.UnitOfMeasure == "1 Hour"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure-native:network:VirtualNetworkGateway",
		Region:       "eastus",
		Sku:          "VpnGw1",
	})
	assertBreakdownKeys(t, resp, "gateway")
	assertMatchesLive(t, resp.GetCostPerMonth(), ref.RetailPrice*pluginsdk.HoursPerMonth)
	t.Logf("VPN Gateway VpnGw1 eastus: $%.4f/month (live=%.4f/hr)",
		resp.GetCostPerMonth(), ref.RetailPrice)
}
