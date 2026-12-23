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
	"github.com/rshade/finfocus-plugin-azure-public/internal/estimation"
)

func containerRegistryEastUSFixture() []azureclient.PriceItem {
	row := func(sku, meter, unit string, price, tierMin float64) azureclient.PriceItem {
		return azureclient.PriceItem{
			ServiceName:      "Container Registry",
			ProductName:      "Container Registry",
			SkuName:          sku,
			MeterName:        meter,
			ArmRegionName:    "eastus",
			CurrencyCode:     "USD",
			UnitOfMeasure:    unit,
			Type:             "Consumption",
			RetailPrice:      price,
			TierMinimumUnits: tierMin,
		}
	}
	return []azureclient.PriceItem{
		// Decoys first to ensure exact meter matching.
		row("Standard", "Standard Registry Unit - Free", "1/Day", 0.0, 0.0),
		row("Premium", "Premium Connected registry", "1/Day", 0.33333, 0.0),
		row("Premium", "Premium Registry Replication Unit", "1/Day", 1.6666, 0.0),
		row("Premium", "Premium GB Registry Replication Data Stored", "1 GB/Month", 0.1, 0.0),
		row("Basic", "Task vCPU Duration", "1 Second", 0.0, 0.0),
		row("Basic", "Task vCPU Duration", "1 Second", 0.0001, 6000.0),
		row("Standard", "Task vCPU Duration", "1 Second", 0.0001, 6000.0),
		row("Premium", "Task vCPU Duration", "1 Second", 0.0001, 6000.0),
		// Real meters.
		row("Basic", "Basic Registry Unit", "1/Day", 0.1666, 0.0),
		row("Basic", "Data Stored", "1 GB/Month", 0.1, 0.0),
		row("Standard", "Standard Registry Unit", "1/Day", 0.6666, 0.0),
		row("Standard", "Data Stored", "1 GB/Month", 0.1, 0.0),
		row("Premium", "Premium Registry Unit", "1/Day", 1.6666, 0.0),
		row("Premium", "Data Stored", "1 GB/Month", 0.1, 0.0),
		// Closed row decoy.
		{
			ServiceName:      "Container Registry",
			ProductName:      "Container Registry",
			SkuName:          "Premium",
			MeterName:        "Premium Registry Unit",
			ArmRegionName:    "eastus",
			CurrencyCode:     "USD",
			UnitOfMeasure:    "1/Day",
			Type:             "Consumption",
			RetailPrice:      9.99,
			EffectiveEndDate: "2024-01-01T00:00:00Z",
		},
	}
}

