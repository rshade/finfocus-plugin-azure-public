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

func vpnGatewayFixture(region string, includeRegionalOnlyAZ bool) []azureclient.PriceItem {
	rows := []azureclient.PriceItem{
		// Decoys that must never be selected.
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.015,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw1",
			MeterName:     "S2S Connection",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.01,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw1",
			MeterName:     "P2S Connection",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.0,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw1",
			MeterName:     "Gateway - Free",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.10,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw1",
			MeterName:     "Advanced Connectivity Add-On",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.19,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Standard Gateway",
			SkuName:       "Standard",
			MeterName:     "Standard",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.49,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN High Performance Gateway",
			SkuName:       "HighPerformance",
			MeterName:     "HighPerformance",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:     "USD",
			RetailPrice:      0.10,
			ArmRegionName:    region,
			ServiceName:      "VPN Gateway",
			ProductName:      "VPN Gateway",
			SkuName:          "VpnGw1",
			MeterName:        "VpnGw1",
			UnitOfMeasure:    "1 Hour",
			Type:             "Consumption",
			EffectiveEndDate: "2024-01-01T00:00:00Z",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.11,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw1",
			MeterName:     "VpnGw1",
			UnitOfMeasure: "1 Hour",
			Type:          "Reservation",
		},
		// Live rows.
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.036,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "Basic",
			MeterName:     "Basic Gateway",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.19,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw1",
			MeterName:     "VpnGw1",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.49,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw2",
			MeterName:     "VpnGw2",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   1.25,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw3",
			MeterName:     "VpnGw3",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   2.10,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw4",
			MeterName:     "VpnGw4",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   3.65,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw5",
			MeterName:     "VpnGw5",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.21,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw1AZ",
			MeterName:     "VpnGw1AZ",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.54,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw2AZ",
			MeterName:     "VpnGw2AZ",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   1.38,
			ArmRegionName: region,
			ServiceName:   "VPN Gateway",
			ProductName:   "VPN Gateway",
			SkuName:       "VpnGw3AZ",
			MeterName:     "VpnGw3AZ",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
	}
	if includeRegionalOnlyAZ {
		rows = append(rows,
			azureclient.PriceItem{
				CurrencyCode:  "USD",
				RetailPrice:   2.31,
				ArmRegionName: region,
				ServiceName:   "VPN Gateway",
				ProductName:   "VPN Gateway",
				SkuName:       "VpnGw4AZ",
				MeterName:     "VpnGw4AZ",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
			azureclient.PriceItem{
				CurrencyCode:  "USD",
				RetailPrice:   4.02,
				ArmRegionName: region,
				ServiceName:   "VPN Gateway",
				ProductName:   "VPN Gateway",
				SkuName:       "VpnGw5AZ",
				MeterName:     "VpnGw5AZ",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
		)
	}
	return rows
}

func TestGetProjectedCost_VPNGateway_PricesEverySKU(t *testing.T) {
	t.Parallel()

	regionalRows := vpnGatewayFixture("eastus", true)
	globalRows := vpnGatewayFixture("Global", false)

	skus := []struct {
		sku       string
		rate      float64
		useGlobal bool
	}{
		{sku: "Basic", rate: 0.036, useGlobal: true},
		{sku: "VpnGw1", rate: 0.19, useGlobal: true},
		{sku: "VpnGw2", rate: 0.49, useGlobal: true},
		{sku: "VpnGw3", rate: 1.25, useGlobal: true},
		{sku: "VpnGw4", rate: 2.10, useGlobal: true},
		{sku: "VpnGw5", rate: 3.65, useGlobal: true},
		{sku: "VpnGw1AZ", rate: 0.21, useGlobal: true},
		{sku: "VpnGw2AZ", rate: 0.54, useGlobal: true},
		{sku: "VpnGw3AZ", rate: 1.38, useGlobal: true},
		{sku: "VpnGw4AZ", rate: 2.31, useGlobal: false},
		{sku: "VpnGw5AZ", rate: 4.02, useGlobal: false},
	}

	for _, tc := range skus {
		t.Run(tc.sku, func(t *testing.T) {
			t.Parallel()

			var regional []azureclient.PriceItem
			var wantCalls int32 = 2
			if !tc.useGlobal {
				regional = regionalRows
				wantCalls = 1
			}
			var calls atomic.Int32
			calc := newRegionalGlobalCalc(t, regional, globalRows, &calls)
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/VirtualNetworkGateway",
					Region:       "eastus",
					Sku:          strings.ToLower(tc.sku),
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost(%s) error = %v", tc.sku, err)
			}
			if err := pluginsdk.ValidateGetProjectedCostResponse(resp); err != nil {
				t.Fatalf("ValidateGetProjectedCostResponse() error = %v", err)
			}
			wantMonthly := tc.rate * pluginsdk.HoursPerMonth
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), wantMonthly)
			}
			if calls.Load() != wantCalls {
				t.Fatalf("HTTP calls = %d, want %d", calls.Load(), wantCalls)
			}
			detail := resp.GetBillingDetail()
			for _, sub := range []string{
				tc.sku,
				"tunnels above 10",
				"point-to-site connections above 128",
				"data transfer",
				"public IPs",
			} {
				if !strings.Contains(strings.ToLower(detail), strings.ToLower(sub)) {
					t.Errorf("billing_detail = %q, want substring %q", detail, sub)
				}
			}
			if tc.useGlobal && !strings.Contains(detail, "Global") {
				t.Errorf("billing_detail = %q, want Global", detail)
			}
		})
	}

	t.Run("active-active does not change price", func(t *testing.T) {
		t.Parallel()

		calc := newRegionalGlobalCalc(t, regionalRows, globalRows, nil)
		resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure:network/virtualNetworkGateway:VirtualNetworkGateway",
				Region:       "eastus",
				Tags:         map[string]string{"sku": "VpnGw2", "type": "Vpn", "activeActive": "true"},
			},
		})
		if err != nil {
			t.Fatalf("GetProjectedCost() error = %v", err)
		}
		want := 0.49 * pluginsdk.HoursPerMonth
		if math.Abs(resp.GetCostPerMonth()-want) > 1e-9 {
			t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), want)
		}
	})

	t.Run("VpnGw4AZ not in Global returns NotFound when absent from region", func(t *testing.T) {
		t.Parallel()

		var calls atomic.Int32
		calc := newRegionalGlobalCalc(t, nil, globalRows, &calls)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/VirtualNetworkGateway",
				Region:       "eastus",
				Sku:          "VpnGw4AZ",
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
		if calls.Load() != 2 {
			t.Fatalf("HTTP calls = %d, want 2", calls.Load())
		}
	})
}

