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

func bastionFixture(region string) []azureclient.PriceItem {
	return []azureclient.PriceItem{
		// Decoys that must never be selected.
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.087,
			ArmRegionName: region,
			ServiceName:   "Azure Bastion",
			ProductName:   "Azure Bastion",
			SkuName:       "Standard",
			MeterName:     "Data Transfer Out",
			UnitOfMeasure: "1 GB",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.05,
			ArmRegionName: region,
			ServiceName:   "Azure Bastion",
			ProductName:   "Azure Bastion",
			SkuName:       "Premium",
			MeterName:     "SSH Vision",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.05,
			ArmRegionName: region,
			ServiceName:   "Azure Bastion",
			ProductName:   "Azure Bastion",
			SkuName:       "Premium",
			MeterName:     "RDP Vision",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:     "USD",
			RetailPrice:      0.10,
			ArmRegionName:    region,
			ServiceName:      "Azure Bastion",
			ProductName:      "Azure Bastion",
			SkuName:          "Basic",
			MeterName:        "Basic Gateway",
			UnitOfMeasure:    "1 Hour",
			Type:             "Consumption",
			EffectiveEndDate: "2024-01-01T00:00:00Z",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.12,
			ArmRegionName: region,
			ServiceName:   "Azure Bastion",
			ProductName:   "Azure Bastion",
			SkuName:       "Standard",
			MeterName:     "Standard Gateway",
			UnitOfMeasure: "1 Hour",
			Type:          "Reservation",
		},
		// Live rows.
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.19,
			ArmRegionName: region,
			ServiceName:   "Azure Bastion",
			ProductName:   "Azure Bastion",
			SkuName:       "Basic",
			MeterName:     "Basic Gateway",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.29,
			ArmRegionName: region,
			ServiceName:   "Azure Bastion",
			ProductName:   "Azure Bastion",
			SkuName:       "Standard",
			MeterName:     "Standard Gateway",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.14,
			ArmRegionName: region,
			ServiceName:   "Azure Bastion",
			ProductName:   "Azure Bastion",
			SkuName:       "Standard",
			MeterName:     "Standard Additional Gateway",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.45,
			ArmRegionName: region,
			ServiceName:   "Azure Bastion",
			ProductName:   "Azure Bastion",
			SkuName:       "Premium",
			MeterName:     "Premium Gateway",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.22,
			ArmRegionName: region,
			ServiceName:   "Azure Bastion",
			ProductName:   "Azure Bastion",
			SkuName:       "Premium",
			MeterName:     "Premium Additional Gateway",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
	}
}