func newACRFixtureCalc(t *testing.T, items []azureclient.PriceItem) (*Calculator, *atomic.Int32) {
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

func TestGetProjectedCost_ContainerRegistry_TiersStorageBoundariesAndExactDaysPerMonth(t *testing.T) {
	t.Parallel()

	calc, _ := newACRFixtureCalc(t, containerRegistryEastUSFixture())

	tests := []struct {
		name           string
		sku            string
		tags           map[string]string
		dailyRate      float64
		wantOverageGB  float64
		wantOmittedStr bool
	}{
		{"Basic omitted storage", "Basic", nil, 0.1666, 0, true},
		{"Basic 0 GB", "basic", map[string]string{"size_gb": "0"}, 0.1666, 0, false},
		{"Basic 9.5 GB below included", "Basic", map[string]string{"size_gb": "9.5"}, 0.1666, 0, false},
		{"Basic 10 GB exact boundary", "Basic", map[string]string{"size_gb": "10"}, 0.1666, 0, false},
		{"Basic 10.5 GB above boundary", "Basic", map[string]string{"size_gb": "10.5"}, 0.1666, 0.5, false},
		{"Basic 11 GB via sizeGb", "Basic", map[string]string{"sizeGb": "11"}, 0.1666, 1, false},
		{"Standard omitted storage", "Standard", nil, 0.6666, 0, true},
		{"Standard 99 GB", "STANDARD", map[string]string{"size_gb": "99"}, 0.6666, 0, false},
		{"Standard 100 GB exact boundary", "Standard", map[string]string{"size_gb": "100"}, 0.6666, 0, false},
		{"Standard 101 GB", "Standard", map[string]string{"size_gb": "101"}, 0.6666, 1, false},
		{"Premium omitted storage", "Premium", nil, 1.6666, 0, true},
		{"Premium 499 GB", "Premium", map[string]string{"size_gb": "499"}, 1.6666, 0, false},
		{"Premium 500 GB exact boundary", "Premium", map[string]string{"size_gb": "500"}, 1.6666, 0, false},
		{"Premium 501 GB", "Premium", map[string]string{"size_gb": "501"}, 1.6666, 1, false},
		{"Premium 600 GB", "Premium", map[string]string{"size_gb": "600"}, 1.6666, 100, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "containerregistry/Registry",
				Region:       "eastus",
				Sku:          tt.sku,
				Tags:         tt.tags,
			}
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: desc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			wantBase := tt.dailyRate * estimation.DaysPerMonth
			wantStorage := tt.wantOverageGB * 0.1
			wantTotal := wantBase + wantStorage

			if math.Abs(resp.GetCostPerMonth()-wantTotal) > 1e-9 {
				t.Fatalf("cost_per_month = %.12f, want %.12f (daily*730/24=%.12f + storage=%.12f)",
					resp.GetCostPerMonth(), wantTotal, wantBase, wantStorage)
			}
			// Verify DaysPerMonth is 730/24 unrounded, not 30 or 30.42.
			if tt.wantOverageGB == 0 {
				if math.Abs(resp.GetCostPerMonth()-tt.dailyRate*30) < 1e-6 ||
					math.Abs(resp.GetCostPerMonth()-tt.dailyRate*30.42) < 1e-6 {
					t.Fatalf("cost_per_month %v looks like rounded days", resp.GetCostPerMonth())
				}
			}

			bd := resp.GetCostBreakdown()
			if tt.wantOverageGB > 0 {
				if len(bd) != 2 || math.Abs(bd[breakdownStorage]-wantStorage) > 1e-9 {
					t.Fatalf("breakdown = %v, want registry and storage=%v", bd, wantStorage)
				}
			} else {
				if len(bd) != 1 {
					t.Fatalf("breakdown = %v, want single component without storage", bd)
				}
				if _, hasStorage := bd[breakdownStorage]; hasStorage {
					t.Fatalf("breakdown must omit storage when no overage: %v", bd)
				}
			}

			detail := resp.GetBillingDetail()
			if !strings.Contains(detail, "Build tasks") || !strings.Contains(detail, "data transfer") {
				t.Fatalf("billing_detail = %q, must mention build tasks and data transfer exclusion", detail)
			}
			if tt.wantOmittedStr && !strings.Contains(detail, "storage omitted") {
				t.Fatalf("billing_detail = %q, must say storage omitted when size_gb absent", detail)
			}

			// GetPricingSpec must ALWAYS be per_day / day (winning over storage meter).
			specResp, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
				Resource: desc,
			})
			if err != nil {
				t.Fatalf("GetPricingSpec() error = %v", err)
			}
			spec := specResp.GetSpec()
			if spec.GetBillingMode() != billingModePerDay || spec.GetUnit() != specUnitDayName {
				t.Fatalf("spec mode/unit = %s/%s, want per_day/day", spec.GetBillingMode(), spec.GetUnit())
			}
			if math.Abs(spec.GetRatePerUnit()-tt.dailyRate) > 1e-9 {
				t.Fatalf("spec rate = %v, want daily rate %v", spec.GetRatePerUnit(), tt.dailyRate)
			}
			if !hasHint(spec.GetMetricHints(), tagSizeGB) {
				t.Fatalf("spec metric_hints %v missing size_gb", spec.GetMetricHints())
			}
		})
	}
}

