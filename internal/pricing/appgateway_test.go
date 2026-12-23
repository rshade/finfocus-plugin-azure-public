package pricing

import (
	"context"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

func appGatewayFixture(region string) []azureclient.PriceItem {
	return []azureclient.PriceItem{
		// Decoy products with the same meter names.
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.18,
			UnitPrice:     0.18,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Application Gateway WAF v2 - Discounted",
			SkuName:       "Standard",
			MeterName:     "Standard Fixed Cost",
			UnitOfMeasure: "1/Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.007,
			UnitPrice:     0.007,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Application Gateway WAF v2 - Discounted",
			SkuName:       "Standard",
			MeterName:     "Standard Capacity Units",
			UnitOfMeasure: "1/Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.25,
			UnitPrice:     0.25,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Application Gateway for Containers",
			SkuName:       "Standard",
			MeterName:     "Standard Fixed Cost",
			UnitOfMeasure: "1/Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.40,
			UnitPrice:     0.40,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Application Gateway for Containers WAF",
			SkuName:       "Standard",
			MeterName:     "Standard Fixed Cost",
			UnitOfMeasure: "1/Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.026,
			UnitPrice:     0.026,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Basic Application Gateway",
			SkuName:       "Basic",
			MeterName:     "Basic Fixed Cost",
			UnitOfMeasure: "1/Hour",
			Type:          "Consumption",
		},
		// Closed, Reservation, and wrong-unit decoys.
		{
			CurrencyCode:     "USD",
			RetailPrice:      0.10,
			UnitPrice:        0.10,
			ArmRegionName:    region,
			ServiceName:      "Application Gateway",
			ProductName:      "Application Gateway Standard v2",
			SkuName:          "Standard",
			MeterName:        "Standard Fixed Cost",
			UnitOfMeasure:    "1/Hour",
			Type:             "Consumption",
			EffectiveEndDate: "2024-01-01T00:00:00Z",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.15,
			UnitPrice:     0.15,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Application Gateway Standard v2",
			SkuName:       "Standard",
			MeterName:     "Standard Fixed Cost",
			UnitOfMeasure: "1/Hour",
			Type:          "Reservation",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.99,
			UnitPrice:     0.99,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Application Gateway Standard v2",
			SkuName:       "Standard",
			MeterName:     "Standard Fixed Cost",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		// Live rows for Standard v2, WAF v2, Basic v2.
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.20,
			UnitPrice:     0.20,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Application Gateway Standard v2",
			SkuName:       "Standard",
			MeterName:     "Standard Fixed Cost",
			UnitOfMeasure: "1/Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.008,
			UnitPrice:     0.008,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Application Gateway Standard v2",
			SkuName:       "Standard",
			MeterName:     "Standard Capacity Units",
			UnitOfMeasure: "1/Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.36,
			UnitPrice:     0.36,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Application Gateway WAF v2",
			SkuName:       "Standard",
			MeterName:     "Standard Fixed Cost",
			UnitOfMeasure: "1/Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.0144,
			UnitPrice:     0.0144,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Application Gateway WAF v2",
			SkuName:       "Standard",
			MeterName:     "Standard Capacity Units",
			UnitOfMeasure: "1/Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.0225,
			UnitPrice:     0.0225,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Application Gateway Basic v2",
			SkuName:       "Basic",
			MeterName:     "Basic Fixed Cost",
			UnitOfMeasure: "1/Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.008,
			UnitPrice:     0.008,
			ArmRegionName: region,
			ServiceName:   "Application Gateway",
			ProductName:   "Application Gateway Basic v2",
			SkuName:       "Basic",
			MeterName:     "Basic Capacity Units",
			UnitOfMeasure: "1/Hour",
			Type:          "Consumption",
		},
	}
}

