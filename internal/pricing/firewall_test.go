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

func firewallFixture(region string) []azureclient.PriceItem {
	return []azureclient.PriceItem{
		// Decoy rows that must never be selected.
		{
			CurrencyCode:  "USD",
			RetailPrice:   2.50,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Premium",
			MeterName:     "Premium AI Security Deployment",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   2.50,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Premium Secured Virtual Hub",
			MeterName:     "Premium AI Security Virtual Hub Deployment",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.50,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Premium",
			MeterName:     "Premium Data Loss Prevention",
			UnitOfMeasure: "1 GB",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.50,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Premium",
			MeterName:     "Premium Malware Protection",
			UnitOfMeasure: "1 GB",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.05,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Standard",
			MeterName:     "Standard Capacity Unit",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.05,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Standard Secure Virtual Hub",
			MeterName:     "Standard Secure Virtual Hub Capacity Unit",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:     "USD",
			RetailPrice:      0.99,
			ArmRegionName:    region,
			ServiceName:      "Azure Firewall",
			ProductName:      "Azure Firewall",
			SkuName:          "Standard",
			MeterName:        "Standard Deployment",
			UnitOfMeasure:    "1 Hour",
			Type:             "Consumption",
			EffectiveEndDate: "2024-01-01T00:00:00Z",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.80,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Standard",
			MeterName:     "Standard Deployment",
			UnitOfMeasure: "1 Hour",
			Type:          "Reservation",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   9.99,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall Policy",
			SkuName:       "Standard",
			MeterName:     "Standard Deployment",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		// Live VNet rows.
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.395,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Basic",
			MeterName:     "Basic Deployment",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.065,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Basic",
			MeterName:     "Basic Data Processed",
			UnitOfMeasure: "1 GB",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   1.25,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Standard",
			MeterName:     "Standard Deployment",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.016,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Standard",
			MeterName:     "Standard Data Processed",
			UnitOfMeasure: "1 GB",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   1.75,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Premium",
			MeterName:     "Premium Deployment",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.016,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Premium",
			MeterName:     "Premium Data Processed",
			UnitOfMeasure: "1 GB",
			Type:          "Consumption",
		},
		// Live Hub rows (Standard is "Secure", Basic and Premium are "Secured").
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.395,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Basic Secured Virtual Hub",
			MeterName:     "Basic Secured Virtual Hub Deployment",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.065,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Basic Secured Virtual Hub",
			MeterName:     "Basic Secured Virtual Hub Data Processed",
			UnitOfMeasure: "1 GB",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   1.25,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Standard Secure Virtual Hub",
			MeterName:     "Standard Secure Virtual Hub Deployment",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.016,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Standard Secure Virtual Hub",
			MeterName:     "Standard Secure Virtual Hub Data Processed",
			UnitOfMeasure: "1 GB",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   1.75,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Premium Secured Virtual Hub",
			MeterName:     "Premium Secured Virtual Hub Deployment",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.016,
			ArmRegionName: region,
			ServiceName:   "Azure Firewall",
			ProductName:   "Azure Firewall",
			SkuName:       "Premium Secured Virtual Hub",
			MeterName:     "Premium Secured Virtual Hub Data Processed",
			UnitOfMeasure: "1 GB",
			Type:          "Consumption",
		},
	}
}

