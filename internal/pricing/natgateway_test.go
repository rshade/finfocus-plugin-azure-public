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
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

func natGatewayGlobalFixture() []azureclient.PriceItem {
	return []azureclient.PriceItem{
		{
			CurrencyCode:  "USD",
			RetailPrice:   4.0,
			UnitPrice:     4.0,
			ArmRegionName: "Global",
			ServiceName:   "NAT Gateway",
			ProductName:   "NAT Gateway",
			SkuName:       "StandardV2",
			MeterName:     "StandardV2 Log Enabled",
			UnitOfMeasure: "1/Month",
			Type:          "Consumption",
		},
		{
			CurrencyCode:     "USD",
			RetailPrice:      0.03,
			UnitPrice:        0.03,
			ArmRegionName:    "Global",
			ServiceName:      "NAT Gateway",
			ProductName:      "NAT Gateway",
			SkuName:          "Standard",
			MeterName:        "Standard Gateway",
			UnitOfMeasure:    "1 Hour",
			Type:             "Consumption",
			EffectiveEndDate: "2024-01-01T00:00:00Z",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   9.99,
			UnitPrice:     9.99,
			ArmRegionName: "Global",
			ServiceName:   "NAT Gateway",
			ProductName:   "NAT Gateway Decoy",
			SkuName:       "Standard",
			MeterName:     "Standard Gateway",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.02,
			UnitPrice:     0.02,
			ArmRegionName: "Global",
			ServiceName:   "NAT Gateway",
			ProductName:   "NAT Gateway",
			SkuName:       "Standard",
			MeterName:     "Standard Gateway",
			UnitOfMeasure: "1 Hour",
			Type:          "Reservation",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.045,
			UnitPrice:     0.045,
			ArmRegionName: "Global",
			ServiceName:   "NAT Gateway",
			ProductName:   "NAT Gateway",
			SkuName:       "Standard",
			MeterName:     "Standard Gateway",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.045,
			UnitPrice:     0.045,
			ArmRegionName: "Global",
			ServiceName:   "NAT Gateway",
			ProductName:   "NAT Gateway",
			SkuName:       "Standard",
			MeterName:     "Standard Data Processed",
			UnitOfMeasure: "1 GB",
			Type:          "Consumption",
		},
	}
}

func newRegionalGlobalCalc(
	t *testing.T,
	regional []azureclient.PriceItem,
	global []azureclient.PriceItem,
	calls *atomic.Int32,
) *Calculator {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls != nil {
			calls.Add(1)
		}
		filter := r.URL.Query().Get("$filter")
		var items []azureclient.PriceItem
		if strings.Contains(filter, "armRegionName eq 'Global'") {
			items = retailFakeItems(filter, global)
		} else {
			items = retailFakeItems(filter, regional)
		}
		writePricePage(t, w, azureclient.PriceResponse{Items: items, Count: len(items)})
	}))
	t.Cleanup(server.Close)
	cached := newCalculatorTestCachedClient(t, server.URL)
	t.Cleanup(func() { cached.Close() })
	return NewCalculator(zerolog.Nop(), cached)
}