func TestGetProjectedCost_AppGateway_PricesEverySKUAndCapacityRule(t *testing.T) {
	t.Parallel()

	regionalRows := appGatewayFixture("eastus")
	globalRows := appGatewayFixture("Global")

	tests := []struct {
		name           string
		regional       []azureclient.PriceItem
		global         []azureclient.PriceItem
		desc           *finfocusv1.ResourceDescriptor
		wantFixed      float64
		wantCap        float64
		hasCap         bool
		wantCalls      int32
		wantDetailSubs []string
		banDetailSubs  []string
	}{
		{
			name:     "Standard_v2 fixed only when neither capacity nor minCapacity set",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/ApplicationGateway",
				Region:       "eastus",
				Sku:          "Standard_v2",
			},
			wantFixed: 0.20 * pluginsdk.HoursPerMonth,
			wantCalls: 1,
			wantDetailSubs: []string{
				"Standard_v2",
				"capacity units were not provided",
				"above the reserved",
			},
			banDetailSubs: []string{"using Global prices"},
		},
		{
			name:     "Standard_v2 with sku.capacity on Global fallback",
			regional: nil,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure:network/applicationGateway:ApplicationGateway",
				Region:       "eastus",
				Tags:         map[string]string{"sku.name": "standard_v2", "sku.capacity": "2"},
			},
			wantFixed:      0.20 * pluginsdk.HoursPerMonth,
			wantCap:        0.008 * 10 * 2 * pluginsdk.HoursPerMonth,
			hasCap:         true,
			wantCalls:      2,
			wantDetailSubs: []string{"Global", "20 reserved capacity units", "above the reserved"},
			banDetailSubs:  []string{"capacity units were not provided"},
		},
		{
			name:     "WAF_v2 via sku.tier with autoscale minCapacity winning over sku.capacity and maxCapacity ignored",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzureNative,
				ResourceType: "AZURE-NATIVE:NETWORK:APPLICATIONGATEWAY",
				Region:       "eastus",
				Attributes: mustAttributes(t, map[string]any{
					"sku":                    map[string]any{"tier": "waf_v2", "capacity": 5},
					"autoscaleConfiguration": map[string]any{"minCapacity": 3, "maxCapacity": 10},
				}),
			},
			wantFixed:      0.36 * pluginsdk.HoursPerMonth,
			wantCap:        0.0144 * 10 * 3 * pluginsdk.HoursPerMonth,
			hasCap:         true,
			wantCalls:      1,
			wantDetailSubs: []string{"WAF_v2", "30 reserved capacity units", "above the reserved"},
		},
		{
			name:     "autoscale minCapacity 0 is valid and prices fixed cost only even when sku.capacity is set",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure-native:network:ApplicationGateway",
				Region:       "eastus",
				Attributes: mustAttributes(t, map[string]any{
					"sku":                    map[string]any{"name": "Basic", "tier": "Basic", "capacity": 2},
					"autoscaleConfiguration": map[string]any{"minCapacity": 0, "maxCapacity": 10},
				}),
			},
			wantFixed:      0.0225 * pluginsdk.HoursPerMonth,
			wantCalls:      1,
			wantDetailSubs: []string{"Basic", "fixed cost only", "above the reserved"},
			banDetailSubs:  []string{"capacity units were not provided"},
		},
		{
			name:     "autoscale block without minCapacity falls back to sku.capacity",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure:network/applicationGateway:ApplicationGateway",
				Region:       "eastus",
				Attributes: mustAttributes(t, map[string]any{
					"sku":                    map[string]any{"name": "Basic", "capacity": 2},
					"autoscaleConfiguration": map[string]any{"maxCapacity": 10},
				}),
			},
			wantFixed:      0.0225 * pluginsdk.HoursPerMonth,
			wantCap:        0.008 * 10 * 2 * pluginsdk.HoursPerMonth,
			hasCap:         true,
			wantCalls:      1,
			wantDetailSubs: []string{"Basic", "20 reserved capacity units", "above the reserved"},
		},
		{
			name:     "autoscale block with only maxCapacity and no sku.capacity prices fixed only",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/ApplicationGateway",
				Region:       "eastus",
				Sku:          "WAF_v2",
				Attributes: mustAttributes(t, map[string]any{
					"autoscaleConfiguration": map[string]any{"maxCapacity": 10},
				}),
			},
			wantFixed:      0.36 * pluginsdk.HoursPerMonth,
			wantCalls:      1,
			wantDetailSubs: []string{"WAF_v2", "capacity units were not provided", "above the reserved"},
		},
		{
			name:     "unknown Sku placeholder falls through to sku.name and unknown capacity reads as unset",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure-native:network:ApplicationGateway",
				Region:       "eastus",
				Sku:          pulumiUnknownValue,
				Tags: map[string]string{
					"sku.name":                           "Standard_v2",
					"sku.capacity":                       pulumiUnknownValue,
					"autoscaleConfiguration.minCapacity": pulumiUnknownValue,
				},
			},
			wantFixed:      0.20 * pluginsdk.HoursPerMonth,
			wantCalls:      1,
			wantDetailSubs: []string{"Standard_v2", "capacity units were not provided"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32
			calc := newRegionalGlobalCalc(t, tt.regional, tt.global, &calls)
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: tt.desc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if err := pluginsdk.ValidateGetProjectedCostResponse(resp); err != nil {
				t.Fatalf("ValidateGetProjectedCostResponse() error = %v", err)
			}
			wantMonthly := tt.wantFixed + tt.wantCap
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), wantMonthly)
			}
			if math.Abs(resp.GetCostBreakdown()["fixed"]-tt.wantFixed) > 1e-9 {
				t.Fatalf("fixed breakdown = %v, want %v", resp.GetCostBreakdown()["fixed"], tt.wantFixed)
			}
			capCost, hasCap := resp.GetCostBreakdown()["capacity_units"]
			if hasCap != tt.hasCap {
				t.Fatalf("has capacity_units = %v, want %v (breakdown=%v)", hasCap, tt.hasCap, resp.GetCostBreakdown())
			}
			if tt.hasCap && math.Abs(capCost-tt.wantCap) > 1e-9 {
				t.Fatalf("capacity_units = %v, want %v", capCost, tt.wantCap)
			}
			if calls.Load() != tt.wantCalls {
				t.Fatalf("HTTP calls = %d, want %d", calls.Load(), tt.wantCalls)
			}
			detail := resp.GetBillingDetail()
			for _, sub := range tt.wantDetailSubs {
				if !strings.Contains(detail, sub) {
					t.Errorf("billing_detail = %q, want substring %q", detail, sub)
				}
			}
			for _, ban := range tt.banDetailSubs {
				if strings.Contains(detail, ban) {
					t.Errorf("billing_detail = %q, must not contain %q", detail, ban)
				}
			}
		})
	}
}

