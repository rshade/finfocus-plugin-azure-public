//go:build integration

package examples

import (
	"strings"
	"testing"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

func TestGetProjectedCost_AIDeployment_OpenAIGlobalRegionless_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'Foundry Models'"+
			" and productName eq 'Azure OpenAI'"+
			" and skuName eq 'Provisioned Managed Global'"+
			" and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "Provisioned Managed Global Unit" &&
				row.UnitOfMeasure == "1/Hour"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure:cognitive/deployment:Deployment",
		Tags: map[string]string{
			"sku.name":     "GlobalProvisionedManaged",
			"sku.capacity": "50",
			"model.format": "OpenAI",
			"model.name":   "gpt-4o",
		},
	})
	assertBreakdownKeys(t, resp, "provisioned_units")
	want := 50 * ref.RetailPrice * pluginsdk.HoursPerMonth
	assertMatchesLive(t, resp.GetCostPerMonth(), want)
	detail := strings.ToLower(resp.GetBillingDetail())
	if !strings.Contains(detail, "no region") || !strings.Contains(detail, "same price in every region") {
		t.Fatalf("billing_detail %q missing regionless Global note", resp.GetBillingDetail())
	}
	t.Logf("Azure OpenAI GlobalProvisionedManaged (50 PTUs, regionless): $%.2f/month (live=%.2f)",
		resp.GetCostPerMonth(), want)
}

func TestGetProjectedCost_AIDeployment_OpenAIRegionalEastUS_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'Foundry Models'"+
			" and productName eq 'Azure OpenAI'"+
			" and skuName eq 'Provisioned Managed Regional'"+
			" and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "Provisioned Managed Regional Unit" &&
				row.UnitOfMeasure == "1/Hour"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure:cognitive/deployment:Deployment",
		Region:       "eastus",
		Tags: map[string]string{
			"sku.name":     "ProvisionedManaged",
			"sku.capacity": "15",
			"model.format": "OpenAI",
			"model.name":   "gpt-4o",
		},
	})
	assertBreakdownKeys(t, resp, "provisioned_units")
	want := 15 * ref.RetailPrice * pluginsdk.HoursPerMonth
	assertMatchesLive(t, resp.GetCostPerMonth(), want)
	t.Logf("Azure OpenAI ProvisionedManaged (15 PTUs, eastus): $%.2f/month (live=%.2f)",
		resp.GetCostPerMonth(), want)
}

func TestGetProjectedCost_AIDeployment_DeepSeekDataZoneSwedenCentral_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'Foundry Models'"+
			" and productName eq 'Azure Deepseek Models'"+
			" and skuName eq 'Provisioned Managed Data Zone'"+
			" and armRegionName eq 'swedencentral' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "Provisioned Managed Data Zone Unit" &&
				row.UnitOfMeasure == "1/Hour"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure-native",
		ResourceType: "azure-native:cognitiveservices:Deployment",
		Region:       "swedencentral",
		Tags: map[string]string{
			"sku.name":                "DataZoneProvisionedManaged",
			"sku.capacity":            "100",
			"properties.model.format": "DeepSeek",
			"properties.model.name":   "DeepSeek-R1",
		},
	})
	assertBreakdownKeys(t, resp, "provisioned_units")
	want := 100 * ref.RetailPrice * pluginsdk.HoursPerMonth
	assertMatchesLive(t, resp.GetCostPerMonth(), want)
	t.Logf("Azure DeepSeek DataZoneProvisionedManaged (100 PTUs, swedencentral): $%.2f/month (live=%.2f)",
		resp.GetCostPerMonth(), want)
}