func TestGetProjectedCost_NATGateway_PricesGatewayAndOptionalData(t *testing.T) {
	t.Parallel()

	globalRows := natGatewayGlobalFixture()
	regionalRows := []azureclient.PriceItem{
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.05,
			UnitPrice:     0.05,
			ArmRegionName: "eastus",
			ServiceName:   "NAT Gateway",
			ProductName:   "NAT Gateway",
			SkuName:       "Standard",
			MeterName:     "Standard Gateway",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.05,
			UnitPrice:     0.05,
			ArmRegionName: "eastus",
			ServiceName:   "NAT Gateway",
			ProductName:   "NAT Gateway",
			SkuName:       "Standard",
			MeterName:     "Standard Data Processed",
			UnitOfMeasure: "1 GB",
			Type:          "Consumption",
		},
	}

	tests := []struct {
		name           string
		regional       []azureclient.PriceItem
		global         []azureclient.PriceItem
		desc           *finfocusv1.ResourceDescriptor
		wantMonthly    float64
		wantGateway    float64
		wantData       float64
		hasData        bool
		wantDetailSubs []string
		banDetailSubs  []string
	}{
		{
			name:     "canonical default SKU Global fallback omits data",
			regional: nil,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/NatGateway",
				Region:       "eastus",
			},
			wantMonthly:    0.045 * pluginsdk.HoursPerMonth,
			wantGateway:    0.045 * pluginsdk.HoursPerMonth,
			wantDetailSubs: []string{"Global", "data processed omitted"},
		},
		{
			name:     "classic skuName case-insensitive with data_processed_gb",
			regional: nil,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "AZURE:NETWORK/NATGATEWAY:NATGATEWAY",
				Region:       "eastus",
				Tags:         map[string]string{"skuName": "standard", "data_processed_gb": "100"},
			},
			wantMonthly:    0.045*pluginsdk.HoursPerMonth + 100*0.045,
			wantGateway:    0.045 * pluginsdk.HoursPerMonth,
			wantData:       100 * 0.045,
			hasData:        true,
			wantDetailSubs: []string{"Global", "100 GB data processed"},
		},
		{
			name:     "native dotted sku.name with dataProcessedGb alias",
			regional: nil,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzureNative,
				ResourceType: "azure-native:network:NatGateway",
				Region:       "westeurope",
				Tags:         map[string]string{"sku.name": "Standard", "dataProcessedGb": "250"},
			},
			wantMonthly:    0.045*pluginsdk.HoursPerMonth + 250*0.045,
			wantGateway:    0.045 * pluginsdk.HoursPerMonth,
			wantData:       250 * 0.045,
			hasData:        true,
			wantDetailSubs: []string{"Global", "250 GB data processed"},
		},
		{
			name:     "native attributes object with unknown SKU and unknown data defaults to Standard",
			regional: nil,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure-native:network:NatGateway",
				Region:       "eastus",
				Sku:          pulumiUnknownValue,
				Attributes: mustAttributes(t, map[string]any{
					"sku":               map[string]any{"name": pulumiUnknownValue},
					"data_processed_gb": pulumiUnknownValue,
				}),
			},
			wantMonthly:    0.045 * pluginsdk.HoursPerMonth,
			wantGateway:    0.045 * pluginsdk.HoursPerMonth,
			wantDetailSubs: []string{"Global", "data processed omitted"},
		},
		{
			name:     "zero data_processed_gb omits data component",
			regional: nil,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/NatGateway",
				Region:       "eastus",
				Sku:          "Standard",
				Tags:         map[string]string{"data_processed_gb": "0"},
			},
			wantMonthly:    0.045 * pluginsdk.HoursPerMonth,
			wantGateway:    0.045 * pluginsdk.HoursPerMonth,
			wantDetailSubs: []string{"0 GB data processed"},
			banDetailSubs:  []string{"data processed omitted"},
		},
		{
			name:     "regional page used when published",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/NatGateway",
				Region:       "eastus",
				Sku:          "Standard",
			},
			wantMonthly:    0.05 * pluginsdk.HoursPerMonth,
			wantGateway:    0.05 * pluginsdk.HoursPerMonth,
			wantDetailSubs: []string{"eastus", "data processed omitted"},
			banDetailSubs:  []string{"using Global prices"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc := newRegionalGlobalCalc(t, tt.regional, tt.global, nil)
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: tt.desc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if err := pluginsdk.ValidateGetProjectedCostResponse(resp); err != nil {
				t.Fatalf("ValidateGetProjectedCostResponse() error = %v", err)
			}
			if math.Abs(resp.GetCostPerMonth()-tt.wantMonthly) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), tt.wantMonthly)
			}
			if math.Abs(resp.GetCostBreakdown()["gateway"]-tt.wantGateway) > 1e-9 {
				t.Fatalf("gateway breakdown = %v, want %v", resp.GetCostBreakdown()["gateway"], tt.wantGateway)
			}
			dataCost, hasData := resp.GetCostBreakdown()["data_processed"]
			if hasData != tt.hasData {
				t.Fatalf(
					"has data_processed = %v, want %v (breakdown=%v)",
					hasData,
					tt.hasData,
					resp.GetCostBreakdown(),
				)
			}
			if tt.hasData && math.Abs(dataCost-tt.wantData) > 1e-9 {
				t.Fatalf("data_processed = %v, want %v", dataCost, tt.wantData)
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

func TestNATGateway_QueryCount_AtMostTwoRequests(t *testing.T) {
	t.Parallel()

	globalRows := natGatewayGlobalFixture()

	t.Run("regional miss and Global fallback with data makes two requests", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32
		calc := newRegionalGlobalCalc(t, nil, globalRows, &calls)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/NatGateway",
				Region:       "eastus",
				Tags:         map[string]string{"data_processed_gb": "50"},
			},
		})
		if err != nil {
			t.Fatalf("GetProjectedCost() error = %v", err)
		}
		if got := calls.Load(); got > 2 || got == 0 {
			t.Fatalf("HTTP calls = %d, want 1..2", got)
		}
		if got := calls.Load(); got != 2 {
			t.Fatalf("HTTP calls = %d, want 2 (regional miss + Global)", got)
		}
	})

	t.Run("region Global makes one request", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32
		calc := newRegionalGlobalCalc(t, nil, globalRows, &calls)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/NatGateway",
				Region:       "Global",
			},
		})
		if err != nil {
			t.Fatalf("GetProjectedCost() error = %v", err)
		}
		if got := calls.Load(); got != 1 {
			t.Fatalf("HTTP calls = %d, want 1", got)
		}
	})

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
				ResourceType: "network/NatGateway",
				Region:       "eastus",
			},
		})
		if status.Code(err) == codes.OK || status.Code(err) == codes.NotFound {
			t.Fatalf("code = %s, want upstream error", status.Code(err))
		}
		if got := calls.Load(); got != 1 {
			t.Fatalf("HTTP calls = %d, want 1 (no Global fallback on non-NotFound error)", got)
		}
	})
}