func TestGetProjectedCost_Firewall_PricesEveryTierAndPlacement(t *testing.T) {
	t.Parallel()

	regionalRows := firewallFixture("eastus")
	globalRows := firewallFixture("Global")

	tests := []struct {
		name           string
		regional       []azureclient.PriceItem
		global         []azureclient.PriceItem
		desc           *finfocusv1.ResourceDescriptor
		wantDeploy     float64
		wantData       float64
		hasData        bool
		wantCalls      int32
		wantDetailSubs []string
		banDetailSubs  []string
	}{
		{
			name:     "Basic VNet default placement via descriptor Sku",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/AzureFirewall",
				Region:       "eastus",
				Sku:          "Basic",
			},
			wantDeploy:     0.395 * pluginsdk.HoursPerMonth,
			wantCalls:      1,
			wantDetailSubs: []string{"Basic", "data processed omitted", "prescaling"},
			banDetailSubs:  []string{"using Global prices"},
		},
		{
			name:     "Standard VNet via classic skuName and skuTier with data processed on Global fallback",
			regional: nil,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure:network/firewall:Firewall",
				Region:       "eastus",
				Tags: map[string]string{
					"skuName":           "azfw_vnet",
					"skuTier":           "standard",
					"data_processed_gb": "500",
				},
			},
			wantDeploy:     1.25 * pluginsdk.HoursPerMonth,
			wantData:       500 * 0.016,
			hasData:        true,
			wantCalls:      2,
			wantDetailSubs: []string{"Standard", "Global", "500 GB data processed", "prescaling"},
		},
		{
			name:     "Premium VNet via native attributes object with Sku set to AZFW_VNet",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzureNative,
				ResourceType: "azure-native:network:AzureFirewall",
				Region:       "eastus",
				Sku:          "AZFW_VNet",
				Attributes: mustAttributes(t, map[string]any{
					"sku":             map[string]any{"name": "AZFW_VNet", "tier": "Premium"},
					"dataProcessedGb": 100,
				}),
			},
			wantDeploy:     1.75 * pluginsdk.HoursPerMonth,
			wantData:       100 * 0.016,
			hasData:        true,
			wantCalls:      1,
			wantDetailSubs: []string{"Premium", "100 GB data processed", "prescaling"},
		},
		{
			name:     "Basic Hub via descriptor Sku AZFW_Hub and tag tier",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/AzureFirewall",
				Region:       "eastus",
				Sku:          "AZFW_Hub",
				Tags:         map[string]string{"tier": "Basic", "data_processed_gb": "200"},
			},
			wantDeploy:     0.395 * pluginsdk.HoursPerMonth,
			wantData:       200 * 0.065,
			hasData:        true,
			wantCalls:      1,
			wantDetailSubs: []string{"Basic Secured Virtual Hub", "200 GB data processed", "prescaling"},
		},
		{
			name:     "Standard Hub uses Secure (not Secured) Virtual Hub",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure-native:network:AzureFirewall",
				Region:       "eastus",
				Tags:         map[string]string{"sku.name": "AZFW_Hub", "sku.tier": "Standard"},
			},
			wantDeploy:     1.25 * pluginsdk.HoursPerMonth,
			wantCalls:      1,
			wantDetailSubs: []string{"Standard Secure Virtual Hub", "data processed omitted", "prescaling"},
		},
		{
			name:     "Premium Hub via attributes object with zero data_processed_gb",
			regional: nil,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "AZURE-NATIVE:NETWORK:AZUREFIREWALL",
				Region:       "eastus",
				Attributes: mustAttributes(t, map[string]any{
					"sku":               map[string]any{"name": "azfw_hub", "tier": "PREMIUM"},
					"data_processed_gb": 0,
				}),
			},
			wantDeploy:     1.75 * pluginsdk.HoursPerMonth,
			wantCalls:      2,
			wantDetailSubs: []string{"Premium Secured Virtual Hub", "Global", "0 GB data processed", "prescaling"},
			banDetailSubs:  []string{"data processed omitted"},
		},
		{
			name:     "one-field attributes sku tier collapses and defaults placement to VNet",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure-native:network:AzureFirewall",
				Region:       "eastus",
				Attributes:   mustAttributes(t, map[string]any{"sku": map[string]any{"tier": "Standard"}}),
			},
			wantDeploy:     1.25 * pluginsdk.HoursPerMonth,
			wantCalls:      1,
			wantDetailSubs: []string{"Standard", "data processed omitted", "prescaling"},
		},
		{
			name:     "unknown placement placeholder falls back to VNet",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure-native:network:AzureFirewall",
				Region:       "eastus",
				Sku:          pulumiUnknownValue,
				Tags:         map[string]string{"sku.name": pulumiUnknownValue, "sku.tier": "Basic"},
			},
			wantDeploy:     0.395 * pluginsdk.HoursPerMonth,
			wantCalls:      1,
			wantDetailSubs: []string{"Basic", "prescaling"},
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
			wantMonthly := tt.wantDeploy + tt.wantData
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), wantMonthly)
			}
			if math.Abs(resp.GetCostBreakdown()["deployment"]-tt.wantDeploy) > 1e-9 {
				t.Fatalf("deployment breakdown = %v, want %v", resp.GetCostBreakdown()["deployment"], tt.wantDeploy)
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

func TestFirewall_QueryCountAndErrors(t *testing.T) {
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
				ResourceType: "network/AzureFirewall",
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

	t.Run("mixed currency between deployment and data_processed returns InvalidArgument", func(t *testing.T) {
		t.Parallel()

		rows := []azureclient.PriceItem{
			{
				CurrencyCode:  "USD",
				RetailPrice:   1.25,
				ArmRegionName: "eastus",
				ServiceName:   "Azure Firewall",
				ProductName:   "Azure Firewall",
				SkuName:       "Standard",
				MeterName:     "Standard Deployment",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
			{
				CurrencyCode:  "EUR",
				RetailPrice:   0.016,
				ArmRegionName: "eastus",
				ServiceName:   "Azure Firewall",
				ProductName:   "Azure Firewall",
				SkuName:       "Standard",
				MeterName:     "Standard Data Processed",
				UnitOfMeasure: "1 GB",
				Type:          "Consumption",
			},
		}
		calc := newRegionalGlobalCalc(t, rows, nil, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/AzureFirewall",
				Region:       "eastus",
				Sku:          "Standard",
				Tags:         map[string]string{"data_processed_gb": "50"},
			},
		})
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "currencies") {
			t.Fatalf("err = %v, want InvalidArgument naming currencies", err)
		}
	})

	t.Run("only decoy rows return NotFound", func(t *testing.T) {
		t.Parallel()

		decoys := firewallFixture("eastus")[:9]
		calc := newRegionalGlobalCalc(t, decoys, decoys, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/AzureFirewall",
				Region:       "eastus",
				Sku:          "Premium",
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
	})
}