func TestAppGateway_QueryCountAndErrors(t *testing.T) {
	t.Parallel()

	t.Run("non-NotFound regional error stops without Global fallback", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			http.Error(w, "bad gateway", http.StatusBadGateway)
		}))
		t.Cleanup(server.Close)
		cached := newCalculatorTestCachedClient(t, server.URL)
		t.Cleanup(func() { cached.Close() })
		calc := NewCalculator(zerolog.Nop(), cached)

		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/ApplicationGateway",
				Region:       "eastus",
				Sku:          "Standard_v2",
			},
		})
		if status.Code(err) == codes.OK || status.Code(err) == codes.NotFound {
			t.Fatalf("code = %s, want upstream error", status.Code(err))
		}
		if got := calls.Load(); got != 1 {
			t.Fatalf("HTTP calls = %d, want 1", got)
		}
	})

	t.Run("mixed currency between fixed and capacity_units returns InvalidArgument", func(t *testing.T) {
		t.Parallel()

		rows := []azureclient.PriceItem{
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.20,
				ArmRegionName: "eastus",
				ServiceName:   "Application Gateway",
				ProductName:   "Application Gateway Standard v2",
				SkuName:       "Standard",
				MeterName:     "Standard Fixed Cost",
				UnitOfMeasure: "1/Hour",
				Type:          "Consumption",
			},
			{
				CurrencyCode:  "EUR",
				RetailPrice:   0.008,
				ArmRegionName: "eastus",
				ServiceName:   "Application Gateway",
				ProductName:   "Application Gateway Standard v2",
				SkuName:       "Standard",
				MeterName:     "Standard Capacity Units",
				UnitOfMeasure: "1/Hour",
				Type:          "Consumption",
			},
		}
		calc := newRegionalGlobalCalc(t, rows, nil, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/ApplicationGateway",
				Region:       "eastus",
				Sku:          "Standard_v2",
				Tags:         map[string]string{"sku.capacity": "2"},
			},
		})
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "currencies") {
			t.Fatalf("err = %v, want InvalidArgument naming currencies", err)
		}
	})

	t.Run("ambiguous fixed cost rows return InvalidArgument", func(t *testing.T) {
		t.Parallel()

		rows := []azureclient.PriceItem{
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.20,
				ArmRegionName: "eastus",
				ServiceName:   "Application Gateway",
				ProductName:   "Application Gateway Standard v2",
				SkuName:       "Standard",
				MeterName:     "Standard Fixed Cost",
				UnitOfMeasure: "1/Hour",
				Type:          "Consumption",
			},
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.25,
				ArmRegionName: "eastus",
				ServiceName:   "Application Gateway",
				ProductName:   "Application Gateway Standard v2",
				SkuName:       "Standard",
				MeterName:     "Standard Fixed Cost",
				UnitOfMeasure: "1/Hour",
				Type:          "Consumption",
			},
		}
		calc := newRegionalGlobalCalc(t, rows, nil, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/ApplicationGateway",
				Region:       "eastus",
				Sku:          "Standard_v2",
			},
		})
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "ambiguous") {
			t.Fatalf("err = %v, want InvalidArgument mentioning ambiguous", err)
		}
	})

	t.Run("only decoy rows return NotFound", func(t *testing.T) {
		t.Parallel()

		all := appGatewayFixture("eastus")
		decoys := all[:8]
		calc := newRegionalGlobalCalc(t, decoys, decoys, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/ApplicationGateway",
				Region:       "eastus",
				Sku:          "Standard_v2",
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
	})
}

