package pricing

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

func redisCacheEastUSFixture() []azureclient.PriceItem {
	row := func(product, sku, meter, armSKU string, price float64) azureclient.PriceItem {
		return azureclient.PriceItem{
			ServiceName:   "Redis Cache",
			ProductName:   product,
			SkuName:       sku,
			MeterName:     meter,
			ArmSkuName:    armSKU,
			ArmRegionName: "eastus",
			CurrencyCode:  "USD",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
			RetailPrice:   price,
		}
	}
	return []azureclient.PriceItem{
		// Managed Redis decoys on the same Redis Cache service.
		row("Azure Managed Redis - Balanced", "B10", "B10 Cache Instance",
			"Azure_Managed_Redis_Balanced_B10", 0.315),
		row("Azure Managed Redis - Memory Optimized", "M10", "M10 Cache Instance",
			"Azure_Managed_Redis_Memory_Optimized_M10", 0.216),
		row("Azure Managed Redis - Compute Optimized", "X10", "X10 Cache Instance",
			"Azure_Managed_Redis_Compute_Optimized_X10", 0.583),
		row("Azure Managed Redis - Flash Optimized", "A250", "A250 Cache Instance",
			"Azure_Managed_Redis_Flash_Optimized_A250", 1.56),
		// Enterprise, Enterprise Flash, Internal, and Isolated decoys.
		row("Azure Redis Cache Enterprise", "E1", "E1 Cache",
			"Azure_Redis_Cache_Enterprise_E1", 0.04),
		row("Azure Redis Cache Enterprise", "E1 Internal", "E1 Internal Cache",
			"Azure_Redis_Cache_Enterprise_E1_Internal", 0.0156),
		row("Azure Redis Cache Enterprise", "E10", "E10 Cache",
			"Azure_Redis_Cache_Enterprise_E10", 0.481),
		row("Azure Redis Cache Enterprise Flash", "F300", "F300 Cache",
			"Azure_Redis_Cache_Enterprise_Flash_F300", 2.006),
		row("Azure Redis Cache Isolated", "I100", "I100 VM",
			"Azure_Redis_Cache_Isolated_I100", 20.26),
		// Basic C0-C6.
		row("Azure Redis Cache Basic", "C0", "C0 Cache", "Azure_Redis_Cache_Basic_C0_Cache", 0.022),
		row("Azure Redis Cache Basic", "C1", "C1 Cache", "Azure_Redis_Cache_Basic_C1_Cache", 0.055),
		row("Azure Redis Cache Basic", "C2", "C2 Cache", "Azure_Redis_Cache_Basic_C2_Cache", 0.09),
		row("Azure Redis Cache Basic", "C3", "C3 Cache", "Azure_Redis_Cache_Basic_C3_Cache", 0.18),
		row("Azure Redis Cache Basic", "C4", "C4 Cache", "Azure_Redis_Cache_Basic_C4_Cache", 0.21),
		row("Azure Redis Cache Basic", "C5", "C5 Cache", "Azure_Redis_Cache_Basic_C5_Cache", 0.42),
		row("Azure Redis Cache Basic", "C6", "C6 Cache", "Azure_Redis_Cache_Basic_C6_Cache", 0.84),
		// Standard C0-C6: place Cache Instance BEFORE Cache so selection must match exact meter.
		row("Azure Redis Cache Standard", "C0", "C0 Cache Instance", "Azure_Redis_Cache_Standard_C0_Cache", 0.0275),
		row("Azure Redis Cache Standard", "C0", "C0 Cache", "Azure_Redis_Cache_Standard_C0_Cache", 0.055),
		row("Azure Redis Cache Standard", "C1", "C1 Cache Instance", "Azure_Redis_Cache_Standard_C1_Cache", 0.069),
		row("Azure Redis Cache Standard", "C1", "C1 Cache", "Azure_Redis_Cache_Standard_C1_Cache", 0.138),
		row("Azure Redis Cache Standard", "C2", "C2 Cache Instance", "Azure_Redis_Cache_Standard_C2_Cache", 0.112),
		row("Azure Redis Cache Standard", "C2", "C2 Cache", "Azure_Redis_Cache_Standard_C2_Cache", 0.225),
		row("Azure Redis Cache Standard", "C3", "C3 Cache Instance", "Azure_Redis_Cache_Standard_C3_Cache", 0.225),
		row("Azure Redis Cache Standard", "C3", "C3 Cache", "Azure_Redis_Cache_Standard_C3_Cache", 0.45),
		row("Azure Redis Cache Standard", "C4", "C4 Cache Instance", "Azure_Redis_Cache_Standard_C4_Cache", 0.262),
		row("Azure Redis Cache Standard", "C4", "C4 Cache", "Azure_Redis_Cache_Standard_C4_Cache", 0.525),
		row("Azure Redis Cache Standard", "C5", "C5 Cache Instance", "Azure_Redis_Cache_Standard_C5_Cache", 0.525),
		row("Azure Redis Cache Standard", "C5", "C5 Cache", "Azure_Redis_Cache_Standard_C5_Cache", 1.05),
		row("Azure Redis Cache Standard", "C6", "C6 Cache Instance", "Azure_Redis_Cache_Standard_C6_Cache", 1.05),
		row("Azure Redis Cache Standard", "C6", "C6 Cache", "Azure_Redis_Cache_Standard_C6_Cache", 2.1),
		// Premium P1-P5: place Cache Instance BEFORE Cache so exact meter selection is proven.
		row("Azure Redis Cache Premium", "P1", "P1 Cache Instance", "Azure_Redis_Cache_Premium_P1_Cache", 0.277),
		row("Azure Redis Cache Premium", "P1", "P1 Cache", "Azure_Redis_Cache_Premium_P1_Cache", 0.555),
		row("Azure Redis Cache Premium", "P2", "P2 Cache Instance", "Azure_Redis_Cache_Premium_P2_Cache", 0.555),
		row("Azure Redis Cache Premium", "P2", "P2 Cache", "Azure_Redis_Cache_Premium_P2_Cache", 1.11),
		row("Azure Redis Cache Premium", "P3", "P3 Cache Instance", "Azure_Redis_Cache_Premium_P3_Cache", 1.109),
		row("Azure Redis Cache Premium", "P3", "P3 Cache", "Azure_Redis_Cache_Premium_P3_Cache", 2.219),
		row("Azure Redis Cache Premium", "P4", "P4 Cache Instance", "Azure_Redis_Cache_Premium_P4_Cache", 2.22),
		row("Azure Redis Cache Premium", "P4", "P4 Cache", "Azure_Redis_Cache_Premium_P4_Cache", 4.44),
		row("Azure Redis Cache Premium", "P5", "P5 Cache Instance", "Azure_Redis_Cache_Premium_P5_Cache", 5.025),
		row("Azure Redis Cache Premium", "P5", "P5 Cache", "Azure_Redis_Cache_Premium_P5_Cache", 10.05),
		// Closed row decoy.
		{
			ServiceName:      "Redis Cache",
			ProductName:      "Azure Redis Cache Standard",
			SkuName:          "C1",
			MeterName:        "C1 Cache",
			ArmRegionName:    "eastus",
			CurrencyCode:     "USD",
			UnitOfMeasure:    "1 Hour",
			Type:             "Consumption",
			RetailPrice:      0.999,
			EffectiveEndDate: "2024-01-01T00:00:00Z",
		},
		// Reservation decoy.
		{
			ServiceName:   "Redis Cache",
			ProductName:   "Azure Redis Cache Standard",
			SkuName:       "C1",
			MeterName:     "C1 Cache",
			ArmRegionName: "eastus",
			CurrencyCode:  "USD",
			UnitOfMeasure: "1 Hour",
			Type:          "Reservation",
			RetailPrice:   500.0,
		},
	}
}

