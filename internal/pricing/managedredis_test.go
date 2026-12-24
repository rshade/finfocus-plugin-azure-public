package pricing

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

func managedRedisEastUSFixture() []azureclient.PriceItem {
	items := redisCacheEastUSFixture()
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
	return append(items,
		row("Azure Managed Redis - Balanced", "B0", "B0 Cache Instance",
			"Azure_Managed_Redis_Balanced_B0", 0.016),
		row("Azure Managed Redis - Balanced", "B100", "B100 Cache Instance",
			"Azure_Managed_Redis_Balanced_B100", 2.496),
		row("Azure Managed Redis - Memory Optimized", "M100", "M100 Cache Instance",
			"Azure_Managed_Redis_Memory_Optimized_M100", 1.724),
		row("Azure Managed Redis - Compute Optimized", "X1", "X1 Cache Instance",
			"Azure_Managed_Redis_Compute_Optimized_X1", 0.146),
		row("Azure Managed Redis - Flash Optimized", "A500", "A500 Cache Instance",
			"Azure_Managed_Redis_Flash_Optimized_A500", 3.12),
	)
}

func TestGetProjectedCost_ManagedRedis_AllFamiliesAndHA(t *testing.T) {
	t.Parallel()

	calc, _ := newRedisFixtureCalc(t, managedRedisEastUSFixture())

	tests := []struct {
		name          string
		sku           string
		tags          map[string]string
		wantNodePrice float64
		wantNodes     int
		wantDefault   bool
	}{
		{"Balanced B0 default HA", "Balanced_B0", nil, 0.016, 2, true},
		{"Balanced B10 default HA", "Balanced_B10", nil, 0.315, 2, true},
		{"MemoryOptimized M10 default HA", "MemoryOptimized_M10", nil, 0.216, 2, true},
		{"ComputeOptimized X10 default HA", "ComputeOptimized_X10", nil, 0.583, 2, true},
		{"FlashOptimized A250 default HA", "FlashOptimized_A250", nil, 1.56, 2, true},
		{"classic HA disabled", "Balanced_B10", map[string]string{"highAvailabilityEnabled": "false"}, 0.315, 1, false},
		{
			"classic HA enabled explicit",
			"Balanced_B10",
			map[string]string{"highAvailabilityEnabled": "true"},
			0.315,
			2,
			false,
		},
		{
			"native HA Disabled",
			"MemoryOptimized_M10",
			map[string]string{"highAvailability": "Disabled"},
			0.216,
			1,
			false,
		},
		{"native HA Enabled explicit", "ComputeOptimized_X10",
			map[string]string{"highAvailability": "Enabled"}, 0.583, 2, false},
		{"native sku.capacity ignored", "Balanced_B10",
			map[string]string{"sku.capacity": "4", "highAvailability": "Disabled"}, 0.315, 1, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "cache/ManagedRedis",
				Region:       "eastus",
				Sku:          tt.sku,
				Tags:         tt.tags,
			}
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: desc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost(%s) error = %v", tt.sku, err)
			}
			wantMonthly := float64(tt.wantNodes) * tt.wantNodePrice * pluginsdk.HoursPerMonth
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), wantMonthly)
			}
			bd := resp.GetCostBreakdown()
			wantNodeMonthly := tt.wantNodePrice * pluginsdk.HoursPerMonth
			if tt.wantNodes == 2 {
				if len(bd) != 2 ||
					math.Abs(bd[breakdownCompute]-wantNodeMonthly) > 1e-9 ||
					math.Abs(bd["high_availability"]-wantNodeMonthly) > 1e-9 {
					t.Fatalf("breakdown = %v, want compute=%v and high_availability=%v",
						bd, wantNodeMonthly, wantNodeMonthly)
				}
			} else {
				if len(bd) != 1 || math.Abs(bd[breakdownCompute]-wantNodeMonthly) > 1e-9 {
					t.Fatalf("breakdown = %v, want compute=%v only", bd, wantNodeMonthly)
				}
			}

			detail := resp.GetBillingDetail()
			if tt.wantNodes == 2 && !strings.Contains(detail, "2 nodes") {
				t.Fatalf("billing_detail = %q, want 2 nodes", detail)
			}
			if tt.wantNodes == 1 && !strings.Contains(detail, "1 node") {
				t.Fatalf("billing_detail = %q, want 1 node", detail)
			}
			if tt.wantDefault && !strings.Contains(detail, "default") {
				t.Fatalf("billing_detail = %q, want default note when HA unset", detail)
			}
			if !tt.wantDefault && strings.Contains(detail, "default") {
				t.Fatalf("billing_detail = %q, unexpected default note when HA explicit", detail)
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
				t.Fatalf("spec rate*730 = %v, projected = %v",
					spec.GetRatePerUnit()*pluginsdk.HoursPerMonth, resp.GetCostPerMonth())
			}
		})
	}
}