func TestContainerRegistry_GeoreplicationsNote_ChecksContentNotKeyExistence(t *testing.T) {
	t.Parallel()

	calc, _ := newACRFixtureCalc(t, containerRegistryEastUSFixture())

	emptySliceAttrs, _ := structpb.NewStruct(map[string]any{
		"sku":             "Premium",
		"georeplications": []any{},
	})
	populatedAttrs, _ := structpb.NewStruct(map[string]any{
		"sku":             "Premium",
		"georeplications": []any{map[string]any{"location": "westus2"}},
	})

	tests := []struct {
		name     string
		desc     *finfocusv1.ResourceDescriptor
		wantNote bool
	}{
		{
			name: "unset",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure:containerservice/registry:Registry",
				Region: "eastus", Sku: "Premium",
			},
			wantNote: false,
		},
		{
			name: "empty tag string",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure:containerservice/registry:Registry",
				Region: "eastus", Sku: "Premium", Tags: map[string]string{"georeplications": ""},
			},
			wantNote: false,
		},
		{
			name: "empty bracket tag",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure:containerservice/registry:Registry",
				Region: "eastus", Sku: "Premium", Tags: map[string]string{"georeplications": "[]"},
			},
			wantNote: false,
		},
		{
			name: "empty attributes slice",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure:containerservice/registry:Registry",
				Region: "eastus", Attributes: emptySliceAttrs,
			},
			wantNote: false,
		},
		{
			name: "populated attributes slice",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure:containerservice/registry:Registry",
				Region: "eastus", Attributes: populatedAttrs,
			},
			wantNote: true,
		},
		{
			name: "dotted tag",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure:containerservice/registry:Registry",
				Region: "eastus", Sku: "Premium",
				Tags: map[string]string{"georeplications.0.location": "westus2"},
			},
			wantNote: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: tt.desc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			hasNote := strings.Contains(strings.ToLower(resp.GetBillingDetail()), "replicated regions are not included")
			if hasNote != tt.wantNote {
				t.Fatalf("billing_detail = %q, has replicated note = %v, want %v",
					resp.GetBillingDetail(), hasNote, tt.wantNote)
			}
		})
	}
}

func TestContainerRegistry_InputShapes_AllTokensAndFOCUS(t *testing.T) {
	t.Parallel()

	calc, _ := newACRFixtureCalc(t, containerRegistryEastUSFixture())
	calc.SetBillingAccountID("ba-acr-test")

	nativeAttrs, _ := structpb.NewStruct(map[string]any{
		"sku": map[string]any{"name": "Premium"},
	})
	nativeWithStorageAttrs, _ := structpb.NewStruct(map[string]any{
		"sku":     map[string]any{"name": "Premium"},
		"size_gb": 600,
	})

	cases := []struct {
		name           string
		desc           *finfocusv1.ResourceDescriptor
		estType        string
		estAttrs       map[string]any
		wantMonthly    float64
		wantDailyFocus bool
		wantDailyRate  float64
	}{
		{
			name: "classic token Basic no storage",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure:containerservice/registry:Registry",
				Region: "eastus", Tags: map[string]string{"sku": "Basic"},
			},
			estType:        "AZURE:CONTAINERSERVICE/REGISTRY:REGISTRY",
			estAttrs:       map[string]any{"location": "eastus", "sku": "Basic"},
			wantMonthly:    0.1666 * estimation.DaysPerMonth,
			wantDailyFocus: true,
			wantDailyRate:  0.1666,
		},
		{
			name: "native token Premium attributes no storage",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure-native", ResourceType: "azure-native:containerregistry:Registry",
				Region: "eastus", Attributes: nativeAttrs,
			},
			estType:        "azure-native:containerregistry:Registry",
			estAttrs:       map[string]any{"location": "eastus", "sku": map[string]any{"name": "Premium"}},
			wantMonthly:    1.6666 * estimation.DaysPerMonth,
			wantDailyFocus: true,
			wantDailyRate:  1.6666,
		},
		{
			name: "native token Premium with storage overage uses window FOCUS basis",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure-native", ResourceType: "azure-native:containerregistry:Registry",
				Region: "eastus", Attributes: nativeWithStorageAttrs,
			},
			estType: "azure-native:containerregistry:Registry",
			estAttrs: map[string]any{
				"location": "eastus",
				"sku":      map[string]any{"name": "Premium"},
				"size_gb":  600,
			},
			wantMonthly:    1.6666*estimation.DaysPerMonth + 100*0.1,
			wantDailyFocus: false,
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

			// GetActualCost over default 730 hours builds a valid FOCUS record.
			act, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{Resource: tt.desc})
			if err != nil {
				t.Fatalf("GetActualCost() error = %v", err)
			}
			res := act.GetResults()[0]
			if math.Abs(res.GetCost()-tt.wantMonthly) > 1e-9 {
				t.Fatalf("actual = %v, want %v", res.GetCost(), tt.wantMonthly)
			}
			rec := res.GetFocusRecord()
			assertContainerRegistryFocus(t, rec, tt.wantDailyFocus, tt.wantDailyRate)
		})
	}
}