func TestVPNGateway_QueryCountAndErrors(t *testing.T) {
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
				ResourceType: "network/VirtualNetworkGateway",
				Region:       "eastus",
				Sku:          "VpnGw1",
			},
		})
		if status.Code(err) == codes.OK || status.Code(err) == codes.NotFound {
			t.Fatalf("code = %s, want upstream error", status.Code(err))
		}
		if got := calls.Load(); got != 1 {
			t.Fatalf("HTTP calls = %d, want 1", got)
		}
	})

	t.Run("only decoy rows return NotFound", func(t *testing.T) {
		t.Parallel()

		decoys := vpnGatewayFixture("eastus", false)[:8]
		calc := newRegionalGlobalCalc(t, decoys, decoys, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/VirtualNetworkGateway",
				Region:       "eastus",
				Sku:          "VpnGw1",
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
	})
}

func TestVPNGateway_AllRPCs_AgreeOnValidAndRefusedInputs(t *testing.T) {
	t.Parallel()

	regionalRows := vpnGatewayFixture("eastus", true)
	globalRows := vpnGatewayFixture("Global", false)
	ctx := context.Background()

	t.Run("valid input shapes agree across all six RPCs", func(t *testing.T) {
		t.Parallel()

		shapes := []struct {
			name         string
			desc         *finfocusv1.ResourceDescriptor
			estimateAttr map[string]any
			wantRate     float64
		}{
			{
				name: "descriptor Sku",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/VirtualNetworkGateway",
					Region:       "eastus",
					Sku:          "VpnGw1",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "VpnGw1"},
				wantRate:     0.19,
			},
			{
				name: "flat classic tags with type Vpn",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/virtualNetworkGateway:VirtualNetworkGateway",
					Region:       "eastus",
					Tags:         map[string]string{"sku": "Basic", "type": "vpn"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Basic", "type": "vpn"},
				wantRate:     0.036,
			},
			{
				name: "dotted native tags with gatewayType Vpn",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzureNative,
					ResourceType: "azure-native:network:VirtualNetworkGateway",
					Region:       "eastus",
					Tags:         map[string]string{"sku.name": "VpnGw4AZ", "gatewayType": "Vpn"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku.name": "VpnGw4AZ", "gatewayType": "Vpn"},
				wantRate:     2.31,
			},
			{
				name: "attributes object native",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:VirtualNetworkGateway",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":          map[string]any{"name": "VpnGw2AZ", "tier": "VpnGw2AZ"},
						"gatewayType":  "Vpn",
						"activeActive": true,
					}),
				},
				estimateAttr: map[string]any{
					"location":     "eastus",
					"sku":          map[string]any{"name": "VpnGw2AZ", "tier": "VpnGw2AZ"},
					"gatewayType":  "Vpn",
					"activeActive": true,
				},
				wantRate: 0.54,
			},
		}

		for _, tc := range shapes {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				calc := newRegionalGlobalCalc(t, regionalRows, globalRows, nil)
				calc.SetBillingAccountID("ba-vpn")
				wantMonthly := tc.wantRate * pluginsdk.HoursPerMonth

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
				if math.Abs(proj.GetCostPerMonth()-wantMonthly) > 1e-9 {
					t.Fatalf("projected = %v, want %v", proj.GetCostPerMonth(), wantMonthly)
				}

				est, err := calc.EstimateCost(
					ctx,
					newEstimateCostRequest(t, tc.desc.GetResourceType(), tc.estimateAttr),
				)
				if err != nil {
					t.Fatalf("EstimateCost() error = %v", err)
				}
				if math.Abs(est.GetCostMonthly()-wantMonthly) > 1e-9 {
					t.Fatalf("estimate = %v, want %v", est.GetCostMonthly(), wantMonthly)
				}

				start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
				actual, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
					ResourceId:       "vpn-1",
					Resource:         tc.desc,
					Start:            timestamppb.New(start),
					End:              timestamppb.New(start.Add(24 * time.Hour)),
					BillingAccountId: "ba-vpn",
				})
				if err != nil {
					t.Fatalf("GetActualCost() error = %v", err)
				}
				res := actual.GetResults()[0]
				if math.Abs(res.GetCost()-tc.wantRate*24) > 1e-9 {
					t.Fatalf("actual = %v, want %v", res.GetCost(), tc.wantRate*24)
				}
				rec := res.GetFocusRecord()
				if rec == nil {
					t.Fatal("FocusRecord is nil")
				}
				if err := pluginsdk.ValidateFocusRecord(rec); err != nil {
					t.Fatalf("ValidateFocusRecord() error = %v", err)
				}
				if rec.GetServiceName() != "Virtual Network" ||
					rec.GetServiceCategory() != finfocusv1.FocusServiceCategory_FOCUS_SERVICE_CATEGORY_NETWORK ||
					rec.GetServiceSubcategory() != "Network Infrastructure" {
					t.Fatalf("FOCUS service = %q / %s / %q",
						rec.GetServiceName(), rec.GetServiceCategory(), rec.GetServiceSubcategory())
				}
				if rec.GetListUnitPrice() != tc.wantRate || rec.GetPricingQuantity() != 24 {
					t.Fatalf("FOCUS basis = %v @ %v, want 24 @ %v",
						rec.GetPricingQuantity(), rec.GetListUnitPrice(), tc.wantRate)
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
					ResourceType: "network/VirtualNetworkGateway",
					Sku:          "VpnGw1",
				},
				estimateAttr: map[string]any{"sku": "VpnGw1"},
				wantSub:      "region",
			},
			{
				name: "missing SKU",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/VirtualNetworkGateway",
					Region:       "eastus",
				},
				estimateAttr: map[string]any{"location": "eastus"},
				wantSub:      "sku",
			},
			{
				name: "classic type ExpressRoute",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/virtualNetworkGateway:VirtualNetworkGateway",
					Region:       "eastus",
					Sku:          "VpnGw1",
					Tags:         map[string]string{"type": "ExpressRoute"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "VpnGw1", "type": "ExpressRoute"},
				wantSub:      "only VPN gateways",
			},
			{
				name: "native gatewayType ExpressRoute",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:VirtualNetworkGateway",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":         map[string]any{"name": "VpnGw1"},
						"gatewayType": "expressroute",
					}),
				},
				estimateAttr: map[string]any{
					"location":    "eastus",
					"sku":         map[string]any{"name": "VpnGw1"},
					"gatewayType": "expressroute",
				},
				wantSub: "only VPN gateways",
			},
			{
				name: "gatewayType LocalGateway",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:VirtualNetworkGateway",
					Region:       "eastus",
					Sku:          "VpnGw1",
					Tags:         map[string]string{"gatewayType": "LocalGateway"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "VpnGw1", "gatewayType": "LocalGateway"},
				wantSub:      "only VPN gateways",
			},
			{
				name: "ExpressRoute SKU ErGw1AZ",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/VirtualNetworkGateway",
					Region:       "eastus",
					Sku:          "ErGw1AZ",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "ErGw1AZ"},
				wantSub:      "only VPN gateways",
			},
			{
				name: "ExpressRoute SKU ErGw2AZ",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/VirtualNetworkGateway",
					Region:       "eastus",
					Sku:          "ErGw2AZ",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "ErGw2AZ"},
				wantSub:      "only VPN gateways",
			},
			{
				name: "ExpressRoute SKU ErGw3AZ",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/VirtualNetworkGateway",
					Region:       "eastus",
					Sku:          "ErGw3AZ",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "ErGw3AZ"},
				wantSub:      "only VPN gateways",
			},
			{
				name: "ExpressRoute SKU ErGwScale",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/VirtualNetworkGateway",
					Region:       "eastus",
					Sku:          "ErGwScale",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "ErGwScale"},
				wantSub:      "only VPN gateways",
			},
			{
				name: "ExpressRoute SKU UltraPerformance",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/VirtualNetworkGateway",
					Region:       "eastus",
					Sku:          "UltraPerformance",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "UltraPerformance"},
				wantSub:      "only VPN gateways",
			},
			{
				name: "retired Standard SKU",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/VirtualNetworkGateway",
					Region:       "eastus",
					Sku:          "Standard",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard"},
				wantSub:      "only VPN gateways",
			},
			{
				name: "retired HighPerformance SKU",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/VirtualNetworkGateway",
					Region:       "eastus",
					Sku:          "HighPerformance",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "HighPerformance"},
				wantSub:      "only VPN gateways",
			},
			{
				name: "unrecognized SKU names accepted values",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/VirtualNetworkGateway",
					Region:       "eastus",
					Sku:          "VpnGw99",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "VpnGw99"},
				wantSub:      "VpnGw1",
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