func TestGetProjectedCost_NATGateway_AmbiguityAndDecoyRejection(t *testing.T) {
	t.Parallel()

	t.Run("ambiguous gateway rows return InvalidArgument", func(t *testing.T) {
		t.Parallel()

		rows := []azureclient.PriceItem{
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.045,
				ServiceName:   "NAT Gateway",
				ProductName:   "NAT Gateway",
				SkuName:       "Standard",
				MeterName:     "Standard Gateway",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.055,
				ServiceName:   "NAT Gateway",
				ProductName:   "NAT Gateway",
				SkuName:       "Standard",
				MeterName:     "Standard Gateway",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
		}
		calc := newRegionalGlobalCalc(t, nil, rows, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/NatGateway",
				Region:       "eastus",
			},
		})
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "ambiguous") {
			t.Fatalf("err = %v, want InvalidArgument mentioning ambiguous", err)
		}
	})

	t.Run("data meter in another currency is refused", func(t *testing.T) {
		t.Parallel()

		row := azureclient.PriceItem{
			CurrencyCode: "USD", RetailPrice: 0.045, ServiceName: "NAT Gateway", ProductName: "NAT Gateway",
			SkuName: "Standard", MeterName: "Standard Gateway", UnitOfMeasure: "1 Hour", Type: "Consumption",
		}
		data := row
		data.CurrencyCode, data.MeterName, data.UnitOfMeasure = "EUR", "Standard Data Processed", "1 GB"
		calc := newRegionalGlobalCalc(t, nil, []azureclient.PriceItem{row, data}, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/NatGateway",
				Region:       "eastus",
				Tags:         map[string]string{"data_processed_gb": "10"},
			},
		})
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "currencies") {
			t.Fatalf("err = %v, want InvalidArgument naming the currencies", err)
		}
	})

	t.Run("only decoy rows return NotFound", func(t *testing.T) {
		t.Parallel()

		decoys := []azureclient.PriceItem{
			{
				CurrencyCode:  "USD",
				RetailPrice:   4.0,
				ServiceName:   "NAT Gateway",
				ProductName:   "NAT Gateway",
				SkuName:       "StandardV2",
				MeterName:     "StandardV2 Log Enabled",
				UnitOfMeasure: "1/Month",
				Type:          "Consumption",
			},
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.09,
				ServiceName:   "NAT Gateway",
				ProductName:   "NAT Gateway",
				SkuName:       "StandardV2",
				MeterName:     "Standard Gateway",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
			{
				CurrencyCode:     "USD",
				RetailPrice:      0.045,
				ServiceName:      "NAT Gateway",
				ProductName:      "NAT Gateway",
				SkuName:          "Standard",
				MeterName:        "Standard Gateway",
				UnitOfMeasure:    "1 Hour",
				Type:             "Consumption",
				EffectiveEndDate: "2024-01-01T00:00:00Z",
			},
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.045,
				ServiceName:   "NAT Gateway",
				ProductName:   "Wrong Product",
				SkuName:       "Standard",
				MeterName:     "Standard Gateway",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.045,
				ServiceName:   "NAT Gateway",
				ProductName:   "NAT Gateway",
				SkuName:       "Standard",
				MeterName:     "Standard Gateway",
				UnitOfMeasure: "1/Month",
				Type:          "Consumption",
			},
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.045,
				ServiceName:   "NAT Gateway",
				ProductName:   "NAT Gateway",
				SkuName:       "Standard",
				MeterName:     "Standard Gateway",
				UnitOfMeasure: "1 Hour",
				Type:          "Reservation",
			},
		}
		calc := newRegionalGlobalCalc(t, nil, decoys, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/NatGateway",
				Region:       "eastus",
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
	})
}