func newRedisFixtureCalc(t *testing.T, items []azureclient.PriceItem) (*Calculator, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		filter := r.URL.Query().Get("$filter")
		if strings.Contains(filter, "armRegionName eq 'Global'") {
			t.Errorf("unexpected Global fallback query: %s", filter)
		}
		resp := azureclient.PriceResponse{Items: items, Count: len(items)}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(server.Close)
	cached := newCalculatorTestCachedClient(t, server.URL)
	t.Cleanup(func() { cached.Close() })
	return NewCalculator(zerolog.Nop(), cached), &hits
}

func TestGetProjectedCost_RedisCache_AllTiersAndExactMeterSelection(t *testing.T) {
	t.Parallel()

	calc, _ := newRedisFixtureCalc(t, redisCacheEastUSFixture())

	tests := []struct {
		name         string
		sku          string
		wantHourly   float64
		rejectHourly float64
		wantNodes    string
	}{
		{"Basic C0", "Basic_C0", 0.022, 0.055, "1 node per shard"},
		{"Basic C1", "Basic_C1", 0.055, 0.138, "1 node per shard"},
		{"Basic C6", "Basic_C6", 0.84, 2.1, "1 node per shard"},
		{"Standard C0", "Standard_C0", 0.055, 0.0275, "2 nodes per shard"},
		{"Standard C1", "Standard_C1", 0.138, 0.069, "2 nodes per shard"},
		{"Standard C6", "Standard_C6", 2.1, 1.05, "2 nodes per shard"},
		{"Premium P1", "Premium_P1", 0.555, 0.277, "2 nodes per shard"},
		{"Premium P5", "P5", 10.05, 5.025, "2 nodes per shard"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: "cache/Redis",
					Region:       "eastus",
					Sku:          tt.sku,
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost(%s) error = %v", tt.sku, err)
			}
			wantMonthly := tt.wantHourly * pluginsdk.HoursPerMonth
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v (reject instance rate %v)",
					resp.GetCostPerMonth(), wantMonthly, tt.rejectHourly*pluginsdk.HoursPerMonth)
			}
			if math.Abs(resp.GetUnitPrice()-tt.wantHourly) > 1e-9 {
				t.Fatalf("unit_price = %v, want %v", resp.GetUnitPrice(), tt.wantHourly)
			}
			bd := resp.GetCostBreakdown()
			if len(bd) != 1 || math.Abs(bd[breakdownCompute]-wantMonthly) > 1e-9 {
				t.Fatalf("breakdown = %v, want compute=%v", bd, wantMonthly)
			}
			detail := resp.GetBillingDetail()
			if !strings.Contains(detail, tt.wantNodes) || !strings.Contains(detail, "default") {
				t.Fatalf("billing_detail = %q, want %q and default note", detail, tt.wantNodes)
			}
			// Also check GetPricingSpec rate * 730 == projected monthly cost.
			specResp, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: "cache/Redis",
					Region:       "eastus",
					Sku:          tt.sku,
				},
			})
			if err != nil {
				t.Fatalf("GetPricingSpec(%s) error = %v", tt.sku, err)
			}
			spec := specResp.GetSpec()
			if spec.GetBillingMode() != billingModePerHour || spec.GetUnit() != specUnitHourName {
				t.Fatalf("spec mode/unit = %s/%s, want per_hour/hour", spec.GetBillingMode(), spec.GetUnit())
			}
			if math.Abs(spec.GetRatePerUnit()*pluginsdk.HoursPerMonth-resp.GetCostPerMonth()) > 1e-9 {
				t.Fatalf("spec rate*730 = %v, projected = %v",
					spec.GetRatePerUnit()*pluginsdk.HoursPerMonth, resp.GetCostPerMonth())
			}
		})
	}
}