func TestManagedRedis_InputShapes_AllTokensAndAttributes(t *testing.T) {
	t.Parallel()

	calc, _ := newRedisFixtureCalc(t, managedRedisEastUSFixture())

	nativeAttrs, _ := structpb.NewStruct(map[string]any{
		"sku":              map[string]any{"name": "Balanced_B10", "capacity": 2},
		"highAvailability": "Disabled",
	})
	classicAttrs, _ := structpb.NewStruct(map[string]any{
		"skuName":                 "MemoryOptimized_M10",
		"highAvailabilityEnabled": false,
	})

	cases := []struct {
		name        string
		desc        *finfocusv1.ResourceDescriptor
		estType     string
		estAttrs    map[string]any
		wantMonthly float64
	}{
		{
			name: "classic ManagedRedis token with bool false in attributes",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure:managedredis/managedRedis:ManagedRedis",
				Region: "eastus", Attributes: classicAttrs,
			},
			estType: "AZURE:MANAGEDREDIS/MANAGEDREDIS:MANAGEDREDIS",
			estAttrs: map[string]any{
				"location":                "eastus",
				"skuName":                 "MemoryOptimized_M10",
				"highAvailabilityEnabled": false,
			},
			wantMonthly: 0.216 * 730,
		},
		{
			name: "native cache:RedisEnterprise with capacity ignored",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure-native", ResourceType: "azure-native:cache:RedisEnterprise",
				Region: "eastus", Attributes: nativeAttrs,
			},
			estType: "azure-native:cache:RedisEnterprise",
			estAttrs: map[string]any{
				"location":         "eastus",
				"sku":              map[string]any{"name": "Balanced_B10", "capacity": 2},
				"highAvailability": "Disabled",
			},
			wantMonthly: 0.315 * 730,
		},
		{
			name: "native redisenterprise:RedisEnterprise default HA",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "AZURE-NATIVE:REDISENTERPRISE:REDISENTERPRISE",
				Region: "eastus", Tags: map[string]string{"sku.name": "FlashOptimized_A250"},
			},
			estType:     "azure-native:redisenterprise:RedisEnterprise",
			estAttrs:    map[string]any{"location": "eastus", "sku.name": "FlashOptimized_A250"},
			wantMonthly: 2 * 1.56 * 730,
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
			estStruct, _ := structpb.NewStruct(tt.estAttrs)
			est, err := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: tt.estType, Attributes: estStruct,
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
				t.Fatalf("Supports = %v, %v", sup.GetSupported(), err)
			}
			dr, err := calc.HandleDryRun(ctx, &finfocusv1.DryRunRequest{Resource: tt.desc})
			if err != nil || !dr.GetResourceTypeSupported() || !dr.GetConfigurationValid() {
				t.Fatalf("DryRun supported=%v valid=%v errs=%v",
					dr.GetResourceTypeSupported(), dr.GetConfigurationValid(), dr.GetConfigurationErrors())
			}
		})
	}
}