func TestGetProjectedCost_Bastion_PricesEverySKUAndScaleUnits(t *testing.T) {
	t.Parallel()

	regionalRows := bastionFixture("eastus")
	globalRows := bastionFixture("Global")

	tests := []struct {
		name           string
		regional       []azureclient.PriceItem
		global         []azureclient.PriceItem
		desc           *finfocusv1.ResourceDescriptor
		wantGateway    float64
		wantAdditional float64
		hasAdditional  bool
		wantCalls      int32
		wantDetailSubs []string
		banDetailSubs  []string
	}{
		{
			name:     "canonical missing SKU assumes Basic on regional page",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/BastionHost",
				Region:       "eastus",
			},
			wantGateway:    0.19 * pluginsdk.HoursPerMonth,
			wantCalls:      1,
			wantDetailSubs: []string{"Basic", "assumed Basic", "data transfer"},
			banDetailSubs:  []string{"using Global prices"},
		},
		{
			name:     "classic compute token missing SKU assumes Basic on Global fallback",
			regional: nil,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure:compute/bastionHost:BastionHost",
				Region:       "eastus",
			},
			wantGateway:    0.19 * pluginsdk.HoursPerMonth,
			wantCalls:      2,
			wantDetailSubs: []string{"Basic", "assumed Basic", "Global", "data transfer"},
		},
		{
			name:     "Basic with explicit scaleUnits 2",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzureNative,
				ResourceType: "azure-native:network:BastionHost",
				Region:       "eastus",
				Tags:         map[string]string{"sku.name": "basic", "scaleUnits": "2"},
			},
			wantGateway:    0.19 * pluginsdk.HoursPerMonth,
			wantCalls:      1,
			wantDetailSubs: []string{"Basic", "data transfer"},
			banDetailSubs:  []string{"assumed"},
		},
		{
			name:     "Standard with scaleUnits 2 has no additional component",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/BastionHost",
				Region:       "eastus",
				Sku:          "Standard",
				Tags:         map[string]string{"scaleUnits": "2"},
			},
			wantGateway:    0.29 * pluginsdk.HoursPerMonth,
			wantCalls:      1,
			wantDetailSubs: []string{"Standard", "data transfer"},
		},
		{
			name:     "Standard with scaleUnits 5 adds 3 additional scale units",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure:compute/bastionHost:BastionHost",
				Region:       "eastus",
				Tags:         map[string]string{"sku": "standard", "scaleUnits": "5"},
			},
			wantGateway:    0.29 * pluginsdk.HoursPerMonth,
			wantAdditional: 3 * 0.14 * pluginsdk.HoursPerMonth,
			hasAdditional:  true,
			wantCalls:      1,
			wantDetailSubs: []string{"Standard", "5 scale units", "data transfer"},
		},
		{
			name:     "Premium with scaleUnits 50 via native attributes on Global fallback",
			regional: nil,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzureNative,
				ResourceType: "AZURE-NATIVE:NETWORK:BASTIONHOST",
				Region:       "eastus",
				Attributes: mustAttributes(t, map[string]any{
					"sku":        map[string]any{"name": "Premium"},
					"scaleUnits": 50,
				}),
			},
			wantGateway:    0.45 * pluginsdk.HoursPerMonth,
			wantAdditional: 48 * 0.22 * pluginsdk.HoursPerMonth,
			hasAdditional:  true,
			wantCalls:      2,
			wantDetailSubs: []string{"Premium", "Global", "50 scale units", "data transfer"},
		},
		{
			name:     "Developer quotes zero with zero HTTP requests",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure-native:network:BastionHost",
				Region:       "eastus",
				Attributes:   mustAttributes(t, map[string]any{"sku": map[string]any{"name": "developer"}}),
			},
			wantGateway:    0,
			wantCalls:      0,
			wantDetailSubs: []string{"Developer", "free", "data transfer"},
		},
		{
			name:     "classic unknown SKU placeholder assumes Basic",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure:compute/bastionHost:BastionHost",
				Region:       "eastus",
				Sku:          pulumiUnknownValue,
				Tags:         map[string]string{"scaleUnits": pulumiUnknownValue},
			},
			wantGateway:    0.19 * pluginsdk.HoursPerMonth,
			wantCalls:      1,
			wantDetailSubs: []string{"Basic", "assumed Basic"},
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
			wantMonthly := tt.wantGateway + tt.wantAdditional
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), wantMonthly)
			}
			if math.Abs(resp.GetCostBreakdown()["gateway"]-tt.wantGateway) > 1e-9 {
				t.Fatalf("gateway breakdown = %v, want %v", resp.GetCostBreakdown()["gateway"], tt.wantGateway)
			}
			addCost, hasAdd := resp.GetCostBreakdown()["additional_scale_units"]
			if hasAdd != tt.hasAdditional {
				t.Fatalf(
					"has additional_scale_units = %v, want %v (breakdown=%v)",
					hasAdd,
					tt.hasAdditional,
					resp.GetCostBreakdown(),
				)
			}
			if tt.hasAdditional && math.Abs(addCost-tt.wantAdditional) > 1e-9 {
				t.Fatalf("additional_scale_units = %v, want %v", addCost, tt.wantAdditional)
			}
			if calls.Load() != tt.wantCalls {
				t.Fatalf("HTTP calls = %d, want %d", calls.Load(), tt.wantCalls)
			}
			detail := strings.ToLower(resp.GetBillingDetail())
			for _, sub := range tt.wantDetailSubs {
				if !strings.Contains(detail, strings.ToLower(sub)) {
					t.Errorf("billing_detail = %q, want substring %q", resp.GetBillingDetail(), sub)
				}
			}
			for _, ban := range tt.banDetailSubs {
				if strings.Contains(detail, strings.ToLower(ban)) {
					t.Errorf("billing_detail = %q, must not contain %q", resp.GetBillingDetail(), ban)
				}
			}
		})
	}
}