func assertContainerRegistryFocus(
	t *testing.T,
	rec *finfocusv1.FocusCostRecord,
	wantDailyFocus bool,
	wantDailyRate float64,
) {
	t.Helper()
	if rec == nil {
		t.Fatal("focus_record is nil")
	}
	if rec.GetServiceName() != "Azure Container Registry" ||
		rec.GetServiceCategory() != finfocusv1.FocusServiceCategory_FOCUS_SERVICE_CATEGORY_COMPUTE ||
		rec.GetServiceSubcategory() != "Containers" {
		t.Fatalf("FOCUS service = %q / %s / %q",
			rec.GetServiceName(), rec.GetServiceCategory(), rec.GetServiceSubcategory())
	}
	if !wantDailyFocus {
		if rec.GetPricingUnit() != focusUnitHours || rec.GetListUnitPrice() != 0 {
			t.Fatalf("multi-meter FOCUS unit=%q price=%v, want Hours/0",
				rec.GetPricingUnit(), rec.GetListUnitPrice())
		}
		return
	}
	if rec.GetPricingUnit() != focusUnitUnitsPerDay || rec.GetConsumedUnit() != focusUnitUnitsPerDay {
		t.Fatalf("FOCUS units = %q/%q, want Units/Day", rec.GetPricingUnit(), rec.GetConsumedUnit())
	}
	wantDays := pluginsdk.HoursPerMonth / 24.0
	if math.Abs(rec.GetPricingQuantity()-wantDays) > 1e-9 {
		t.Fatalf("FOCUS quantity = %v, want %v", rec.GetPricingQuantity(), wantDays)
	}
	if math.Abs(rec.GetListUnitPrice()-wantDailyRate) > 1e-9 {
		t.Fatalf("FOCUS unit price = %v, want %v", rec.GetListUnitPrice(), wantDailyRate)
	}
}