func TestManagedRedis_AllRPCs_RefuseEnterpriseMismatchAndBadHA(t *testing.T) {
	t.Parallel()

	calc, hits := newRedisFixtureCalc(t, managedRedisEastUSFixture())

	capOnlyObj, _ := structpb.NewStruct(map[string]any{
		"sku": map[string]any{"capacity": 2},
	})

	tests := []struct {
		name       string
		desc       *finfocusv1.ResourceDescriptor
		estAttrs   map[string]any
		wantSubstr string
	}{
		{
			name: "Enterprise E10 on classic ManagedRedis",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/ManagedRedis", Region: "eastus", Sku: "Enterprise_E10",
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Enterprise_E10"},
			wantSubstr: "Enterprise",
		},
		{
			name: "Enterprise E10 on native RedisEnterprise",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure-native", ResourceType: "azure-native:cache:RedisEnterprise",
				Region: "eastus", Tags: map[string]string{"sku.name": "Enterprise_E10"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": map[string]any{"name": "Enterprise_E10"}},
			wantSubstr: "Enterprise",
		},
		{
			name: "EnterpriseFlash F300 refused",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure-native:redisenterprise:RedisEnterprise",
				Region: "eastus", Tags: map[string]string{"sku.name": "EnterpriseFlash_F300"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku.name": "EnterpriseFlash_F300"},
			wantSubstr: "Enterprise",
		},
		{
			name: "tier and size letter disagree Balanced_M10",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/ManagedRedis", Region: "eastus", Sku: "Balanced_M10",
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Balanced_M10"},
			wantSubstr: "Balanced_M10",
		},
		{
			name: "tier and size letter disagree FlashOptimized_B10",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/ManagedRedis", Region: "eastus", Sku: "FlashOptimized_B10",
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "FlashOptimized_B10"},
			wantSubstr: "FlashOptimized_B10",
		},
		{
			name: "invalid highAvailabilityEnabled value",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/ManagedRedis", Region: "eastus", Sku: "Balanced_B10",
				Tags: map[string]string{"highAvailabilityEnabled": "yes"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Balanced_B10", "highAvailabilityEnabled": "yes"},
			wantSubstr: "highAvailabilityEnabled",
		},
		{
			name: "invalid native highAvailability value",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/ManagedRedis", Region: "eastus", Sku: "Balanced_B10",
				Tags: map[string]string{"highAvailability": "ZoneRedundant"},
			},
			estAttrs: map[string]any{
				"location":         "eastus",
				"sku":              "Balanced_B10",
				"highAvailability": "ZoneRedundant",
			},
			wantSubstr: "highAvailability",
		},
		{
			name: "classic and native HA disagree",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/ManagedRedis", Region: "eastus", Sku: "Balanced_B10",
				Tags: map[string]string{"highAvailabilityEnabled": "true", "highAvailability": "Disabled"},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": "Balanced_B10",
				"highAvailabilityEnabled": true, "highAvailability": "Disabled",
			},
			wantSubstr: "highAvailability",
		},
		{
			name: "missing sku in capacity-only native object",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure-native:cache:RedisEnterprise",
				Region: "eastus", Attributes: capOnlyObj,
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": map[string]any{"capacity": 2}},
			wantSubstr: "sku",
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

			estStruct, _ := structpb.NewStruct(tt.estAttrs)
			_, err = calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: tt.desc.GetResourceType(), Attributes: estStruct,
			})
			assertInvalidArgument(t, err, tt.wantSubstr)

			sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: tt.desc})
			if err != nil || sup.GetSupported() {
				t.Fatalf("Supports = %v, %v, want unsupported", sup.GetSupported(), err)
			}

			dr, err := calc.HandleDryRun(ctx, &finfocusv1.DryRunRequest{Resource: tt.desc})
			if err != nil || !dr.GetResourceTypeSupported() || dr.GetConfigurationValid() {
				t.Fatalf("DryRun supported=%v valid=%v err=%v",
					dr.GetResourceTypeSupported(), dr.GetConfigurationValid(), err)
			}
		})
	}
	t.Cleanup(func() {
		if hits.Load() != 0 {
			t.Errorf("expected 0 HTTP hits, got %d", hits.Load())
		}
	})
}

func TestManagedRedis_UnsoldSizeAndNoGlobalFallback_ReturnsNotFoundNamingSizeAndRegion(t *testing.T) {
	t.Parallel()

	calc, hits := newRedisFixtureCalc(t, managedRedisEastUSFixture())
	_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
		Resource: &finfocusv1.ResourceDescriptor{
			Provider: "azure", ResourceType: "cache/ManagedRedis", Region: "eastus", Sku: "Balanced_B999",
		},
	})
	if status.Code(err) != codes.NotFound {
		t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
	}
	msg := status.Convert(err).Message()
	if !strings.Contains(msg, "B999") || !strings.Contains(msg, "eastus") {
		t.Fatalf("NotFound message %q must name size and region", msg)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits = %d, want 1 (no Global fallback)", hits.Load())
	}
}