func TestBastion_DeveloperZeroFlow_MatchesAKSFreeAcrossAllRPCs(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	var calls atomic.Int32
	calc := newRegionalGlobalCalc(t, nil, nil, &calls)
	calc.SetBillingAccountID("ba-bastion-dev")

	desc := &finfocusv1.ResourceDescriptor{
		Provider:     providerAzure,
		ResourceType: "azure-native:network:BastionHost",
		Region:       "eastus",
		Attributes:   mustAttributes(t, map[string]any{"sku": map[string]any{"name": "Developer"}}),
	}

	sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: desc})
	if err != nil || !sup.GetSupported() {
		t.Fatalf("Supports() = (%v, %q, %v), want supported", sup.GetSupported(), sup.GetReason(), err)
	}
	dry, err := calc.DryRun(ctx, &finfocusv1.DryRunRequest{Resource: desc})
	if err != nil {
		t.Fatalf("DryRun() error = %v", err)
	}
	assertSupportedDryRun(t, dry)

	proj, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: desc})
	if err != nil {
		t.Fatalf("GetProjectedCost() error = %v", err)
	}
	if proj.GetCostPerMonth() != 0 || proj.GetUnitPrice() != 0 {
		t.Fatalf("projected = %v/%v, want 0/0", proj.GetCostPerMonth(), proj.GetUnitPrice())
	}

	est, err := calc.EstimateCost(ctx, newEstimateCostRequest(t, desc.GetResourceType(), map[string]any{
		"location": "eastus",
		"sku":      map[string]any{"name": "Developer"},
	}))
	if err != nil {
		t.Fatalf("EstimateCost() error = %v", err)
	}
	if est.GetCostMonthly() != 0 {
		t.Fatalf("estimate = %v, want 0", est.GetCostMonthly())
	}

	specResp, err := calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: desc})
	if err != nil {
		t.Fatalf("GetPricingSpec() error = %v", err)
	}
	spec := specResp.GetSpec()
	if err := plugintesting.ValidatePricingSpec(spec); err != nil {
		t.Fatalf("ValidatePricingSpec() error = %v", err)
	}
	if spec.GetBillingMode() != billingModePerHour ||
		spec.GetUnit() != specUnitHourName ||
		spec.GetRatePerUnit() != 0 ||
		spec.GetSku() != "Developer" {
		t.Fatalf("spec = %s/%s/%v sku=%q, want per_hour/hour/0 Developer",
			spec.GetBillingMode(), spec.GetUnit(), spec.GetRatePerUnit(), spec.GetSku())
	}

	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	actual, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
		ResourceId:       "bastion-dev",
		Resource:         desc,
		Start:            timestamppb.New(start),
		End:              timestamppb.New(start.Add(24 * time.Hour)),
		BillingAccountId: "ba-bastion-dev",
	})
	if err != nil {
		t.Fatalf("GetActualCost() error = %v", err)
	}
	res := actual.GetResults()[0]
	if res.GetCost() != 0 {
		t.Fatalf("actual cost = %v, want 0", res.GetCost())
	}
	rec := res.GetFocusRecord()
	if rec == nil {
		t.Fatal("FocusRecord is nil, want FOCUS record like AKS Free")
	}
	if err := pluginsdk.ValidateFocusRecord(rec); err != nil {
		t.Fatalf("ValidateFocusRecord() error = %v", err)
	}
	if rec.GetServiceName() != "Azure Bastion" ||
		rec.GetServiceCategory() != finfocusv1.FocusServiceCategory_FOCUS_SERVICE_CATEGORY_NETWORK ||
		rec.GetServiceSubcategory() != "Network Security" ||
		rec.GetListUnitPrice() != 0 ||
		rec.GetPricingQuantity() != 24 {
		t.Fatalf("FOCUS = %q/%s/%q price=%v qty=%v",
			rec.GetServiceName(), rec.GetServiceCategory(), rec.GetServiceSubcategory(),
			rec.GetListUnitPrice(), rec.GetPricingQuantity())
	}

	if calls.Load() != 0 {
		t.Fatalf("HTTP calls = %d, want 0 for Developer SKU", calls.Load())
	}
}