func TestAppGateway_AllRPCs_AgreeOnValidAndRefusedInputs(t *testing.T) {
	t.Parallel()

	regionalRows := appGatewayFixture("eastus")
	globalRows := appGatewayFixture("Global")
	ctx := context.Background()

	t.Run("valid input shapes agree across all six RPCs", func(t *testing.T) {
		t.Parallel()

		shapes := []struct {
			name         string
			desc         *finfocusv1.ResourceDescriptor
			estimateAttr map[string]any
			wantRate     float64
			wantMonthly  float64
		}{
			{
				name: "descriptor Sku",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Region:       "eastus",
					Sku:          "Standard_v2",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard_v2"},
				wantRate:     0.20,
				wantMonthly:  0.20 * pluginsdk.HoursPerMonth,
			},
			{
				name: "flat tags",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/applicationGateway:ApplicationGateway",
					Region:       "eastus",
					Tags:         map[string]string{"sku": "WAF_v2"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "WAF_v2"},
				wantRate:     0.36,
				wantMonthly:  0.36 * pluginsdk.HoursPerMonth,
			},
			{
				name: "dotted tags with capacity",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzureNative,
					ResourceType: "azure-native:network:ApplicationGateway",
					Region:       "eastus",
					Tags:         map[string]string{"sku.name": "Standard_v2", "sku.capacity": "2"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku.name": "Standard_v2", "sku.capacity": "2"},
				wantRate:     0.20,
				wantMonthly:  0.20*pluginsdk.HoursPerMonth + 0.008*20*pluginsdk.HoursPerMonth,
			},
			{
				name: "attributes object with autoscale",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:ApplicationGateway",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":                    map[string]any{"name": "Basic", "tier": "Basic"},
						"autoscaleConfiguration": map[string]any{"minCapacity": 1, "maxCapacity": 5},
					}),
				},
				estimateAttr: map[string]any{
					"location":               "eastus",
					"sku":                    map[string]any{"name": "Basic", "tier": "Basic"},
					"autoscaleConfiguration": map[string]any{"minCapacity": 1, "maxCapacity": 5},
				},
				wantRate:    0.0225,
				wantMonthly: 0.0225*pluginsdk.HoursPerMonth + 0.008*10*pluginsdk.HoursPerMonth,
			},
		}

		for _, tc := range shapes {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				calc := newRegionalGlobalCalc(t, regionalRows, globalRows, nil)
				calc.SetBillingAccountID("ba-appgw")

				sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: tc.desc})
				if err != nil || !sup.GetSupported() {
					t.Fatalf("Supports() = (%v, %q, %v), want supported", sup.GetSupported(), sup.GetReason(), err)
				}
				dry, err := calc.DryRun(ctx, &finfocusv1.DryRunRequest{Resource: tc.desc})
				if err != nil {
					t.Fatalf("DryRun() error = %v", err)
				}
				assertSupportedDryRun(t, dry)

				proj, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: tc.desc})
				if err != nil {
					t.Fatalf("GetProjectedCost() error = %v", err)
				}
				if math.Abs(proj.GetCostPerMonth()-tc.wantMonthly) > 1e-9 {
					t.Fatalf("projected = %v, want %v", proj.GetCostPerMonth(), tc.wantMonthly)
				}

				est, err := calc.EstimateCost(
					ctx,
					newEstimateCostRequest(t, tc.desc.GetResourceType(), tc.estimateAttr),
				)
				if err != nil {
					t.Fatalf("EstimateCost() error = %v", err)
				}
				if math.Abs(est.GetCostMonthly()-tc.wantMonthly) > 1e-9 {
					t.Fatalf("estimate = %v, want %v", est.GetCostMonthly(), tc.wantMonthly)
				}

				start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
				actual, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
					ResourceId:       "appgw-1",
					Resource:         tc.desc,
					Start:            timestamppb.New(start),
					End:              timestamppb.New(start.Add(24 * time.Hour)),
					BillingAccountId: "ba-appgw",
				})
				if err != nil {
					t.Fatalf("GetActualCost() error = %v", err)
				}
				wantActual := tc.wantMonthly * (24.0 / pluginsdk.HoursPerMonth)
				res := actual.GetResults()[0]
				if math.Abs(res.GetCost()-wantActual) > 1e-9 {
					t.Fatalf("actual = %v, want %v", res.GetCost(), wantActual)
				}
				rec := res.GetFocusRecord()
				if rec == nil {
					t.Fatal("FocusRecord is nil")
				}
				if err := pluginsdk.ValidateFocusRecord(rec); err != nil {
					t.Fatalf("ValidateFocusRecord() error = %v", err)
				}
				if rec.GetServiceName() != "Application Gateway" ||
					rec.GetServiceCategory() != finfocusv1.FocusServiceCategory_FOCUS_SERVICE_CATEGORY_NETWORK ||
					rec.GetServiceSubcategory() != "Application Networking" {
					t.Fatalf("FOCUS service = %q / %s / %q",
						rec.GetServiceName(), rec.GetServiceCategory(), rec.GetServiceSubcategory())
				}

				specResp, err := calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: tc.desc})
				if err != nil {
					t.Fatalf("GetPricingSpec() error = %v", err)
				}
				spec := specResp.GetSpec()
				if err := plugintesting.ValidatePricingSpec(spec); err != nil {
					t.Fatalf("ValidatePricingSpec() error = %v", err)
				}
				if spec.GetBillingMode() != billingModePerHour ||
					spec.GetUnit() != specUnitHourName ||
					spec.GetRatePerUnit() != tc.wantRate {
					t.Fatalf("spec = %s/%s/%v, want per_hour/hour/%v",
						spec.GetBillingMode(), spec.GetUnit(), spec.GetRatePerUnit(), tc.wantRate)
				}
				if !hasHint(spec.GetMetricHints(), "sku.capacity") ||
					!hasHint(spec.GetMetricHints(), "autoscaleConfiguration.minCapacity") {
					t.Fatalf("metric_hints = %v, want capacity hints", spec.GetMetricHints())
				}
				if !containsText(spec.GetAssumptions(), "730 hours") {
					t.Fatalf("assumptions = %v, want 730 hours", spec.GetAssumptions())
				}
			})
		}
	})

	t.Run("refused inputs agree across all six RPCs", func(t *testing.T) {
		t.Parallel()

		refused := []struct {
			name         string
			desc         *finfocusv1.ResourceDescriptor
			estimateAttr map[string]any
			wantSub      string
		}{
			{
				name: "missing region",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Sku:          "Standard_v2",
				},
				estimateAttr: map[string]any{"sku": "Standard_v2"},
				wantSub:      "region",
			},
			{
				name: "missing SKU",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Region:       "eastus",
				},
				estimateAttr: map[string]any{"location": "eastus"},
				wantSub:      "sku",
			},
			{
				name: "one-field sku object with only capacity reports missing sku",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:ApplicationGateway",
					Region:       "eastus",
					Attributes:   mustAttributes(t, map[string]any{"sku": map[string]any{"capacity": 2}}),
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": map[string]any{"capacity": 2}},
				wantSub:      "sku",
			},
			{
				name: "retired v1 Standard_Small",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Region:       "eastus",
					Sku:          "Standard_Small",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard_Small"},
				wantSub:      "retired v1",
			},
			{
				name: "retired v1 Standard_Medium",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Region:       "eastus",
					Tags:         map[string]string{"sku.name": "Standard_Medium"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku.name": "Standard_Medium"},
				wantSub:      "retired v1",
			},
			{
				name: "retired v1 Standard_Large",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Region:       "eastus",
					Sku:          "standard_large",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "standard_large"},
				wantSub:      "retired v1",
			},
			{
				name: "retired v1 WAF_Medium",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Region:       "eastus",
					Sku:          "WAF_Medium",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "WAF_Medium"},
				wantSub:      "retired v1",
			},
			{
				name: "retired v1 WAF_Large",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Region:       "eastus",
					Sku:          "WAF_Large",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "WAF_Large"},
				wantSub:      "retired v1",
			},
			{
				name: "retired v1 tier Standard",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:ApplicationGateway",
					Region:       "eastus",
					Attributes:   mustAttributes(t, map[string]any{"sku": map[string]any{"tier": "Standard"}}),
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": map[string]any{"tier": "Standard"}},
				wantSub:      "retired v1",
			},
			{
				name: "retired v1 tier WAF",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:ApplicationGateway",
					Region:       "eastus",
					Tags:         map[string]string{"sku.tier": "WAF"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku.tier": "WAF"},
				wantSub:      "retired v1",
			},
			{
				name: "unrecognized SKU names accepted values",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Region:       "eastus",
					Sku:          "Enterprise_v3",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Enterprise_v3"},
				wantSub:      "Standard_v2",
			},
			{
				name: "negative sku.capacity",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Region:       "eastus",
					Sku:          "Standard_v2",
					Tags:         map[string]string{"sku.capacity": "-1"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard_v2", "sku.capacity": "-1"},
				wantSub:      "sku.capacity",
			},
			{
				name: "sku.capacity above the v2 limit",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Region:       "eastus",
					Sku:          "Standard_v2",
					Tags:         map[string]string{"sku.capacity": "126"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard_v2", "sku.capacity": "126"},
				wantSub:      "125",
			},
			{
				name: "minCapacity large enough to overflow",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Region:       "eastus",
					Sku:          "Standard_v2",
					Tags:         map[string]string{"autoscaleConfiguration.minCapacity": "1000000000000000000"},
				},
				estimateAttr: map[string]any{
					"location": "eastus", "sku": "Standard_v2",
					"autoscaleConfiguration.minCapacity": "1000000000000000000",
				},
				wantSub: "125",
			},
			{
				name: "non-integer sku.capacity",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/ApplicationGateway",
					Region:       "eastus",
					Sku:          "Standard_v2",
					Tags:         map[string]string{"sku.capacity": "1.5"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard_v2", "sku.capacity": "1.5"},
				wantSub:      "sku.capacity",
			},
			{
				name: "negative autoscale minCapacity",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:ApplicationGateway",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":                    map[string]any{"name": "Standard_v2"},
						"autoscaleConfiguration": map[string]any{"minCapacity": -2},
					}),
				},
				estimateAttr: map[string]any{
					"location":               "eastus",
					"sku":                    map[string]any{"name": "Standard_v2"},
					"autoscaleConfiguration": map[string]any{"minCapacity": -2},
				},
				wantSub: "autoscaleConfiguration.minCapacity",
			},
			{
				name: "non-integer autoscale minCapacity",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:ApplicationGateway",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":                    map[string]any{"name": "Standard_v2"},
						"autoscaleConfiguration": map[string]any{"minCapacity": 2.5},
					}),
				},
				estimateAttr: map[string]any{
					"location":               "eastus",
					"sku":                    map[string]any{"name": "Standard_v2"},
					"autoscaleConfiguration": map[string]any{"minCapacity": 2.5},
				},
				wantSub: "autoscaleConfiguration.minCapacity",
			},
		}

		for _, tc := range refused {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				calc := newRegionalGlobalCalc(t, regionalRows, globalRows, nil)
				assertAllRPCsRefuseInvalidArgument(t, ctx, calc, tc.desc, tc.estimateAttr, tc.wantSub)
			})
		}
	})
}