func TestNATGateway_AllRPCs_AgreeOnValidAndRefusedInputs(t *testing.T) {
	t.Parallel()

	globalRows := natGatewayGlobalFixture()
	ctx := context.Background()

	t.Run("valid input shapes agree across all six RPCs", func(t *testing.T) {
		t.Parallel()

		shapes := []struct {
			name         string
			desc         *finfocusv1.ResourceDescriptor
			estimateAttr map[string]any
			wantMonthly  float64
			hasData      bool
		}{
			{
				name: "flat tags without data",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/natGateway:NatGateway",
					Region:       "eastus",
					Tags:         map[string]string{"skuName": "Standard"},
				},
				estimateAttr: map[string]any{"location": "eastus", "skuName": "Standard"},
				wantMonthly:  0.045 * pluginsdk.HoursPerMonth,
			},
			{
				name: "dotted tags with data",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzureNative,
					ResourceType: "azure-native:network:NatGateway",
					Region:       "eastus",
					Tags:         map[string]string{"sku.name": "Standard", "data_processed_gb": "100"},
				},
				estimateAttr: map[string]any{
					"location":          "eastus",
					"sku.name":          "Standard",
					"data_processed_gb": "100",
				},
				wantMonthly: 0.045*pluginsdk.HoursPerMonth + 100*0.045,
				hasData:     true,
			},
			{
				name: "attributes object",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:NatGateway",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":             map[string]any{"name": "Standard"},
						"dataProcessedGb": 50,
					}),
				},
				estimateAttr: map[string]any{
					"location":        "eastus",
					"sku":             map[string]any{"name": "Standard"},
					"dataProcessedGb": 50,
				},
				wantMonthly: 0.045*pluginsdk.HoursPerMonth + 50*0.045,
				hasData:     true,
			},
		}

		for _, tc := range shapes {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				calc := newRegionalGlobalCalc(t, nil, globalRows, nil)
				calc.SetBillingAccountID("ba-nat")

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
					ResourceId:       "nat-1",
					Resource:         tc.desc,
					Start:            timestamppb.New(start),
					End:              timestamppb.New(start.Add(24 * time.Hour)),
					BillingAccountId: "ba-nat",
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
				if rec.GetServiceName() != "Azure NAT Gateway" ||
					rec.GetServiceCategory() != finfocusv1.FocusServiceCategory_FOCUS_SERVICE_CATEGORY_NETWORK ||
					rec.GetServiceSubcategory() != "Network Connectivity" {
					t.Fatalf("FOCUS service = %q / %s / %q",
						rec.GetServiceName(), rec.GetServiceCategory(), rec.GetServiceSubcategory())
				}
				if !tc.hasData && rec.GetListUnitPrice() != 0.045 {
					t.Fatalf("FOCUS list_unit_price = %v, want 0.045", rec.GetListUnitPrice())
				}
				if tc.hasData && rec.GetListUnitPrice() != 0 {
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
					spec.GetRatePerUnit() != 0.045 {
					t.Fatalf("spec = %s/%s/%v, want per_hour/hour/0.045",
						spec.GetBillingMode(), spec.GetUnit(), spec.GetRatePerUnit())
				}
				if !hasHint(spec.GetMetricHints(), "data_processed_gb") {
					t.Fatalf("metric_hints = %v, want data_processed_gb", spec.GetMetricHints())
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
					ResourceType: "network/NatGateway",
					Sku:          "Standard",
				},
				estimateAttr: map[string]any{"sku": "Standard"},
				wantSub:      "region",
			},
			{
				name: "StandardV2 in descriptor Sku",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/NatGateway",
					Region:       "eastus",
					Sku:          "StandardV2",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "StandardV2"},
				wantSub:      "StandardV2",
			},
			{
				name: "StandardV2 lowercase in classic skuName",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/natGateway:NatGateway",
					Region:       "eastus",
					Tags:         map[string]string{"skuName": "standardv2"},
				},
				estimateAttr: map[string]any{"location": "eastus", "skuName": "standardv2"},
				wantSub:      "hourly",
			},
			{
				name: "StandardV2 in native attributes",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:NatGateway",
					Region:       "eastus",
					Attributes:   mustAttributes(t, map[string]any{"sku": map[string]any{"name": "StandardV2"}}),
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": map[string]any{"name": "StandardV2"}},
				wantSub:      "hourly",
			},
			{
				name: "other invalid SKU",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/NatGateway",
					Region:       "eastus",
					Sku:          "Basic",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Basic"},
				wantSub:      "Basic",
			},
			{
				name: "negative data_processed_gb",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/NatGateway",
					Region:       "eastus",
					Tags:         map[string]string{"data_processed_gb": "-5"},
				},
				estimateAttr: map[string]any{"location": "eastus", "data_processed_gb": "-5"},
				wantSub:      "data_processed_gb",
			},
		}

		for _, tc := range refused {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				calc := newRegionalGlobalCalc(t, nil, globalRows, nil)
				assertAllRPCsRefuseInvalidArgument(t, ctx, calc, tc.desc, tc.estimateAttr, tc.wantSub)
			})
		}
	})
}

