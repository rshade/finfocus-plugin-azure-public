//go:build integration

package examples

import (
	"testing"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-azure-public/internal/estimation"
)

func TestGetProjectedCost_RedisCache_StandardC1_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'Redis Cache'"+
			" and productName eq 'Azure Redis Cache Standard'"+
			" and skuName eq 'C1' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "C1 Cache" &&
				row.UnitOfMeasure == "1 Hour"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure:redis/cache:Cache",
		Region:       "eastus",
		Tags:         map[string]string{"skuName": "Standard", "family": "C", "capacity": "1"},
	})
	assertBreakdownKeys(t, resp, "compute")
	want := ref.RetailPrice * pluginsdk.HoursPerMonth
	assertMatchesLive(t, resp.GetCostPerMonth(), want)
	t.Logf("Azure Cache for Redis Standard C1 eastus: $%.4f/month (live=%.4f)",
		resp.GetCostPerMonth(), want)
}

func TestGetProjectedCost_RedisCache_PremiumP1TwoShards_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'Redis Cache'"+
			" and productName eq 'Azure Redis Cache Premium'"+
			" and skuName eq 'P1' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "P1 Cache" &&
				row.UnitOfMeasure == "1 Hour"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure-native:cache:Redis",
		Region:       "eastus",
		Tags:         map[string]string{"sku.name": "Premium", "sku.family": "P", "sku.capacity": "1", "shardCount": "2"},
	})
	assertBreakdownKeys(t, resp, "compute")
	want := 2 * ref.RetailPrice * pluginsdk.HoursPerMonth
	assertMatchesLive(t, resp.GetCostPerMonth(), want)
	t.Logf("Azure Cache for Redis Premium P1 (2 shards) eastus: $%.4f/month (live=%.4f)",
		resp.GetCostPerMonth(), want)
}

func TestGetProjectedCost_ManagedRedis_BalancedB10_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'Redis Cache'"+
			" and productName eq 'Azure Managed Redis - Balanced'"+
			" and skuName eq 'B10' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "B10 Cache Instance" &&
				row.UnitOfMeasure == "1 Hour"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure:managedredis/managedRedis:ManagedRedis",
		Region:       "eastus",
		Tags:         map[string]string{"skuName": "Balanced_B10"},
	})
	assertBreakdownKeys(t, resp, "compute", "high_availability")
	want := 2 * ref.RetailPrice * pluginsdk.HoursPerMonth
	assertMatchesLive(t, resp.GetCostPerMonth(), want)
	t.Logf("Azure Managed Redis Balanced_B10 (default HA) eastus: $%.4f/month (live=%.4f)",
		resp.GetCostPerMonth(), want)
}

func TestGetProjectedCost_ContainerRegistry_Premium_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	ref := liveRetailRate(
		t,
		"serviceName eq 'Container Registry'"+
			" and productName eq 'Container Registry'"+
			" and skuName eq 'Premium' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "Premium Registry Unit" &&
				row.UnitOfMeasure == "1/Day"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure-native:containerregistry:Registry",
		Region:       "eastus",
		Tags:         map[string]string{"sku.name": "Premium"},
	})
	assertBreakdownKeys(t, resp, "registry")
	want := ref.RetailPrice * estimation.DaysPerMonth
	assertMatchesLive(t, resp.GetCostPerMonth(), want)
	t.Logf("Azure Container Registry Premium eastus: $%.4f/month (live=%.4f)",
		resp.GetCostPerMonth(), want)
}
