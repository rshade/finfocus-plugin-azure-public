//go:build integration

package examples

import (
	"testing"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

func TestGetProjectedCost_PostgreSQLFlex_Ddsv5_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	computeRef := liveRetailRate(
		t,
		"serviceName eq 'Azure Database for PostgreSQL'"+
			" and productName eq 'Azure Database for PostgreSQL Flexible Server General Purpose Ddsv5 Series Compute'"+
			" and skuName eq '4 vCore' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "vCore" &&
				row.UnitOfMeasure == "1 Hour"
		},
	)
	storageRef := liveRetailRate(
		t,
		"serviceName eq 'Azure Database for PostgreSQL'"+
			" and productName eq 'Azure Database for PostgreSQL Flex Server Storage'"+
			" and skuName eq 'Storage' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "Storage Data Stored" &&
				row.UnitOfMeasure == "1 GB/Month"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure-native:dbforpostgresql:Server",
		Region:       "eastus",
		Sku:          "Standard_D4ds_v5",
		Tags:         map[string]string{"sku.tier": "GeneralPurpose", "size_gb": "128"},
	})
	assertBreakdownKeys(t, resp, "compute", "storage")
	want := computeRef.RetailPrice*pluginsdk.HoursPerMonth + storageRef.RetailPrice*128
	assertMatchesLive(t, resp.GetCostPerMonth(), want)
	t.Logf("PostgreSQL Flexible Server Standard_D4ds_v5 128 GB eastus: $%.4f/month (live=%.4f)",
		resp.GetCostPerMonth(), want)
}

func TestGetProjectedCost_PostgreSQLFlex_BurstableB1ms_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	computeRef := liveRetailRate(
		t,
		"serviceName eq 'Azure Database for PostgreSQL'"+
			" and productName eq 'Azure Database for PostgreSQL Flexible Server Burstable BS Series Compute'"+
			" and skuName eq 'B1MS' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "B1MS" &&
				row.UnitOfMeasure == "1 Hour"
		},
	)
	storageRef := liveRetailRate(
		t,
		"serviceName eq 'Azure Database for PostgreSQL'"+
			" and productName eq 'Azure Database for PostgreSQL Flex Server Storage'"+
			" and skuName eq 'Storage' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "Storage Data Stored" &&
				row.UnitOfMeasure == "1 GB/Month"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure:postgresql/flexibleServer:FlexibleServer",
		Region:       "eastus",
		Tags:         map[string]string{"skuName": "B_Standard_B1ms", "storageMb": "32768"},
	})
	assertBreakdownKeys(t, resp, "compute", "storage")
	want := computeRef.RetailPrice*pluginsdk.HoursPerMonth + storageRef.RetailPrice*32
	assertMatchesLive(t, resp.GetCostPerMonth(), want)
	t.Logf("PostgreSQL Flexible Server B_Standard_B1ms 32 GB eastus: $%.4f/month (live=%.4f)",
		resp.GetCostPerMonth(), want)
}

func TestGetProjectedCost_MySQLFlex_Ddsv5_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	computeRef := liveRetailRate(
		t,
		"serviceName eq 'Azure Database for MySQL'"+
			" and productName eq 'Azure Database for MySQL Flexible Server General Purpose Ddsv5 Series Compute'"+
			" and skuName eq '1 vCore' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "1 vCore" &&
				row.UnitOfMeasure == "1 Hour"
		},
	)
	storageRef := liveRetailRate(
		t,
		"serviceName eq 'Azure Database for MySQL'"+
			" and productName eq 'Azure Database for MySQL Flexible Server Storage'"+
			" and skuName eq 'Storage' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "Storage Data Stored" &&
				row.UnitOfMeasure == "1 GB/Month"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure-native:dbformysql:Server",
		Region:       "eastus",
		Sku:          "Standard_D4ds_v5",
		Tags:         map[string]string{"sku.tier": "GeneralPurpose", "size_gb": "128"},
	})
	assertBreakdownKeys(t, resp, "compute", "storage")
	want := computeRef.RetailPrice*4*pluginsdk.HoursPerMonth + storageRef.RetailPrice*128
	assertMatchesLive(t, resp.GetCostPerMonth(), want)
	t.Logf("MySQL Flexible Server Standard_D4ds_v5 128 GB eastus: $%.4f/month (live=%.4f)",
		resp.GetCostPerMonth(), want)
}

func TestGetProjectedCost_MySQLFlex_BurstableB1ms_MatchesLiveAPI(t *testing.T) {
	skipIfDisabled(t)
	t.Cleanup(rateLimitDelay)

	computeRef := liveRetailRate(
		t,
		"serviceName eq 'Azure Database for MySQL'"+
			" and productName eq 'Azure Database for MySQL Flexible Server Burstable BS Series Compute'"+
			" and skuName eq 'B1MS' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "B1MS" &&
				row.UnitOfMeasure == "1 Hour"
		},
	)
	storageRef := liveRetailRate(
		t,
		"serviceName eq 'Azure Database for MySQL'"+
			" and productName eq 'Azure Database for MySQL Flexible Server Storage'"+
			" and skuName eq 'Storage' and armRegionName eq 'eastus' and priceType eq 'Consumption'",
		func(row retailRow) bool {
			return row.Type == "Consumption" &&
				row.MeterName == "Storage Data Stored" &&
				row.UnitOfMeasure == "1 GB/Month"
		},
	)
	calc, _ := newTestCalculator(t)
	resp := projectedCost(t, calc, &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "azure:mysql/flexibleServer:FlexibleServer",
		Region:       "eastus",
		Tags:         map[string]string{"skuName": "B_Standard_B1ms", "storage.sizeGb": "32"},
	})
	assertBreakdownKeys(t, resp, "compute", "storage")
	want := computeRef.RetailPrice*pluginsdk.HoursPerMonth + storageRef.RetailPrice*32
	assertMatchesLive(t, resp.GetCostPerMonth(), want)
	t.Logf("MySQL Flexible Server B_Standard_B1ms 32 GB eastus: $%.4f/month (live=%.4f)",
		resp.GetCostPerMonth(), want)
}
