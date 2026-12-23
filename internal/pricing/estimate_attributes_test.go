package pricing

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

func TestEstimateCost_NativeSKUObject_MatchesProjectedCost(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		resourceType string
		attributes   map[string]any
		want         float64
	}{
		{
			name:         "sql database with capacity",
			resourceType: "azure-native:sql:Database",
			attributes: map[string]any{
				"sku":         map[string]any{"name": "GP_Gen5", "capacity": 2},
				"size_gb":     100,
				"licenseType": "BasePrice",
			},
			want: 0.304434*730 + 0.115*100,
		},
		{
			name:         "load balancer",
			resourceType: "azure-native:network:LoadBalancer",
			attributes:   map[string]any{"sku": map[string]any{"name": "Standard"}},
			want:         0.025 * 730,
		},
		{
			name:         "app service plan with two workers",
			resourceType: "azure-native:web:AppServicePlan",
			attributes: map[string]any{
				"sku":  map[string]any{"name": "P1v3", "capacity": 2},
				"kind": "linux",
			},
			want: 0.155 * 730 * 2,
		},
		{
			name:         "storage account",
			resourceType: "azure-native:storage:StorageAccount",
			attributes: map[string]any{
				"sku":     map[string]any{"name": "Standard_LRS"},
				"kind":    "StorageV2",
				"size_gb": 1048,
			},
			want: 0.02 * 1048,
		},
		{
			name:         "scale set with three instances",
			resourceType: "azure-native:compute:VirtualMachineScaleSet",
			attributes:   map[string]any{"sku": map[string]any{"name": testVMSKU, "capacity": 3}},
			want:         testVMBaseHourly * 730 * 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.attributes["location"] = testVMRegion
			estimateReq := newEstimateCostRequest(t, tt.resourceType, tt.attributes)
			estimate, err := newNativeSKUCalc(t).EstimateCost(context.Background(), estimateReq)
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			projected, err := newNativeSKUCalc(t).GetProjectedCost(
				context.Background(),
				&finfocusv1.GetProjectedCostRequest{Resource: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: tt.resourceType,
					Region:       testVMRegion,
					Attributes:   estimateReq.GetAttributes(),
				}},
			)
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if math.Abs(estimate.GetCostMonthly()-tt.want) > 1e-9 {
				t.Errorf("cost_monthly = %v, want %v", estimate.GetCostMonthly(), tt.want)
			}
			if estimate.GetCostMonthly() != projected.GetCostPerMonth() {
				t.Errorf("cost_monthly = %v, cost_per_month = %v; want equal",
					estimate.GetCostMonthly(), projected.GetCostPerMonth())
			}
		})
	}
}

func newNativeSKUCalc(t *testing.T) *Calculator {
	t.Helper()

	compute, storage := loadSQLFixtures(t)
	loadBalancer := loadRetailFixture(t, "testdata/retail/loadbalancer/global_standard.json").Items
	plan := []azureclient.PriceItem{{
		ProductName:   "Azure App Service Premium v3 Plan - Linux",
		SkuName:       "P1 v3",
		MeterName:     "P1 v3 App",
		UnitOfMeasure: "1 Hour",
		Type:          "Consumption",
		CurrencyCode:  "USD",
		RetailPrice:   0.155,
	}}
	account := []azureclient.PriceItem{{
		ProductName:   "General Block Blob v2",
		SkuName:       "Hot LRS",
		MeterName:     "Hot LRS Data Stored",
		UnitOfMeasure: "1 GB/Month",
		Type:          "Consumption",
		CurrencyCode:  "USD",
		RetailPrice:   0.02,
	}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filter := r.URL.Query().Get("$filter")
		items := []azureclient.PriceItem{}
		switch {
		case strings.Contains(filter, "SQL Database"):
			items = append(items, sqlItemsForFilter(filter, compute.Items, storage.Items)...)
		case strings.Contains(filter, "Load Balancer") && strings.Contains(filter, "'Global'"):
			items = loadBalancer
		case strings.Contains(filter, "Azure App Service"):
			items = plan
		case strings.Contains(filter, "General Block Blob v2"):
			items = account
		case strings.Contains(filter, testVMSKU):
			items = d2sv5EastUSRows()
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(azureclient.PriceResponse{Items: items, Count: len(items)}); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	cached := newCalculatorTestCachedClient(t, server.URL)
	t.Cleanup(func() { cached.Close() })
	return NewCalculator(zerolog.Nop(), cached)
}

func TestEstimateCost_UnknownTierInput_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		resourceType string
		attributes   map[string]any
	}{
		{
			name:         "classic skuTier",
			resourceType: "azure:containerservice/kubernetesCluster:KubernetesCluster",
			attributes:   map[string]any{"skuTier": pulumiUnknownValue},
		},
		{
			name:         "native sku",
			resourceType: "azure-native:containerservice:ManagedCluster",
			attributes:   map[string]any{"sku": pulumiUnknownValue},
		},
		{
			name:         "native sku.tier",
			resourceType: "azure-native:containerservice:ManagedCluster",
			attributes:   map[string]any{"sku": map[string]any{"name": "Base", "tier": pulumiUnknownValue}},
		},
		{
			name:         "native sku with only an unknown tier",
			resourceType: "azure-native:containerservice:ManagedCluster",
			attributes:   map[string]any{"sku": map[string]any{"tier": pulumiUnknownValue}},
		},
		{
			name:         "native sku with a null name and an unknown tier",
			resourceType: "azure-native:containerservice:ManagedCluster",
			attributes:   map[string]any{"sku": map[string]any{"name": nil, "tier": pulumiUnknownValue}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.attributes["location"] = testVMRegion
			calc := newPricingCalc(t, loadRetailFixture(t, aksFixturePath).Items)
			_, err := calc.EstimateCost(
				context.Background(),
				newEstimateCostRequest(t, tt.resourceType, tt.attributes),
			)
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("code = %s, want InvalidArgument (%v)", status.Code(err), err)
			}
		})
	}
}

func TestEstimateCost_EmptyWindowsBlock_StaysWindows(t *testing.T) {
	t.Parallel()

	emptyBlock := map[string]any{}
	tests := []struct {
		name       string
		attributes map[string]any
	}{
		{
			name:       "profile in a list",
			attributes: map[string]any{"osProfile": []any{map[string]any{"windowsConfiguration": emptyBlock}}},
		},
		{
			name: "beside an unknown password",
			attributes: map[string]any{"osProfile": map[string]any{
				"adminPassword":        pulumiUnknownValue,
				"computerName":         "web",
				"windowsConfiguration": emptyBlock,
			}},
		},
		{
			name:       "legacy block with an unknown field",
			attributes: map[string]any{"osProfileWindowsConfig": map[string]any{"timezone": pulumiUnknownValue}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.attributes["location"] = testVMRegion
			tt.attributes["vmSize"] = testVMSKU
			resp, err := newPricingCalc(t, d2sv5EastUSRows()).EstimateCost(
				context.Background(),
				newEstimateCostRequest(t, "azure:compute/virtualMachine:VirtualMachine", tt.attributes),
			)
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if want := testVMWindowsHourly * 730; math.Abs(resp.GetCostMonthly()-want) > 1e-9 {
				t.Fatalf("cost_monthly = %v, want %v", resp.GetCostMonthly(), want)
			}
		})
	}
}
