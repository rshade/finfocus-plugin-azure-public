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