func TestNATGateway_NearMissTokens_ReturnUnimplemented(t *testing.T) {
	t.Parallel()

	calc := newRegionalGlobalCalc(t, nil, natGatewayGlobalFixture(), nil)
	tokens := []string{
		"azure:network/natGatewayPublicIpAssociation:NatGatewayPublicIpAssociation",
		"azure:network/natGatewayPublicIpAssociation",
		"azure:network/subnetNatGatewayAssociation:SubnetNatGatewayAssociation",
		"azure:network/subnetNatGatewayAssociation",
		"NatGateway",
		"network/NatGatewayV2",
		"azure-native:network:NatGatewayAssociation",
	}
	assertTokensUnimplementedEverywhere(t, calc, tokens)
}

func assertAllRPCsRefuseInvalidArgument(
	t *testing.T,
	ctx context.Context,
	calc *Calculator,
	desc *finfocusv1.ResourceDescriptor,
	estimateAttr map[string]any,
	wantSub string,
) {
	t.Helper()

	sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: desc})
	if err != nil || sup.GetSupported() ||
		!strings.Contains(strings.ToLower(sup.GetReason()), strings.ToLower(wantSub)) {
		t.Errorf("Supports() = (%v, %q, %v), want unsupported naming %q",
			sup.GetSupported(), sup.GetReason(), err, wantSub)
	}
	dry, err := calc.DryRun(ctx, &finfocusv1.DryRunRequest{Resource: desc})
	if err != nil || !dry.GetResourceTypeSupported() || dry.GetConfigurationValid() ||
		!strings.Contains(strings.ToLower(strings.Join(dry.GetConfigurationErrors(), " ")), strings.ToLower(wantSub)) {
		t.Errorf("DryRun() = supported:%v valid:%v errs:%v err:%v, want supported & invalid naming %q",
			dry.GetResourceTypeSupported(), dry.GetConfigurationValid(), dry.GetConfigurationErrors(), err, wantSub)
	}

	checks := map[string]error{
		"GetProjectedCost": func() error {
			_, e := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: desc})
			return e
		}(),
		"GetActualCost": func() error {
			_, e := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{ResourceId: "r", Resource: desc})
			return e
		}(),
		"GetPricingSpec": func() error {
			_, e := calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: desc})
			return e
		}(),
		"EstimateCost": func() error {
			var attrs *structpb.Struct
			if estimateAttr != nil {
				attrs = mustAttributes(t, estimateAttr)
			}
			_, e := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: desc.GetResourceType(),
				Attributes:   attrs,
			})
			return e
		}(),
	}
	for name, rpcErr := range checks {
		st := status.Convert(rpcErr)
		if st.Code() != codes.InvalidArgument ||
			!strings.Contains(strings.ToLower(st.Message()), strings.ToLower(wantSub)) {
			t.Errorf("%s = %s %q, want InvalidArgument naming %q", name, st.Code(), st.Message(), wantSub)
		}
	}
}