func TestAppGateway_NearMissTokens_ReturnUnimplemented(t *testing.T) {
	t.Parallel()

	calc := newRegionalGlobalCalc(t, appGatewayFixture("eastus"), nil, nil)
	tokens := []string{
		"ApplicationGateway",
		"network/ApplicationGatewayV2",
		"azure:network/applicationGateway:ApplicationGatewayExtra",
		"azure-native:network:ApplicationGatewayPrivateEndpointConnection",
	}
	assertTokensUnimplementedEverywhere(t, calc, tokens)
}

func TestAppGateway_LegacyActualTags_MatchesProjected(t *testing.T) {
	t.Parallel()

	calc := newRegionalGlobalCalc(t, appGatewayFixture("eastus"), nil, nil)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	resp, err := calc.GetActualCost(context.Background(), &finfocusv1.GetActualCostRequest{
		ResourceId: "appgw-legacy",
		Tags: map[string]string{
			"resource_type": "azure:network/applicationGateway:ApplicationGateway",
			"region":        "eastus",
			"sku.name":      "WAF_v2",
			"sku.capacity":  "2",
		},
		Start: timestamppb.New(start),
		End:   timestamppb.New(start.Add(pluginsdk.HoursPerMonth * time.Hour)),
	})
	if err != nil {
		t.Fatalf("GetActualCost() error = %v", err)
	}
	want := 0.36*pluginsdk.HoursPerMonth + 0.0144*20*pluginsdk.HoursPerMonth
	if got := resp.GetResults()[0].GetCost(); math.Abs(got-want) > 1e-9 {
		t.Fatalf("legacy actual cost = %v, want %v", got, want)
	}
}