func TestGetProjectedCost_RedisCache_InstanceRowAloneIsNotFoundForStandardAndPremium(t *testing.T) {
	t.Parallel()

	onlyInstances := []azureclient.PriceItem{
		{
			ServiceName:   "Redis Cache",
			ProductName:   "Azure Redis Cache Standard",
			SkuName:       "C1",
			MeterName:     "C1 Cache Instance",
			ArmRegionName: "eastus",
			CurrencyCode:  "USD",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
			RetailPrice:   0.069,
		},
		{
			ServiceName:   "Redis Cache",
			ProductName:   "Azure Redis Cache Premium",
			SkuName:       "P1",
			MeterName:     "P1 Cache Instance",
			ArmRegionName: "eastus",
			CurrencyCode:  "USD",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
			RetailPrice:   0.277,
		},
	}
	calc, _ := newRedisFixtureCalc(t, onlyInstances)

	for _, sku := range []string{"Standard_C1", "Premium_P1"} {
		t.Run(sku, func(t *testing.T) {
			t.Parallel()
			_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: "cache/Redis",
					Region:       "eastus",
					Sku:          sku,
				},
			})
			if status.Code(err) != codes.NotFound {
				t.Fatalf("code = %s, want NotFound (must not price %s from Instance row): %v",
					status.Code(err), sku, err)
			}
			msg := status.Convert(err).Message()
			if !strings.Contains(msg, "eastus") {
				t.Fatalf("NotFound message %q must name region", msg)
			}
		})
	}
}

func TestGetProjectedCost_RedisCache_ShardsAndReplicas(t *testing.T) {
	t.Parallel()

	calc, _ := newRedisFixtureCalc(t, redisCacheEastUSFixture())

	tests := []struct {
		name           string
		tags           map[string]string
		wantCompute    float64
		wantAdditional float64
		wantDetailSub  []string
	}{
		{
			name:          "default 1 shard 1 replica",
			tags:          nil,
			wantCompute:   0.555 * 730,
			wantDetailSub: []string{"Premium", "P1", "1 shard", "2 nodes per shard", "default"},
		},
		{
			name:          "shardCount 0 means 1 shard",
			tags:          map[string]string{"shardCount": "0"},
			wantCompute:   0.555 * 730,
			wantDetailSub: []string{"1 shard", "2 nodes per shard", "default"},
		},
		{
			name:          "0 replicas in both fields means not set",
			tags:          map[string]string{"replicasPerPrimary": "0", "replicasPerMaster": "0"},
			wantCompute:   0.555 * 730,
			wantDetailSub: []string{"1 shard", "2 nodes per shard", "default"},
		},
		{
			name:           "0 in one replica field leaves the other",
			tags:           map[string]string{"replicasPerPrimary": "0", "replicasPerMaster": "2"},
			wantCompute:    0.555 * 730,
			wantAdditional: 0.277 * 730,
			wantDetailSub:  []string{"3 nodes per shard"},
		},
		{
			name:          "2 shards default 1 replica",
			tags:          map[string]string{"shardCount": "2"},
			wantCompute:   2 * 0.555 * 730,
			wantDetailSub: []string{"2 shards", "2 nodes per shard", "default"},
		},
		{
			name:           "1 shard 2 replicas via replicasPerPrimary",
			tags:           map[string]string{"replicasPerPrimary": "2"},
			wantCompute:    0.555 * 730,
			wantAdditional: 0.277 * 730,
			wantDetailSub:  []string{"1 shard", "3 nodes per shard", "default"},
		},
		{
			name:           "3 shards 3 replicas via replicasPerMaster",
			tags:           map[string]string{"shardCount": "3", "replicasPerMaster": "3"},
			wantCompute:    3 * 0.555 * 730,
			wantAdditional: 3 * 2 * 0.277 * 730,
			wantDetailSub:  []string{"3 shards", "4 nodes per shard"},
		},
		{
			name:           "both replica fields set and equal",
			tags:           map[string]string{"shardCount": "2", "replicasPerPrimary": "2", "replicasPerMaster": "2"},
			wantCompute:    2 * 0.555 * 730,
			wantAdditional: 2 * 0.277 * 730,
			wantDetailSub:  []string{"2 shards", "3 nodes per shard"},
		},
		{
			name:           "max bounds 30 shards 3 replicas",
			tags:           map[string]string{"shardCount": "30", "replicasPerPrimary": "3"},
			wantCompute:    30 * 0.555 * 730,
			wantAdditional: 30 * 2 * 0.277 * 730,
			wantDetailSub:  []string{"30 shards", "4 nodes per shard"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "cache/Redis",
				Region:       "eastus",
				Sku:          "P1",
				Tags:         tt.tags,
			}
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: desc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			wantTotal := tt.wantCompute + tt.wantAdditional
			if math.Abs(resp.GetCostPerMonth()-wantTotal) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), wantTotal)
			}
			bd := resp.GetCostBreakdown()
			if math.Abs(bd[breakdownCompute]-tt.wantCompute) > 1e-9 {
				t.Fatalf("compute = %v, want %v", bd[breakdownCompute], tt.wantCompute)
			}
			if tt.wantAdditional > 0 {
				if len(bd) != 2 || math.Abs(bd["additional_replicas"]-tt.wantAdditional) > 1e-9 {
					t.Fatalf("breakdown = %v, want additional_replicas=%v", bd, tt.wantAdditional)
				}
			} else if len(bd) != 1 {
				t.Fatalf("breakdown = %v, want compute only", bd)
			}
			for _, sub := range tt.wantDetailSub {
				if !strings.Contains(resp.GetBillingDetail(), sub) {
					t.Fatalf("billing_detail = %q, missing %q", resp.GetBillingDetail(), sub)
				}
			}
			// PricingSpec rate * 730 must equal projected monthly cost.
			specResp, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
				Resource: desc,
			})
			if err != nil {
				t.Fatalf("GetPricingSpec() error = %v", err)
			}
			spec := specResp.GetSpec()
			if spec.GetBillingMode() != billingModePerHour || spec.GetUnit() != specUnitHourName {
				t.Fatalf("spec = %s/%s, want per_hour/hour", spec.GetBillingMode(), spec.GetUnit())
			}
			if math.Abs(spec.GetRatePerUnit()*pluginsdk.HoursPerMonth-resp.GetCostPerMonth()) > 1e-9 {
				t.Fatalf("spec rate*730 = %v, want %v",
					spec.GetRatePerUnit()*pluginsdk.HoursPerMonth, resp.GetCostPerMonth())
			}
		})
	}
}