func TestFirewall_AllRPCs_AgreeOnValidAndRefusedInputs(t *testing.T) {
	t.Parallel()

	regionalRows := firewallFixture("eastus")
	globalRows := firewallFixture("Global")
	ctx := context.Background()

	t.Run("valid input shapes agree across all six RPCs", func(t *testing.T) {
		t.Parallel()

		shapes := []struct {
			name         string
			desc         *finfocusv1.ResourceDescriptor
			estimateAttr map[string]any
			wantRate     float64
			wantMonthly  float64
			hasData      bool
		}{
			{
				name: "descriptor Sku tier",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/AzureFirewall",
					Region:       "eastus",
					Sku:          "Standard",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard"},
				wantRate:     1.25,
				wantMonthly:  1.25 * pluginsdk.HoursPerMonth,
			},
			{
				name: "flat classic tags",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/firewall:Firewall",
					Region:       "eastus",
					Tags:         map[string]string{"skuName": "AZFW_Hub", "skuTier": "Basic"},
				},
				estimateAttr: map[string]any{"location": "eastus", "skuName": "AZFW_Hub", "skuTier": "Basic"},
				wantRate:     0.395,
				wantMonthly:  0.395 * pluginsdk.HoursPerMonth,
			},
			{
				name: "dotted native tags with data",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzureNative,
					ResourceType: "azure-native:network:AzureFirewall",
					Region:       "eastus",
					Tags: map[string]string{
						"sku.name":          "AZFW_VNet",
						"sku.tier":          "Premium",
						"data_processed_gb": "100",
					},
				},
				estimateAttr: map[string]any{
					"location":          "eastus",
					"sku.name":          "AZFW_VNet",
					"sku.tier":          "Premium",
					"data_processed_gb": "100",
				},
				wantRate:    1.75,
				wantMonthly: 1.75*pluginsdk.HoursPerMonth + 100*0.016,
				hasData:     true,
			},
			{
				name: "attributes object native",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:AzureFirewall",
					Region:       "eastus",
					Sku:          "AZFW_Hub",
					Attributes: mustAttributes(t, map[string]any{
						"sku": map[string]any{"name": "AZFW_Hub", "tier": "Standard"},
					}),
				},
				estimateAttr: map[string]any{
					"location": "eastus",
					"sku":      map[string]any{"name": "AZFW_Hub", "tier": "Standard"},
				},
				wantRate:    1.25,
				wantMonthly: 1.25 * pluginsdk.HoursPerMonth,
			},
		}

		for _, tc := range shapes {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				calc := newRegionalGlobalCalc(t, regionalRows, globalRows, nil)
				calc.SetBillingAccountID("ba-fw")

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
					ResourceId:       "fw-1",
					Resource:         tc.desc,
					Start:            timestamppb.New(start),
					End:              timestamppb.New(start.Add(24 * time.Hour)),
					BillingAccountId: "ba-fw",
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
				if rec.GetServiceName() != "Azure Firewall" ||
					rec.GetServiceCategory() != finfocusv1.FocusServiceCategory_FOCUS_SERVICE_CATEGORY_NETWORK ||
					rec.GetServiceSubcategory() != "Network Security" {
					t.Fatalf("FOCUS service = %q / %s / %q",
						rec.GetServiceName(), rec.GetServiceCategory(), rec.GetServiceSubcategory())
				}
				if !tc.hasData && rec.GetListUnitPrice() != tc.wantRate {
					t.Fatalf("FOCUS list_unit_price = %v, want %v", rec.GetListUnitPrice(), tc.wantRate)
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
					spec.GetRatePerUnit() != tc.wantRate {
					t.Fatalf("spec = %s/%s/%v, want per_hour/hour/%v",
						spec.GetBillingMode(), spec.GetUnit(), spec.GetRatePerUnit(), tc.wantRate)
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
					ResourceType: "network/AzureFirewall",
					Sku:          "Standard",
				},
				estimateAttr: map[string]any{"sku": "Standard"},
				wantSub:      "region",
			},
			{
				name: "missing tier",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/AzureFirewall",
					Region:       "eastus",
				},
				estimateAttr: map[string]any{"location": "eastus"},
				wantSub:      "tier",
			},
			{
				name: "placement only without tier reports missing tier",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:AzureFirewall",
					Region:       "eastus",
					Attributes:   mustAttributes(t, map[string]any{"sku": map[string]any{"name": "AZFW_VNet"}}),
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": map[string]any{"name": "AZFW_VNet"}},
				wantSub:      "tier",
			},
			{
				name: "descriptor Sku AZFW_Hub without tier reports missing tier",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/AzureFirewall",
					Region:       "eastus",
					Sku:          "AZFW_Hub",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "AZFW_Hub"},
				wantSub:      "tier",
			},
			{
				name: "invalid tier in skuTier names accepted tiers",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/firewall:Firewall",
					Region:       "eastus",
					Tags:         map[string]string{"skuTier": "Enterprise"},
				},
				estimateAttr: map[string]any{"location": "eastus", "skuTier": "Enterprise"},
				wantSub:      "Premium",
			},
			{
				name: "invalid placement in skuName names accepted placements",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/firewall:Firewall",
					Region:       "eastus",
					Tags:         map[string]string{"skuName": "AZFW_Other", "skuTier": "Standard"},
				},
				estimateAttr: map[string]any{"location": "eastus", "skuName": "AZFW_Other", "skuTier": "Standard"},
				wantSub:      "AZFW_VNet",
			},
			{
				name: "unrecognized descriptor Sku",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/AzureFirewall",
					Region:       "eastus",
					Sku:          "Developer",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Developer"},
				wantSub:      "Basic",
			},
			{
				name: "negative data_processed_gb",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/AzureFirewall",
					Region:       "eastus",
					Sku:          "Standard",
					Tags:         map[string]string{"data_processed_gb": "-10"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard", "data_processed_gb": "-10"},
				wantSub:      "data_processed_gb",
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

func TestFirewall_NearMissTokens_ReturnUnimplemented(t *testing.T) {
	t.Parallel()

	calc := newRegionalGlobalCalc(t, firewallFixture("eastus"), nil, nil)
	tokens := []string{
		"azure:network/firewallPolicy:FirewallPolicy",
		"azure-native:network:FirewallPolicy",
		"network/FirewallPolicy",
		"AzureFirewall",
		"azure:network/azureFirewall:AzureFirewall",
		"azure-native:network:Firewall",
	}
	assertTokensUnimplementedEverywhere(t, calc, tokens)
}

func TestFirewall_LegacyActualTags_MatchesProjected(t *testing.T) {
	t.Parallel()

	calc := newRegionalGlobalCalc(t, firewallFixture("eastus"), nil, nil)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	resp, err := calc.GetActualCost(context.Background(), &finfocusv1.GetActualCostRequest{
		ResourceId: "fw-legacy",
		Tags: map[string]string{
			"resource_type":     "azure:network/firewall:Firewall",
			"region":            "eastus",
			"skuName":           "AZFW_Hub",
			"skuTier":           "Standard",
			"data_processed_gb": "20",
		},
		Start: timestamppb.New(start),
		End:   timestamppb.New(start.Add(pluginsdk.HoursPerMonth * time.Hour)),
	})
	if err != nil {
		t.Fatalf("GetActualCost() error = %v", err)
	}
	want := 1.25*pluginsdk.HoursPerMonth + 20*0.016
	if got := resp.GetResults()[0].GetCost(); math.Abs(got-want) > 1e-9 {
		t.Fatalf("legacy actual cost = %v, want %v", got, want)
	}
}

func TestFirewall_PlacementNotSet_BillingDetailSaysAssumed(t *testing.T) {
	t.Parallel()

	rows := firewallFixture("eastus")
	for _, tc := range []struct {
		name string
		tags map[string]string
		want bool
	}{
		{"tier only", map[string]string{"skuTier": "Standard"}, true},
		{"placement given", map[string]string{"skuTier": "Standard", "skuName": "AZFW_VNet"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			calc := newRegionalGlobalCalc(t, rows, nil, nil)
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/firewall:Firewall",
					Region:       "eastus",
					Tags:         tc.tags,
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if got := strings.Contains(resp.GetBillingDetail(), "assumed AZFW_VNet"); got != tc.want {
				t.Fatalf("billing_detail = %q, assumption named = %v, want %v", resp.GetBillingDetail(), got, tc.want)
			}
		})
	}
}