func TestEstimateCost_ManagedRedis_UnknownInputsRefusedByName(t *testing.T) {
	t.Parallel()

	calc, hits := newRedisFixtureCalc(t, managedRedisEastUSFixture())
	unk := pulumiUnknownValue

	tests := []struct {
		name      string
		attrs     map[string]any
		wantField string
	}{
		{"location", map[string]any{"location": unk, "skuName": "Balanced_B10"}, "location"},
		{"region", map[string]any{"region": unk, "skuName": "Balanced_B10"}, "region"},
		{"sku", map[string]any{"location": "eastus", "sku": unk}, "sku"},
		{"vmSize", map[string]any{"location": "eastus", "vmSize": unk}, "vmSize"},
		{"armSkuName", map[string]any{"location": "eastus", "armSkuName": unk}, "armSkuName"},
		{"disk_type", map[string]any{"location": "eastus", "disk_type": unk}, "disk_type"},
		{"diskType", map[string]any{"location": "eastus", "diskType": unk}, "diskType"},
		{"skuName", map[string]any{"location": "eastus", "skuName": unk}, "skuName"},
		{"sku.name", map[string]any{"location": "eastus", "sku": map[string]any{"name": unk}}, "sku.name"},
		{"highAvailabilityEnabled", map[string]any{
			"location": "eastus", "skuName": "Balanced_B10", "highAvailabilityEnabled": unk,
		}, "highAvailabilityEnabled"},
		{"highAvailability", map[string]any{
			"location": "eastus", "skuName": "Balanced_B10", "highAvailability": unk,
		}, "highAvailability"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st, _ := structpb.NewStruct(tt.attrs)
			_, err := calc.EstimateCost(context.Background(), &finfocusv1.EstimateCostRequest{
				ResourceType: "cache/ManagedRedis", Attributes: st,
			})
			assertInvalidArgument(t, err, tt.wantField)
		})
	}
	t.Cleanup(func() {
		if hits.Load() != 0 {
			t.Errorf("expected 0 HTTP hits, got %d", hits.Load())
		}
	})

	t.Run("ignored unknown sku.capacity still prices", func(t *testing.T) {
		t.Parallel()
		okCalc, _ := newRedisFixtureCalc(t, managedRedisEastUSFixture())
		okStruct, _ := structpb.NewStruct(map[string]any{
			"location": "eastus",
			"sku":      map[string]any{"name": "Balanced_B10", "capacity": unk},
		})
		resp, err := okCalc.EstimateCost(context.Background(), &finfocusv1.EstimateCostRequest{
			ResourceType: "azure-native:cache:RedisEnterprise", Attributes: okStruct,
		})
		if err != nil {
			t.Fatalf("EstimateCost with ignored unknown sku.capacity error = %v", err)
		}
		if math.Abs(resp.GetCostMonthly()-2*0.315*730) > 1e-9 {
			t.Fatalf("cost = %v, want %v", resp.GetCostMonthly(), 2*0.315*730)
		}
	})
}

func TestManagedRedis_Errors_AmbiguityNonASCIIAndFocus(t *testing.T) {
	t.Parallel()

	t.Run("ambiguous price rows", func(t *testing.T) {
		t.Parallel()
		items := []azureclient.PriceItem{
			{
				ServiceName: "Redis Cache", ProductName: "Azure Managed Redis - Balanced",
				SkuName: "B10", MeterName: "B10 Cache Instance", UnitOfMeasure: "1 Hour",
				Type: "Consumption", CurrencyCode: "USD", RetailPrice: 0.315,
			},
			{
				ServiceName: "Redis Cache", ProductName: "Azure Managed Redis - Balanced",
				SkuName: "B10", MeterName: "B10 Cache Instance", UnitOfMeasure: "1 Hour",
				Type: "Consumption", CurrencyCode: "USD", RetailPrice: 0.400,
			},
		}
		calc, _ := newRedisFixtureCalc(t, items)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/ManagedRedis", Region: "eastus", Sku: "Balanced_B10",
			},
		})
		assertInvalidArgument(t, err, "ambiguous")
	})

	t.Run("non-ASCII sku rejected cleanly", func(t *testing.T) {
		t.Parallel()
		calc, hits := newRedisFixtureCalc(t, managedRedisEastUSFixture())
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/ManagedRedis", Region: "eastus", Sku: "Balanced_\u013010",
			},
		})
		assertInvalidArgument(t, err, "Balanced_")
		if hits.Load() != 0 {
			t.Fatalf("hits = %d, want 0", hits.Load())
		}
	})

	t.Run("FOCUS classification on actual cost", func(t *testing.T) {
		t.Parallel()
		calc, _ := newRedisFixtureCalc(t, managedRedisEastUSFixture())
		calc.SetBillingAccountID("ba-amr-test")
		resp, err := calc.GetActualCost(context.Background(), &finfocusv1.GetActualCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cache/ManagedRedis", Region: "eastus", Sku: "Balanced_B10",
				Tags: map[string]string{"highAvailability": "Disabled"},
			},
		})
		if err != nil {
			t.Fatalf("GetActualCost() error = %v", err)
		}
		rec := resp.GetResults()[0].GetFocusRecord()
		if rec == nil {
			t.Fatal("focus_record is nil")
		}
		if rec.GetServiceName() != "Azure Cache for Redis" ||
			rec.GetServiceCategory() != finfocusv1.FocusServiceCategory_FOCUS_SERVICE_CATEGORY_DATABASE ||
			rec.GetServiceSubcategory() != "Caching" {
			t.Fatalf("FOCUS = %q / %s / %q",
				rec.GetServiceName(), rec.GetServiceCategory(), rec.GetServiceSubcategory())
		}
		if rec.GetPricingUnit() != focusUnitHours || math.Abs(rec.GetListUnitPrice()-0.315) > 1e-9 {
			t.Fatalf("1-node FOCUS unit=%q price=%v, want Hours/0.315", rec.GetPricingUnit(), rec.GetListUnitPrice())
		}
	})
}