func TestVPNGateway_NearMissTokens_ReturnUnimplemented(t *testing.T) {
	t.Parallel()

	calc := newRegionalGlobalCalc(t, vpnGatewayFixture("eastus", true), nil, nil)
	tokens := []string{
		"azure:network/virtualNetworkGatewayConnection:VirtualNetworkGatewayConnection",
		"azure:network/localNetworkGateway:LocalNetworkGateway",
		"azure:network/expressRouteGateway:ExpressRouteGateway",
		"azure:network/vpnGateway:VpnGateway",
		"azure-native:network:VpnGateway",
		"VirtualNetworkGateway",
		"network/VpnGateway",
	}
	assertTokensUnimplementedEverywhere(t, calc, tokens)
}

func TestVPNGateway_LegacyActualTags_HandlesTypeTagSafely(t *testing.T) {
	t.Parallel()

	calc := newRegionalGlobalCalc(t, vpnGatewayFixture("eastus", true), nil, nil)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)

	t.Run("resource_type with gateway type Vpn", func(t *testing.T) {
		t.Parallel()

		resp, err := calc.GetActualCost(context.Background(), &finfocusv1.GetActualCostRequest{
			ResourceId: "vpn-legacy-1",
			Tags: map[string]string{
				"resource_type": "azure:network/virtualNetworkGateway:VirtualNetworkGateway",
				"region":        "eastus",
				"sku":           "VpnGw1",
				"type":          "Vpn",
			},
			Start: timestamppb.New(start),
			End:   timestamppb.New(start.Add(pluginsdk.HoursPerMonth * time.Hour)),
		})
		if err != nil {
			t.Fatalf("GetActualCost() error = %v", err)
		}
		want := 0.19 * pluginsdk.HoursPerMonth
		if got := resp.GetResults()[0].GetCost(); math.Abs(got-want) > 1e-9 {
			t.Fatalf("legacy actual cost = %v, want %v", got, want)
		}
	})

	t.Run("type tag holding resource type token is not rejected as gateway type", func(t *testing.T) {
		t.Parallel()

		resp, err := calc.GetActualCost(context.Background(), &finfocusv1.GetActualCostRequest{
			ResourceId: "vpn-legacy-2",
			Tags: map[string]string{
				"type":   "network/VirtualNetworkGateway",
				"region": "eastus",
				"sku":    "VpnGw1",
			},
			Start: timestamppb.New(start),
			End:   timestamppb.New(start.Add(pluginsdk.HoursPerMonth * time.Hour)),
		})
		if err != nil {
			t.Fatalf("GetActualCost() error = %v", err)
		}
		want := 0.19 * pluginsdk.HoursPerMonth
		if got := resp.GetResults()[0].GetCost(); math.Abs(got-want) > 1e-9 {
			t.Fatalf("legacy actual cost = %v, want %v", got, want)
		}
	})

	t.Run("generic type tag on another resource is ignored", func(t *testing.T) {
		t.Parallel()

		natCalc := newRegionalGlobalCalc(t, nil, natGatewayGlobalFixture(), nil)
		resp, err := natCalc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/NatGateway",
				Region:       "eastus",
				Sku:          "Standard",
				Tags:         map[string]string{"type": "ExpressRoute"},
			},
		})
		if err != nil {
			t.Fatalf("NAT Gateway with unrelated type tag failed: %v", err)
		}
		want := 0.045 * pluginsdk.HoursPerMonth
		if math.Abs(resp.GetCostPerMonth()-want) > 1e-9 {
			t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), want)
		}
	})
}