func TestRedisCache_InputShapes_AllFormsAccepted(t *testing.T) {
	t.Parallel()

	calc, _ := newRedisFixtureCalc(t, redisCacheEastUSFixture())

	nativeC0Attrs, err := structpb.NewStruct(map[string]any{
		"sku": map[string]any{"name": "Standard", "family": "C", "capacity": 0},
	})
	if err != nil {
		t.Fatalf("attrs: %v", err)
	}
	classicC0Attrs, err := structpb.NewStruct(map[string]any{
		"skuName": "Basic", "family": "C", "capacity": 0,
	})
	if err != nil {
		t.Fatalf("attrs: %v", err)
	}
	nativeP1Attrs, err := structpb.NewStruct(map[string]any{
		"sku":                map[string]any{"name": "Premium", "family": "P", "capacity": 1},
		"shardCount":         2,
		"replicasPerPrimary": 2,
	})
	if err != nil {
		t.Fatalf("attrs: %v", err)
	}

	cases := []struct {
		name        string
		desc        *finfocusv1.ResourceDescriptor
		estType     string
		estAttrs    map[string]any
		wantMonthly float64
	}{
		{
			name: "canonical space full size",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "CACHE/REDIS", Region: "eastus", Sku: "Standard C1",
			},
			estType:     "cache/Redis",
			estAttrs:    map[string]any{"location": "eastus", "sku": "Standard C1"},
			wantMonthly: 0.138 * 730,
		},
		{
			name: "classic tags capacity 0 Basic C0",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure:redis/cache:Cache", Region: "eastus",
				Tags: map[string]string{"skuName": "Basic", "family": "C", "capacity": "0"},
			},
			estType:     "azure:redis/cache:Cache",
			estAttrs:    map[string]any{"location": "eastus", "skuName": "Basic", "family": "C", "capacity": 0},
			wantMonthly: 0.022 * 730,
		},
		{
			name: "classic attributes capacity 0 Basic C0",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "AZURE:REDIS/CACHE:CACHE", Region: "eastus",
				Attributes: classicC0Attrs,
			},
			estType:     "AZURE:REDIS/CACHE:CACHE",
			estAttrs:    map[string]any{"location": "eastus", "skuName": "Basic", "family": "C", "capacity": 0},
			wantMonthly: 0.022 * 730,
		},
		{
			name: "native cache:Redis attributes Standard C0",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure-native", ResourceType: "azure-native:cache:Redis", Region: "eastus",
				Attributes: nativeC0Attrs,
			},
			estType: "azure-native:cache:Redis",
			estAttrs: map[string]any{
				"location": "eastus",
				"sku":      map[string]any{"name": "Standard", "family": "C", "capacity": 0},
			},
			wantMonthly: 0.055 * 730,
		},
		{
			name: "native redis:Redis dotted tags without optional family",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure-native:redis:Redis", Region: "eastus",
				Tags: map[string]string{"sku.name": "Standard", "sku.capacity": "1"},
			},
			estType:     "azure-native:redis:Redis",
			estAttrs:    map[string]any{"location": "eastus", "sku.name": "Standard", "sku.capacity": 1},
			wantMonthly: 0.138 * 730,
		},
		{
			name: "bare tier in Sku with capacity in tags",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "Standard",
				Tags: map[string]string{"capacity": "2"},
			},
			estType:     "cache/Redis",
			estAttrs:    map[string]any{"location": "eastus", "sku": "Standard", "capacity": 2},
			wantMonthly: 0.225 * 730,
		},
		{
			name: "native Premium attributes with shards and replicas numbers",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure-native:cache:Redis", Region: "eastus",
				Attributes: nativeP1Attrs,
			},
			estType: "azure-native:cache:Redis",
			estAttrs: map[string]any{
				"location":           "eastus",
				"sku":                map[string]any{"name": "Premium", "family": "P", "capacity": 1},
				"shardCount":         2,
				"replicasPerPrimary": 2,
			},
			wantMonthly: 2 * (0.555 + 0.277) * 730,
		},
		{
			name: "short P1 in sku tag",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus",
				Tags: map[string]string{"sku": "P1"},
			},
			estType:     "cache/Redis",
			estAttrs:    map[string]any{"location": "eastus", "sku": "P1"},
			wantMonthly: 0.555 * 730,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()

			proj, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: tt.desc})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if math.Abs(proj.GetCostPerMonth()-tt.wantMonthly) > 1e-9 {
				t.Fatalf("projected = %v, want %v", proj.GetCostPerMonth(), tt.wantMonthly)
			}

			estStruct, err := structpb.NewStruct(tt.estAttrs)
			if err != nil {
				t.Fatalf("estStruct: %v", err)
			}
			est, err := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: tt.estType,
				Attributes:   estStruct,
			})
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if math.Abs(est.GetCostMonthly()-tt.wantMonthly) > 1e-9 {
				t.Fatalf("estimate = %v, want %v", est.GetCostMonthly(), tt.wantMonthly)
			}

			act, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{Resource: tt.desc})
			if err != nil {
				t.Fatalf("GetActualCost() error = %v", err)
			}
			if math.Abs(act.GetResults()[0].GetCost()-tt.wantMonthly) > 1e-9 {
				t.Fatalf("actual = %v, want %v", act.GetResults()[0].GetCost(), tt.wantMonthly)
			}

			sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: tt.desc})
			if err != nil || !sup.GetSupported() {
				t.Fatalf("Supports() = %v, %v, want supported", sup.GetSupported(), err)
			}

			dr, err := calc.HandleDryRun(ctx, &finfocusv1.DryRunRequest{Resource: tt.desc})
			if err != nil || !dr.GetResourceTypeSupported() || !dr.GetConfigurationValid() {
				t.Fatalf("DryRun() supported=%v valid=%v errs=%v err=%v",
					dr.GetResourceTypeSupported(), dr.GetConfigurationValid(), dr.GetConfigurationErrors(), err)
			}
		})
	}
}