func TestContainerRegistry_AllRPCs_RefuseInvalidInputsWithoutHTTP(t *testing.T) {
	t.Parallel()

	calc, hits := newACRFixtureCalc(t, containerRegistryEastUSFixture())

	tests := []struct {
		name       string
		desc       *finfocusv1.ResourceDescriptor
		estAttrs   map[string]any
		wantSubstr string
	}{
		{
			name: "missing sku",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "containerregistry/Registry", Region: "eastus",
			},
			estAttrs:   map[string]any{"location": "eastus"},
			wantSubstr: "sku",
		},
		{
			name: "unsupported tier Classic",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "containerregistry/Registry", Region: "eastus", Sku: "Classic",
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Classic"},
			wantSubstr: "Classic",
		},
		{
			name: "negative size_gb",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "containerregistry/Registry", Region: "eastus", Sku: "Basic",
				Tags: map[string]string{"size_gb": "-1"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Basic", "size_gb": -1},
			wantSubstr: "size_gb",
		},
		{
			name: "NaN size_gb",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "containerregistry/Registry", Region: "eastus", Sku: "Basic",
				Tags: map[string]string{"size_gb": "NaN"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Basic", "size_gb": "NaN"},
			wantSubstr: "size_gb",
		},
		{
			name: "Inf size_gb",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "containerregistry/Registry", Region: "eastus", Sku: "Basic",
				Tags: map[string]string{"size_gb": "Inf"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Basic", "size_gb": "Inf"},
			wantSubstr: "size_gb",
		},
		{
			name: "non-numeric size_gb",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "containerregistry/Registry", Region: "eastus", Sku: "Basic",
				Tags: map[string]string{"size_gb": "many"},
			},
			estAttrs:   map[string]any{"location": "eastus", "sku": "Basic", "size_gb": "many"},
			wantSubstr: "size_gb",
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

func TestContainerRegistry_Errors_NoGlobalFallbackAmbiguityCurrencyNotFound(t *testing.T) {
	t.Parallel()

	t.Run("no Global fallback on empty page", func(t *testing.T) {
		t.Parallel()
		calc, hits := newACRFixtureCalc(t, []azureclient.PriceItem{})
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "containerregistry/Registry", Region: "eastus", Sku: "Premium",
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
		msg := status.Convert(err).Message()
		if !strings.Contains(msg, "Premium") || !strings.Contains(msg, "eastus") {
			t.Fatalf("message = %q, want tier and region", msg)
		}
		if hits.Load() != 1 {
			t.Fatalf("hits = %d, want 1", hits.Load())
		}
	})

	t.Run("ambiguous registry price rows", func(t *testing.T) {
		t.Parallel()
		items := []azureclient.PriceItem{
			{
				ServiceName: "Container Registry", ProductName: "Container Registry",
				SkuName: "Basic", MeterName: "Basic Registry Unit", UnitOfMeasure: "1/Day",
				Type: "Consumption", CurrencyCode: "USD", RetailPrice: 0.1666,
			},
			{
				ServiceName: "Container Registry", ProductName: "Container Registry",
				SkuName: "Basic", MeterName: "Basic Registry Unit", UnitOfMeasure: "1/Day",
				Type: "Consumption", CurrencyCode: "USD", RetailPrice: 0.25,
			},
		}
		calc, _ := newACRFixtureCalc(t, items)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "containerregistry/Registry", Region: "eastus", Sku: "Basic",
			},
		})
		assertInvalidArgument(t, err, "ambiguous")
	})

	t.Run("mixed currency between registry and Data Stored", func(t *testing.T) {
		t.Parallel()
		items := []azureclient.PriceItem{
			{
				ServiceName: "Container Registry", ProductName: "Container Registry",
				SkuName: "Basic", MeterName: "Basic Registry Unit", UnitOfMeasure: "1/Day",
				Type: "Consumption", CurrencyCode: "USD", RetailPrice: 0.1666,
			},
			{
				ServiceName: "Container Registry", ProductName: "Container Registry",
				SkuName: "Basic", MeterName: "Data Stored", UnitOfMeasure: "1 GB/Month",
				Type: "Consumption", CurrencyCode: "EUR", RetailPrice: 0.09,
			},
		}
		calc, _ := newACRFixtureCalc(t, items)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "containerregistry/Registry", Region: "eastus", Sku: "Basic",
				Tags: map[string]string{"size_gb": "20"},
			},
		})
		assertInvalidArgument(t, err, "currenc")
	})
}