func TestBastion_QueryCountAndErrors(t *testing.T) {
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
				ResourceType: "network/BastionHost",
				Region:       "eastus",
				Sku:          "Standard",
			},
		})
		if status.Code(err) == codes.OK || status.Code(err) == codes.NotFound {
			t.Fatalf("code = %s, want upstream error", status.Code(err))
		}
		if got := calls.Load(); got != 1 {
			t.Fatalf("HTTP calls = %d, want 1", got)
		}
	})

	t.Run("mixed currency between gateway and additional_scale_units returns InvalidArgument", func(t *testing.T) {
		t.Parallel()

		rows := []azureclient.PriceItem{
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.29,
				ArmRegionName: "eastus",
				ServiceName:   "Azure Bastion",
				ProductName:   "Azure Bastion",
				SkuName:       "Standard",
				MeterName:     "Standard Gateway",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
			{
				CurrencyCode:  "EUR",
				RetailPrice:   0.14,
				ArmRegionName: "eastus",
				ServiceName:   "Azure Bastion",
				ProductName:   "Azure Bastion",
				SkuName:       "Standard",
				MeterName:     "Standard Additional Gateway",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
		}
		calc := newRegionalGlobalCalc(t, rows, nil, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/BastionHost",
				Region:       "eastus",
				Sku:          "Standard",
				Tags:         map[string]string{"scaleUnits": "4"},
			},
		})
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "currencies") {
			t.Fatalf("err = %v, want InvalidArgument naming currencies", err)
		}
	})

	t.Run("only decoy rows return NotFound", func(t *testing.T) {
		t.Parallel()

		decoys := bastionFixture("eastus")[:5]
		calc := newRegionalGlobalCalc(t, decoys, decoys, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/BastionHost",
				Region:       "eastus",
				Sku:          "Standard",
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
	})
}