func TestRedisCache_AllRPCs_RefuseInvalidInputsWithoutHTTP(t *testing.T) {
	t.Parallel()

	calc, hits := newRedisFixtureCalc(t, redisCacheEastUSFixture())

	noNameObj, _ := structpb.NewStruct(map[string]any{
		"sku": map[string]any{"family": "C", "capacity": 1},
	})
	capOnlyObj, _ := structpb.NewStruct(map[string]any{
		"sku": map[string]any{"capacity": 1},
	})

	tests := []struct {
		name       string
		desc       *finfocusv1.ResourceDescriptor
		estAttrs   map[string]any
		wantSubstr string
	}{
		{
			name: "ambiguous C1 alone",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "C1",
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "C1"},
			wantSubstr: "ambiguous",
		},
		{
			name: "missing tier with capacity",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus",
				Tags: map[string]string{"capacity": "1"},
			},
			estAttrs:   map[string]any{"location": "eastus", "capacity": 1},
			wantSubstr: "sku",
		},
		{
			name: "missing tier in native sku object without name",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure-native:cache:Redis", Region: "eastus",
				Attributes: noNameObj,
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": map[string]any{"family": "C", "capacity": 1}},
			wantSubstr: "sku",
		},
		{
			name: "missing tier in single-field capacity sku object",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure-native:cache:Redis", Region: "eastus",
				Attributes: capOnlyObj,
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": map[string]any{"capacity": 1}},
			wantSubstr: "sku",
		},
		{
			name: "missing capacity with bare tier",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "Standard",
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Standard"},
			wantSubstr: "sku.capacity",
		},
		{
			name: "family disagrees with Basic tier",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "Basic",
				Tags: map[string]string{"family": "P", "capacity": "1"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Basic", "family": "P", "capacity": 1},
			wantSubstr: "family",
		},
		{
			name: "family disagrees with Premium tier",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "Premium",
				Tags: map[string]string{"family": "C", "capacity": "1"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Premium", "family": "C", "capacity": 1},
			wantSubstr: "family",
		},
		{
			name: "C capacity out of range 7",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "Standard_C7",
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Standard_C7"},
			wantSubstr: "capacity",
		},
		{
			name: "P capacity 0 invalid",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "P0",
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "P0"},
			wantSubstr: "capacity",
		},
		{
			name: "P capacity 6 invalid",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "Premium",
				Tags: map[string]string{"family": "P", "capacity": "6"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Premium", "family": "P", "capacity": 6},
			wantSubstr: "capacity",
		},
		{
			name: "4 replicas exceeds max 3",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "P1",
				Tags: map[string]string{"replicasPerPrimary": "4"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "P1", "replicasPerPrimary": 4},
			wantSubstr: "replica",
		},
		{
			name: "both replica fields set and different",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "P1",
				Tags: map[string]string{"replicasPerPrimary": "1", "replicasPerMaster": "2"},
			},
			estAttrs: map[string]any{
				"location":           "eastus",
				"sku":                "P1",
				"replicasPerPrimary": 1,
				"replicasPerMaster":  2,
			},
			wantSubstr: "replica",
		},
		{
			name: "shards above 30 invalid",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "P1",
				Tags: map[string]string{"shardCount": "31"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "P1", "shardCount": 31},
			wantSubstr: "shardCount",
		},
		{
			name: "shards above 0 on Standard invalid",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "Standard_C1",
				Tags: map[string]string{"shardCount": "1"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Standard_C1", "shardCount": 1},
			wantSubstr: "shard",
		},
		{
			name: "shards above 0 on Basic invalid",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "Basic_C1",
				Tags: map[string]string{"shardCount": "2"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Basic_C1", "shardCount": 2},
			wantSubstr: "shard",
		},
		{
			name: "replicas above 1 on Standard invalid",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "Standard_C1",
				Tags: map[string]string{"replicasPerPrimary": "2"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Standard_C1", "replicasPerPrimary": 2},
			wantSubstr: "replica",
		},
		{
			name: "replicas above 1 on Basic invalid",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "Basic_C1",
				Tags: map[string]string{"replicasPerMaster": "2"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Basic_C1", "replicasPerMaster": 2},
			wantSubstr: "replica",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()

			_, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: tt.desc})
			assertInvalidArgument(t, err, tt.wantSubstr)

			_, err = calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{Resource: tt.desc})
			assertInvalidArgument(t, err, tt.wantSubstr)

			_, err = calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: tt.desc})
			assertInvalidArgument(t, err, tt.wantSubstr)

			estStruct, err := structpb.NewStruct(tt.estAttrs)
			if err != nil {
				t.Fatalf("estStruct: %v", err)
			}
			_, err = calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: tt.desc.GetResourceType(),
				Attributes:   estStruct,
			})
			assertInvalidArgument(t, err, tt.wantSubstr)

			sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: tt.desc})
			if err != nil || sup.GetSupported() {
				t.Fatalf("Supports() = %v, %v, want unsupported", sup.GetSupported(), err)
			}

			dr, err := calc.HandleDryRun(ctx, &finfocusv1.DryRunRequest{Resource: tt.desc})
			if err != nil || !dr.GetResourceTypeSupported() || dr.GetConfigurationValid() {
				t.Fatalf("DryRun() supported=%v valid=%v err=%v, want supported+invalid",
					dr.GetResourceTypeSupported(), dr.GetConfigurationValid(), err)
			}
		})
	}
	t.Cleanup(func() {
		if got := hits.Load(); got != 0 {
			t.Errorf("expected 0 HTTP requests on invalid inputs, got %d", got)
		}
	})
}