func TestEstimateCost_ContainerRegistry_UnknownInputsRefusedByName(t *testing.T) {
	t.Parallel()

	calc, hits := newACRFixtureCalc(t, containerRegistryEastUSFixture())
	unk := pulumiUnknownValue

	tests := []struct {
		name      string
		attrs     map[string]any
		wantField string
	}{
		{"location", map[string]any{"location": unk, "sku": "Basic"}, "location"},
		{"region", map[string]any{"region": unk, "sku": "Basic"}, "region"},
		{"sku", map[string]any{"location": "eastus", "sku": unk}, "sku"},
		{"vmSize", map[string]any{"location": "eastus", "vmSize": unk}, "vmSize"},
		{"armSkuName", map[string]any{"location": "eastus", "armSkuName": unk}, "armSkuName"},
		{"disk_type", map[string]any{"location": "eastus", "disk_type": unk}, "disk_type"},
		{"diskType", map[string]any{"location": "eastus", "diskType": unk}, "diskType"},
		{"sku.name", map[string]any{"location": "eastus", "sku": map[string]any{"name": unk}}, "sku.name"},
		{"size_gb", map[string]any{"location": "eastus", "sku": "Basic", "size_gb": unk}, "size_gb"},
		{"sizeGb", map[string]any{"location": "eastus", "sku": "Basic", "sizeGb": unk}, "sizeGb"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st, _ := structpb.NewStruct(tt.attrs)
			_, err := calc.EstimateCost(context.Background(), &finfocusv1.EstimateCostRequest{
				ResourceType: "containerregistry/Registry", Attributes: st,
			})
			assertInvalidArgument(t, err, tt.wantField)
		})
	}
	t.Cleanup(func() {
		if hits.Load() != 0 {
			t.Errorf("expected 0 HTTP hits, got %d", hits.Load())
		}
	})

	t.Run("unpriced unknown still prices", func(t *testing.T) {
		t.Parallel()
		okCalc, _ := newACRFixtureCalc(t, containerRegistryEastUSFixture())
		okStruct, _ := structpb.NewStruct(map[string]any{
			"location":     "eastus",
			"sku":          "Premium",
			"adminEnabled": unk,
		})
		resp, err := okCalc.EstimateCost(context.Background(), &finfocusv1.EstimateCostRequest{
			ResourceType: "azure:containerservice/registry:Registry", Attributes: okStruct,
		})
		if err != nil {
			t.Fatalf("EstimateCost with unpriced unknown error = %v", err)
		}
		if math.Abs(resp.GetCostMonthly()-1.6666*estimation.DaysPerMonth) > 1e-9 {
			t.Fatalf("cost = %v, want %v", resp.GetCostMonthly(), 1.6666*estimation.DaysPerMonth)
		}
	})
}

func TestContainerRegistry_DecoysOnlyPage_ReturnsNotFound(t *testing.T) {
	t.Parallel()

	decoysOnly := []azureclient.PriceItem{
		{
			ServiceName: "Container Registry", ProductName: "Container Registry",
			SkuName: "Standard", MeterName: "Standard Registry Unit - Free",
			UnitOfMeasure: "1/Day", Type: "Consumption", CurrencyCode: "USD", RetailPrice: 0.0,
		},
		{
			ServiceName: "Container Registry", ProductName: "Container Registry",
			SkuName: "Premium", MeterName: "Premium Connected registry",
			UnitOfMeasure: "1/Day", Type: "Consumption", CurrencyCode: "USD", RetailPrice: 0.33333,
		},
		{
			ServiceName: "Container Registry", ProductName: "Container Registry",
			SkuName: "Premium", MeterName: "Premium Registry Replication Unit",
			UnitOfMeasure: "1/Day", Type: "Consumption", CurrencyCode: "USD", RetailPrice: 1.6666,
		},
		{
			ServiceName: "Container Registry", ProductName: "Container Registry",
			SkuName: "Premium", MeterName: "Task vCPU Duration",
			UnitOfMeasure: "1 Second", Type: "Consumption", CurrencyCode: "USD", RetailPrice: 0.0001,
		},
	}
	calc, _ := newACRFixtureCalc(t, decoysOnly)

	for _, tier := range []string{"Standard", "Premium"} {
		t.Run(tier, func(t *testing.T) {
			t.Parallel()
			_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider: "azure", ResourceType: "containerregistry/Registry", Region: "eastus", Sku: tier,
				},
			})
			if status.Code(err) != codes.NotFound {
				t.Fatalf("code = %s, want NotFound (decoys must not match %s): %v", status.Code(err), tier, err)
			}
		})
	}
}