func assertTokensUnimplementedEverywhere(t *testing.T, calc *Calculator, tokens []string) {
	t.Helper()

	ctx := context.Background()
	for _, token := range tokens {
		t.Run(token, func(t *testing.T) {
			t.Parallel()

			desc := &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: token,
				Region:       "eastus",
				Sku:          "Standard",
			}
			if sup, err := calc.Supports(
				ctx,
				&finfocusv1.SupportsRequest{Resource: desc},
			); err != nil ||
				sup.GetSupported() {
				t.Errorf("Supports(%s) = (%v, %v), want unsupported", token, sup.GetSupported(), err)
			}
			if dry, err := calc.DryRun(
				ctx,
				&finfocusv1.DryRunRequest{Resource: desc},
			); err != nil ||
				dry.GetResourceTypeSupported() {
				t.Errorf(
					"DryRun(%s) = (%v, %v), want resource_type_supported=false",
					token,
					dry.GetResourceTypeSupported(),
					err,
				)
			}
			if _, err := calc.GetProjectedCost(
				ctx,
				&finfocusv1.GetProjectedCostRequest{Resource: desc},
			); status.Code(
				err,
			) != codes.Unimplemented {
				t.Errorf("GetProjectedCost(%s) = %s, want Unimplemented", token, status.Code(err))
			}
			if _, err := calc.GetActualCost(
				ctx,
				&finfocusv1.GetActualCostRequest{ResourceId: "r", Resource: desc},
			); status.Code(
				err,
			) != codes.Unimplemented {
				t.Errorf("GetActualCost(%s) = %s, want Unimplemented", token, status.Code(err))
			}
			if _, err := calc.GetPricingSpec(
				ctx,
				&finfocusv1.GetPricingSpecRequest{Resource: desc},
			); status.Code(
				err,
			) != codes.Unimplemented {
				t.Errorf("GetPricingSpec(%s) = %s, want Unimplemented", token, status.Code(err))
			}
			if _, err := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: token,
				Attributes:   mustAttributes(t, map[string]any{"location": "eastus", "sku": "Standard"}),
			}); status.Code(err) != codes.Unimplemented {
				t.Errorf("EstimateCost(%s) = %s, want Unimplemented", token, status.Code(err))
			}
		})
	}
}

func TestNATGateway_LegacyActualTags_MatchesProjected(t *testing.T) {
	t.Parallel()

	calc := newRegionalGlobalCalc(t, nil, natGatewayGlobalFixture(), nil)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	resp, err := calc.GetActualCost(context.Background(), &finfocusv1.GetActualCostRequest{
		ResourceId: "nat-legacy",
		Tags: map[string]string{
			"resource_type":     "azure:network/natGateway:NatGateway",
			"region":            "eastus",
			"skuName":           "Standard",
			"data_processed_gb": "10",
		},
		Start: timestamppb.New(start),
		End:   timestamppb.New(start.Add(pluginsdk.HoursPerMonth * time.Hour)),
	})
	if err != nil {
		t.Fatalf("GetActualCost() error = %v", err)
	}
	want := 0.045*pluginsdk.HoursPerMonth + 10*0.045
	if got := resp.GetResults()[0].GetCost(); math.Abs(got-want) > 1e-9 {
		t.Fatalf("legacy actual cost = %v, want %v", got, want)
	}
}