func TestRedisCache_DryRun_NamesMissingSkuAndCapacity(t *testing.T) {
	t.Parallel()

	calc := newDryRunCalc(t)

	// Missing both tier and capacity.
	resp, err := calc.HandleDryRun(context.Background(), &finfocusv1.DryRunRequest{
		Resource: &finfocusv1.ResourceDescriptor{ResourceType: "cache/Redis"},
	})
	if err != nil {
		t.Fatalf("DryRun() error = %v", err)
	}
	if !resp.GetResourceTypeSupported() || resp.GetConfigurationValid() {
		t.Fatalf("supported=%v valid=%v", resp.GetResourceTypeSupported(), resp.GetConfigurationValid())
	}
	joined := strings.Join(resp.GetConfigurationErrors(), " ")
	for _, field := range []string{"region", "sku", "sku.capacity"} {
		if !strings.Contains(joined, field) {
			t.Fatalf("configuration_errors %q missing %q", joined, field)
		}
	}

	// Bare tier without capacity.
	resp2, err := calc.HandleDryRun(context.Background(), &finfocusv1.DryRunRequest{
		Resource: &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: "azure-native:cache:Redis",
			Region:       "eastus",
			Sku:          "Standard",
		},
	})
	if err != nil {
		t.Fatalf("DryRun() error = %v", err)
	}
	joined2 := strings.Join(resp2.GetConfigurationErrors(), " ")
	if resp2.GetConfigurationValid() || !strings.Contains(joined2, "sku.capacity") {
		t.Fatalf("valid=%v errors=%q, want invalid naming sku.capacity", resp2.GetConfigurationValid(), joined2)
	}
}

func TestRedisCache_Errors_NoGlobalFallbackAmbiguityCurrencyNotFound(t *testing.T) {
	t.Parallel()

	t.Run("no Global fallback on empty page", func(t *testing.T) {
		t.Parallel()
		calc, hits := newRedisFixtureCalc(t, []azureclient.PriceItem{})
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "Standard_C1",
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
		msg := status.Convert(err).Message()
		if !strings.Contains(msg, "Standard_C1") || !strings.Contains(msg, "eastus") {
			t.Fatalf("message = %q, want size and region", msg)
		}
		if hits.Load() != 1 {
			t.Fatalf("hits = %d, want 1 (no Global fallback)", hits.Load())
		}
	})

	t.Run("ambiguous price rows", func(t *testing.T) {
		t.Parallel()
		items := []azureclient.PriceItem{
			{
				ServiceName: "Redis Cache", ProductName: "Azure Redis Cache Standard",
				SkuName: "C1", MeterName: "C1 Cache", UnitOfMeasure: "1 Hour",
				Type: "Consumption", CurrencyCode: "USD", RetailPrice: 0.138,
			},
			{
				ServiceName: "Redis Cache", ProductName: "Azure Redis Cache Standard",
				SkuName: "C1", MeterName: "C1 Cache", UnitOfMeasure: "1 Hour",
				Type: "Consumption", CurrencyCode: "USD", RetailPrice: 0.199,
			},
		}
		calc, _ := newRedisFixtureCalc(t, items)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "Standard_C1",
			},
		})
		assertInvalidArgument(t, err, "ambiguous")
	})

	t.Run("mixed currency between pair and additional replica", func(t *testing.T) {
		t.Parallel()
		items := []azureclient.PriceItem{
			{
				ServiceName: "Redis Cache", ProductName: "Azure Redis Cache Premium",
				SkuName: "P1", MeterName: "P1 Cache", UnitOfMeasure: "1 Hour",
				Type: "Consumption", CurrencyCode: "USD", RetailPrice: 0.555,
			},
			{
				ServiceName: "Redis Cache", ProductName: "Azure Redis Cache Premium",
				SkuName: "P1", MeterName: "P1 Cache Instance", UnitOfMeasure: "1 Hour",
				Type: "Consumption", CurrencyCode: "EUR", RetailPrice: 0.25,
			},
		}
		calc, _ := newRedisFixtureCalc(t, items)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "P1",
				Tags: map[string]string{"replicasPerPrimary": "2"},
			},
		})
		assertInvalidArgument(t, err, "currenc")
	})
}