func TestBastion_AllRPCs_AgreeOnValidAndRefusedInputs(t *testing.T) {
	t.Parallel()

	regionalRows := bastionFixture("eastus")
	globalRows := bastionFixture("Global")
	ctx := context.Background()

	t.Run("valid input shapes agree across all six RPCs", func(t *testing.T) {
		t.Parallel()

		shapes := []struct {
			name         string
			desc         *finfocusv1.ResourceDescriptor
			estimateAttr map[string]any
			wantRate     float64
			wantMonthly  float64
			hasExtra     bool
		}{
			{
				name: "descriptor Sku Basic",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/BastionHost",
					Region:       "eastus",
					Sku:          "Basic",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Basic"},
				wantRate:     0.19,
				wantMonthly:  0.19 * pluginsdk.HoursPerMonth,
			},
			{
				name: "flat classic tags Standard with 4 scaleUnits",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:compute/bastionHost:BastionHost",
					Region:       "eastus",
					Tags:         map[string]string{"sku": "Standard", "scaleUnits": "4"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard", "scaleUnits": "4"},
				wantRate:     0.29,
				wantMonthly:  (0.29 + 2*0.14) * pluginsdk.HoursPerMonth,
				hasExtra:     true,
			},
			{
				name: "dotted native tags Premium",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzureNative,
					ResourceType: "azure-native:network:BastionHost",
					Region:       "eastus",
					Tags:         map[string]string{"sku.name": "Premium"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku.name": "Premium"},
				wantRate:     0.45,
				wantMonthly:  0.45 * pluginsdk.HoursPerMonth,
			},
			{
				name: "attributes object native Standard with 3 scaleUnits",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:BastionHost",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":        map[string]any{"name": "Standard"},
						"scaleUnits": 3,
					}),
				},
				estimateAttr: map[string]any{
					"location":   "eastus",
					"sku":        map[string]any{"name": "Standard"},
					"scaleUnits": 3,
				},
				wantRate:    0.29,
				wantMonthly: (0.29 + 0.14) * pluginsdk.HoursPerMonth,
				hasExtra:    true,
			},
		}

		for _, tc := range shapes {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				calc := newRegionalGlobalCalc(t, regionalRows, globalRows, nil)
				calc.SetBillingAccountID("ba-bastion")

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
					ResourceId:       "bastion-1",
					Resource:         tc.desc,
					Start:            timestamppb.New(start),
					End:              timestamppb.New(start.Add(24 * time.Hour)),
					BillingAccountId: "ba-bastion",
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
				if rec.GetServiceName() != "Azure Bastion" ||
					rec.GetServiceCategory() != finfocusv1.FocusServiceCategory_FOCUS_SERVICE_CATEGORY_NETWORK ||
					rec.GetServiceSubcategory() != "Network Security" {
					t.Fatalf("FOCUS service = %q / %s / %q",
						rec.GetServiceName(), rec.GetServiceCategory(), rec.GetServiceSubcategory())
				}
				if !tc.hasExtra && rec.GetListUnitPrice() != tc.wantRate {
					t.Fatalf("FOCUS list_unit_price = %v, want %v", rec.GetListUnitPrice(), tc.wantRate)
				}
				if tc.hasExtra && rec.GetListUnitPrice() != 0 {
					t.Fatalf("FOCUS list_unit_price = %v, want 0 for multi-meter quote", rec.GetListUnitPrice())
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
				if !hasHint(spec.GetMetricHints(), "scaleUnits") {
					t.Fatalf("metric_hints = %v, want scaleUnits", spec.GetMetricHints())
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
					ResourceType: "network/BastionHost",
					Sku:          "Standard",
				},
				estimateAttr: map[string]any{"sku": "Standard"},
				wantSub:      "region",
			},
			{
				name: "native missing SKU is required",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:BastionHost",
					Region:       "eastus",
				},
				estimateAttr: map[string]any{"location": "eastus"},
				wantSub:      "sku",
			},
			{
				name: "unrecognized SKU names accepted values",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/BastionHost",
					Region:       "eastus",
					Sku:          "Enterprise",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Enterprise"},
				wantSub:      "Developer",
			},
			{
				name: "scaleUnits below 2",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/BastionHost",
					Region:       "eastus",
					Sku:          "Standard",
					Tags:         map[string]string{"scaleUnits": "1"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard", "scaleUnits": "1"},
				wantSub:      "scaleUnits",
			},
			{
				name: "scaleUnits above 50",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/BastionHost",
					Region:       "eastus",
					Sku:          "Standard",
					Tags:         map[string]string{"scaleUnits": "51"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard", "scaleUnits": "51"},
				wantSub:      "scaleUnits",
			},
			{
				name: "scaleUnits non-integer",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/BastionHost",
					Region:       "eastus",
					Sku:          "Standard",
					Tags:         map[string]string{"scaleUnits": "2.5"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard", "scaleUnits": "2.5"},
				wantSub:      "scaleUnits",
			},
			{
				name: "Basic with scaleUnits above 2",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/BastionHost",
					Region:       "eastus",
					Sku:          "Basic",
					Tags:         map[string]string{"scaleUnits": "3"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Basic", "scaleUnits": "3"},
				wantSub:      "Basic",
			},
			{
				name: "defaulted Basic on classic with scaleUnits above 2",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:compute/bastionHost:BastionHost",
					Region:       "eastus",
					Tags:         map[string]string{"scaleUnits": "3"},
				},
				estimateAttr: map[string]any{"location": "eastus", "scaleUnits": "3"},
				wantSub:      "Basic",
			},
			{
				name: "Developer with scaleUnits above 2",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/BastionHost",
					Region:       "eastus",
					Sku:          "Developer",
					Tags:         map[string]string{"scaleUnits": "3"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Developer", "scaleUnits": "3"},
				wantSub:      "Developer",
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

func TestBastion_NearMissTokens_ReturnUnimplemented(t *testing.T) {
	t.Parallel()

	calc := newRegionalGlobalCalc(t, bastionFixture("eastus"), nil, nil)
	tokens := []string{
		"BastionHost",
		"azure:network/bastionHost:BastionHost",
		"azure-native:compute:BastionHost",
		"network/BastionHostExtra",
	}
	assertTokensUnimplementedEverywhere(t, calc, tokens)
}

func TestBastion_LegacyActualTags_MatchesProjected(t *testing.T) {
	t.Parallel()

	calc := newRegionalGlobalCalc(t, bastionFixture("eastus"), nil, nil)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	resp, err := calc.GetActualCost(context.Background(), &finfocusv1.GetActualCostRequest{
		ResourceId: "bastion-legacy",
		Tags: map[string]string{
			"resource_type": "azure:compute/bastionHost:BastionHost",
			"region":        "eastus",
			"sku":           "Standard",
			"scaleUnits":    "4",
		},
		Start: timestamppb.New(start),
		End:   timestamppb.New(start.Add(pluginsdk.HoursPerMonth * time.Hour)),
	})
	if err != nil {
		t.Fatalf("GetActualCost() error = %v", err)
	}
	want := (0.29 + 2*0.14) * pluginsdk.HoursPerMonth
	if got := resp.GetResults()[0].GetCost(); math.Abs(got-want) > 1e-9 {
		t.Fatalf("legacy actual cost = %v, want %v", got, want)
	}
}