func TestEstimateCost_RedisCache_UnknownInputsRefusedByName(t *testing.T) {
	t.Parallel()

	calc, hits := newRedisFixtureCalc(t, redisCacheEastUSFixture())
	unk := pulumiUnknownValue

	tests := []struct {
		name      string
		attrs     map[string]any
		wantField string
	}{
		{"location", map[string]any{"location": unk, "sku": "Standard_C1"}, "location"},
		{"region", map[string]any{"region": unk, "sku": "Standard_C1"}, "region"},
		{"sku", map[string]any{"location": "eastus", "sku": unk}, "sku"},
		{"vmSize", map[string]any{"location": "eastus", "vmSize": unk}, "vmSize"},
		{"armSkuName", map[string]any{"location": "eastus", "armSkuName": unk}, "armSkuName"},
		{"disk_type", map[string]any{"location": "eastus", "disk_type": unk}, "disk_type"},
		{"diskType", map[string]any{"location": "eastus", "diskType": unk}, "diskType"},
		{"skuName", map[string]any{"location": "eastus", "skuName": unk, "capacity": 1}, "skuName"},
		{
			"sku.name",
			map[string]any{"location": "eastus", "sku": map[string]any{"name": unk, "capacity": 1}},
			"sku.name",
		},
		{"family", map[string]any{"location": "eastus", "skuName": "Standard", "family": unk, "capacity": 1}, "family"},
		{
			"sku.family",
			map[string]any{
				"location": "eastus",
				"sku":      map[string]any{"name": "Standard", "family": unk, "capacity": 1},
			},
			"sku.family",
		},
		{"capacity", map[string]any{"location": "eastus", "skuName": "Standard", "capacity": unk}, "capacity"},
		{
			"sku.capacity",
			map[string]any{"location": "eastus", "sku": map[string]any{"name": "Standard", "capacity": unk}},
			"sku.capacity",
		},
		{"shardCount", map[string]any{"location": "eastus", "sku": "P1", "shardCount": unk}, "shardCount"},
		{
			"replicasPerPrimary",
			map[string]any{"location": "eastus", "sku": "P1", "replicasPerPrimary": unk},
			"replicasPerPrimary",
		},
		{
			"replicasPerMaster",
			map[string]any{"location": "eastus", "sku": "P1", "replicasPerMaster": unk},
			"replicasPerMaster",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st, err := structpb.NewStruct(tt.attrs)
			if err != nil {
				t.Fatalf("struct: %v", err)
			}
			_, err = calc.EstimateCost(context.Background(), &finfocusv1.EstimateCostRequest{
				ResourceType: "azure-native:cache:Redis",
				Attributes:   st,
			})
			assertInvalidArgument(t, err, tt.wantField)
		})
	}
	t.Cleanup(func() {
		if hits.Load() != 0 {
			t.Errorf("expected 0 HTTP hits for unknown inputs, got %d", hits.Load())
		}
	})

	t.Run("unpriced unknown still prices", func(t *testing.T) {
		t.Parallel()
		okCalc, _ := newRedisFixtureCalc(t, redisCacheEastUSFixture())
		okStruct, err := structpb.NewStruct(map[string]any{
			"location": "eastus",
			"sku":      map[string]any{"name": "Standard", "family": "C", "capacity": 1},
			"subnetId": unk,
		})
		if err != nil {
			t.Fatalf("struct: %v", err)
		}
		resp, err := okCalc.EstimateCost(context.Background(), &finfocusv1.EstimateCostRequest{
			ResourceType: "azure-native:cache:Redis",
			Attributes:   okStruct,
		})
		if err != nil {
			t.Fatalf("EstimateCost with unpriced unknown error = %v", err)
		}
		if math.Abs(resp.GetCostMonthly()-0.138*730) > 1e-9 {
			t.Fatalf("cost = %v, want %v", resp.GetCostMonthly(), 0.138*730)
		}
	})
}

func TestRedisAndRegistry_NearMissTokens_StayUnimplemented(t *testing.T) {
	t.Parallel()

	calc, hits := newRedisFixtureCalc(t, redisCacheEastUSFixture())

	nearMisses := []string{
		"azure:redis/enterpriseCluster:EnterpriseCluster",
		"azure:redis/enterpriseDatabase:EnterpriseDatabase",
		"azure:redis/firewallRule:FirewallRule",
		"azure:redis/linkedServer:LinkedServer",
		"azure-native:cache:Database",
		"azure-native:cache:FirewallRule",
		"azure:managedredis/geoReplication:GeoReplication",
		"azure:containerservice/registryTask:RegistryTask",
		"azure-native:containerregistry:Replication",
	}

	attrs, _ := structpb.NewStruct(map[string]any{"location": "eastus", "sku": "Standard_C1"})

	for _, token := range nearMisses {
		t.Run(token, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			desc := &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: token, Region: "eastus", Sku: "Standard_C1",
			}

			if _, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{
				Resource: desc,
			}); status.Code(err) != codes.Unimplemented {
				t.Fatalf("GetProjectedCost code = %s, want Unimplemented", status.Code(err))
			}
			if _, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
				Resource: desc,
			}); status.Code(err) != codes.Unimplemented {
				t.Fatalf("GetActualCost code = %s, want Unimplemented", status.Code(err))
			}
			if _, err := calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{
				Resource: desc,
			}); status.Code(err) != codes.Unimplemented {
				t.Fatalf("GetPricingSpec code = %s, want Unimplemented", status.Code(err))
			}
			if _, err := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: token, Attributes: attrs,
			}); status.Code(err) != codes.Unimplemented {
				t.Fatalf("EstimateCost code = %s, want Unimplemented", status.Code(err))
			}
			if sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{
				Resource: desc,
			}); err != nil || sup.GetSupported() {
				t.Fatalf("Supports = %v, %v, want unsupported", sup.GetSupported(), err)
			}
			if dr, err := calc.HandleDryRun(ctx, &finfocusv1.DryRunRequest{
				Resource: desc,
			}); err != nil || dr.GetResourceTypeSupported() {
				t.Fatalf("DryRun supported = %v, %v, want false", dr.GetResourceTypeSupported(), err)
			}
		})
	}
	t.Cleanup(func() {
		if hits.Load() != 0 {
			t.Errorf("expected 0 HTTP hits for near-miss tokens, got %d", hits.Load())
		}
	})
}

func TestRedisCache_GetActualCost_FocusAndTagOnlyPath(t *testing.T) {
	t.Parallel()

	calc, _ := newRedisFixtureCalc(t, redisCacheEastUSFixture())
	calc.SetBillingAccountID("ba-redis-test")
	ctx := context.Background()

	// Single-meter Standard C1 via tag-only path (no Resource descriptor).
	resp, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
		Tags: map[string]string{
			"resource_type": "cache/Redis",
			"region":        "eastus",
			"sku":           "Standard_C1",
		},
	})
	if err != nil {
		t.Fatalf("GetActualCost(tag-only) error = %v", err)
	}
	rec := resp.GetResults()[0].GetFocusRecord()
	if rec == nil {
		t.Fatal("focus_record is nil")
	}
	if rec.GetServiceName() != "Azure Cache for Redis" ||
		rec.GetServiceCategory() != finfocusv1.FocusServiceCategory_FOCUS_SERVICE_CATEGORY_DATABASE ||
		rec.GetServiceSubcategory() != "Caching" {
		t.Fatalf("FOCUS service = %q / %s / %q",
			rec.GetServiceName(), rec.GetServiceCategory(), rec.GetServiceSubcategory())
	}
	if rec.GetPricingUnit() != focusUnitHours || math.Abs(rec.GetListUnitPrice()-0.138) > 1e-9 {
		t.Fatalf("FOCUS basis unit=%q price=%v, want Hours/0.138", rec.GetPricingUnit(), rec.GetListUnitPrice())
	}

	// Multi-meter Premium P1 with extra replicas uses window basis with unset unit price.
	resp2, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
		Resource: &finfocusv1.ResourceDescriptor{
			Provider: "azure", ResourceType: "cache/Redis", Region: "eastus", Sku: "P1",
			Tags: map[string]string{"shardCount": "2", "replicasPerPrimary": "2"},
		},
	})
	if err != nil {
		t.Fatalf("GetActualCost(multi-meter) error = %v", err)
	}
	rec2 := resp2.GetResults()[0].GetFocusRecord()
	if rec2 == nil || rec2.GetPricingUnit() != focusUnitHours || rec2.GetListUnitPrice() != 0 {
		t.Fatalf("multi-meter FOCUS rec=%v, want Hours/0", rec2)
	}
}

func TestMapDescriptorToQuery_RedisAndRegistry_FiltersByProduct(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		resourceType, sku, service, product string
	}{
		{"cache/Redis", "Basic_C0", "Redis Cache", "Azure Redis Cache Basic"},
		{"cache/Redis", "Standard_C1", "Redis Cache", "Azure Redis Cache Standard"},
		{"cache/Redis", "P1", "Redis Cache", "Azure Redis Cache Premium"},
		{"cache/ManagedRedis", "Balanced_B10", "Redis Cache", "Azure Managed Redis - Balanced"},
		{"cache/ManagedRedis", "FlashOptimized_A250", "Redis Cache", "Azure Managed Redis - Flash Optimized"},
		{"containerregistry/Registry", "Premium", "Container Registry", "Container Registry"},
	} {
		t.Run(tc.resourceType+"/"+tc.sku, func(t *testing.T) {
			t.Parallel()

			query, err := MapDescriptorToQuery(&finfocusv1.ResourceDescriptor{
				Provider: providerAzure, ResourceType: tc.resourceType, Region: "eastus", Sku: tc.sku,
			})
			if err != nil {
				t.Fatalf("MapDescriptorToQuery() error = %v", err)
			}
			if query.ServiceName != tc.service || query.ProductName != tc.product ||
				query.ArmRegionName != "eastus" || query.ArmSkuName != "" {
				t.Fatalf("query = %+v, want service %q, product %q, no ArmSkuName", query, tc.service, tc.product)
			}
		})
	}
}

func TestRedisCache_SnakeCaseShardCount_ReadLikeShardCount(t *testing.T) {
	t.Parallel()

	resource := &finfocusv1.ResourceDescriptor{
		Provider: providerAzure, ResourceType: "cache/Redis", Region: "eastus", Sku: "P1",
		Tags: map[string]string{"shard_count": "3"},
	}
	spec, err := resolveRedisCacheSpec(resource)
	if err != nil || spec.shards != 3 {
		t.Fatalf("resolveRedisCacheSpec() shards = %d, error = %v, want 3", spec.shards, err)
	}

	attrs, err := structpb.NewStruct(map[string]any{"shard_count": pulumiUnknownValue})
	if err != nil {
		t.Fatal(err)
	}
	err = refuseUnknownEstimateInputs(kindRedisCache, attrs)
	if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "shard_count") {
		t.Fatalf("refuseUnknownEstimateInputs() error = %v, want InvalidArgument naming shard_count", err)
	}
}
