package pricing

import (
	"context"
	"math"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

func publicIPFixture(region string, includeFreeDecoy bool) []azureclient.PriceItem {
	rows := []azureclient.PriceItem{
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.006,
			UnitPrice:     0.006,
			ArmRegionName: region,
			ServiceName:   "Virtual Network",
			ProductName:   "Public IP Prefix",
			SkuName:       "Standard",
			MeterName:     "Standard IPv4 Static Public IP",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:     "USD",
			RetailPrice:      0.002,
			UnitPrice:        0.002,
			ArmRegionName:    region,
			ServiceName:      "Virtual Network",
			ProductName:      "IP Addresses",
			SkuName:          "Standard",
			MeterName:        "Standard IPv4 Static Public IP",
			UnitOfMeasure:    "1 Hour",
			Type:             "Consumption",
			EffectiveEndDate: "2024-01-01T00:00:00Z",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.001,
			UnitPrice:     0.001,
			ArmRegionName: region,
			ServiceName:   "Virtual Network",
			ProductName:   "IP Addresses",
			SkuName:       "Standard",
			MeterName:     "Standard IPv4 Static Public IP",
			UnitOfMeasure: "1 Hour",
			Type:          "Reservation",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.005,
			UnitPrice:     0.005,
			ArmRegionName: region,
			ServiceName:   "Virtual Network",
			ProductName:   "IP Addresses",
			SkuName:       "Standard",
			MeterName:     "Standard IPv4 Static Public IP",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.01,
			UnitPrice:     0.01,
			ArmRegionName: region,
			ServiceName:   "Virtual Network",
			ProductName:   "IP Addresses",
			SkuName:       "Global",
			MeterName:     "Global IPv4 Static Public IP",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.0036,
			UnitPrice:     0.0036,
			ArmRegionName: region,
			ServiceName:   "Virtual Network",
			ProductName:   "IP Addresses",
			SkuName:       "Basic",
			MeterName:     "Basic IPv4 Static Public IP",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
		{
			CurrencyCode:  "USD",
			RetailPrice:   0.004,
			UnitPrice:     0.004,
			ArmRegionName: region,
			ServiceName:   "Virtual Network",
			ProductName:   "IP Addresses",
			SkuName:       "Basic",
			MeterName:     "Basic IPv4 Dynamic Public IP",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		},
	}
	if includeFreeDecoy {
		rows = append([]azureclient.PriceItem{{
			CurrencyCode:  "USD",
			RetailPrice:   0.0,
			UnitPrice:     0.0,
			ArmRegionName: region,
			ServiceName:   "Virtual Network",
			ProductName:   "IP Addresses",
			SkuName:       "Basic",
			MeterName:     "Basic IPv4 Dynamic Public IP - Free",
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
		}}, rows...)
	}
	return rows
}

func TestGetProjectedCost_PublicIP_SelectsMeterForEveryValidCombination(t *testing.T) {
	t.Parallel()

	regionalRows := publicIPFixture("eastus", false)
	globalRows := publicIPFixture("Global", true)

	tests := []struct {
		name           string
		regional       []azureclient.PriceItem
		global         []azureclient.PriceItem
		desc           *finfocusv1.ResourceDescriptor
		wantRate       float64
		wantCalls      int32
		wantDetailSubs []string
		banDetailSubs  []string
	}{
		{
			name:     "missing SKU assumes Standard on regional page",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/PublicIPAddress",
				Region:       "eastus",
			},
			wantRate:       0.005,
			wantCalls:      1,
			wantDetailSubs: []string{"assumed Standard", "DDoS protection and data transfer are not included"},
			banDetailSubs:  []string{"using Global prices"},
		},
		{
			name:     "explicit Standard Regional Static on Global fallback",
			regional: nil,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure:network/publicIp:PublicIp",
				Region:       "eastus",
				Tags: map[string]string{
					"sku":              "standard",
					"skuTier":          "regional",
					"allocationMethod": "static",
					"ipVersion":        "ipv4",
				},
			},
			wantRate:       0.005,
			wantCalls:      2,
			wantDetailSubs: []string{"Global", "DDoS protection and data transfer are not included"},
			banDetailSubs:  []string{"assumed"},
		},
		{
			name:     "Standard with Global tier via classic skuTier",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure:network/publicIp:PublicIp",
				Region:       "eastus",
				Tags: map[string]string{
					"sku":              "Standard",
					"skuTier":          "Global",
					"allocationMethod": "Static",
				},
			},
			wantRate:       0.01,
			wantCalls:      1,
			wantDetailSubs: []string{"Global", "DDoS protection and data transfer are not included"},
			banDetailSubs:  []string{"assumed"},
		},
		{
			name:     "Standard with Global tier via native attributes without sku.name assumes Standard",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzureNative,
				ResourceType: "azure-native:network:PublicIPAddress",
				Region:       "eastus",
				Attributes: mustAttributes(t, map[string]any{
					"sku": map[string]any{"tier": "Global"},
				}),
			},
			wantRate:       0.01,
			wantCalls:      1,
			wantDetailSubs: []string{"assumed Standard", "DDoS protection and data transfer are not included"},
		},
		{
			name:     "Basic with no allocation method defaults to Dynamic and ignores Free decoy",
			regional: nil,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "NETWORK/PUBLICIPADDRESS",
				Region:       "eastus",
				Sku:          "basic",
			},
			wantRate:       0.004,
			wantCalls:      2,
			wantDetailSubs: []string{"Dynamic", "Global", "DDoS protection and data transfer are not included"},
		},
		{
			name:     "Basic Static on regional page",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzureNative,
				ResourceType: "Azure-Native:Network:PublicIPAddress",
				Region:       "eastus",
				Tags: map[string]string{
					"sku.name":                 "Basic",
					"publicIPAllocationMethod": "Static",
					"publicIPAddressVersion":   "IPv4",
				},
			},
			wantRate:       0.0036,
			wantCalls:      1,
			wantDetailSubs: []string{"Basic", "Static", "DDoS protection and data transfer are not included"},
		},
		{
			name:     "Basic Dynamic explicit via native attributes",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure-native:network:PublicIPAddress",
				Region:       "eastus",
				Attributes: mustAttributes(t, map[string]any{
					"sku":                      map[string]any{"name": "Basic", "tier": "Regional"},
					"publicIPAllocationMethod": "Dynamic",
					"publicIPAddressVersion":   "IPv4",
				}),
			},
			wantRate:       0.004,
			wantCalls:      1,
			wantDetailSubs: []string{"Basic", "Dynamic"},
		},
		{
			name:     "unknown placeholders read as not set",
			regional: regionalRows,
			global:   globalRows,
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "azure-native:network:PublicIPAddress",
				Region:       "eastus",
				Sku:          pulumiUnknownValue,
				Tags: map[string]string{
					"sku.name":                 pulumiUnknownValue,
					"sku.tier":                 pulumiUnknownValue,
					"publicIPAllocationMethod": pulumiUnknownValue,
					"publicIPAddressVersion":   pulumiUnknownValue,
				},
			},
			wantRate:       0.005,
			wantCalls:      1,
			wantDetailSubs: []string{"assumed Standard"},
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
			wantMonthly := tt.wantRate * pluginsdk.HoursPerMonth
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), wantMonthly)
			}
			if math.Abs(resp.GetUnitPrice()-tt.wantRate) > 1e-9 {
				t.Fatalf("unit_price = %v, want %v", resp.GetUnitPrice(), tt.wantRate)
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

func TestGetProjectedCost_PublicIP_AmbiguityAndDecoyRejection(t *testing.T) {
	t.Parallel()

	t.Run("ambiguous public IP rows return InvalidArgument", func(t *testing.T) {
		t.Parallel()

		rows := []azureclient.PriceItem{
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.005,
				ServiceName:   "Virtual Network",
				ProductName:   "IP Addresses",
				SkuName:       "Standard",
				MeterName:     "Standard IPv4 Static Public IP",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.009,
				ServiceName:   "Virtual Network",
				ProductName:   "IP Addresses",
				SkuName:       "Standard",
				MeterName:     "Standard IPv4 Static Public IP",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
		}
		calc := newRegionalGlobalCalc(t, rows, nil, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/PublicIPAddress",
				Region:       "eastus",
				Sku:          "Standard",
			},
		})
		if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "ambiguous") {
			t.Fatalf("err = %v, want InvalidArgument mentioning ambiguous", err)
		}
	})

	t.Run("only Free and Public IP Prefix decoys return NotFound", func(t *testing.T) {
		t.Parallel()

		decoys := []azureclient.PriceItem{
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.0,
				ServiceName:   "Virtual Network",
				ProductName:   "IP Addresses",
				SkuName:       "Basic",
				MeterName:     "Basic IPv4 Dynamic Public IP - Free",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
			{
				CurrencyCode:  "USD",
				RetailPrice:   0.004,
				ServiceName:   "Virtual Network",
				ProductName:   "Public IP Prefix",
				SkuName:       "Basic",
				MeterName:     "Basic IPv4 Dynamic Public IP",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
			},
			{
				CurrencyCode:     "USD",
				RetailPrice:      0.004,
				ServiceName:      "Virtual Network",
				ProductName:      "IP Addresses",
				SkuName:          "Basic",
				MeterName:        "Basic IPv4 Dynamic Public IP",
				UnitOfMeasure:    "1 Hour",
				Type:             "Consumption",
				EffectiveEndDate: "2024-01-01T00:00:00Z",
			},
		}
		calc := newRegionalGlobalCalc(t, nil, decoys, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     providerAzure,
				ResourceType: "network/PublicIPAddress",
				Region:       "eastus",
				Sku:          "Basic",
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
	})
}

func TestPublicIP_AllRPCs_AgreeOnValidAndRefusedInputs(t *testing.T) {
	t.Parallel()

	regionalRows := publicIPFixture("eastus", false)
	globalRows := publicIPFixture("Global", true)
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
				name: "flat classic tags Standard Global",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/publicIp:PublicIp",
					Region:       "eastus",
					Tags: map[string]string{
						"sku":              "Standard",
						"skuTier":          "Global",
						"allocationMethod": "Static",
						"ipVersion":        "IPv4",
					},
				},
				estimateAttr: map[string]any{
					"location":         "eastus",
					"sku":              "Standard",
					"skuTier":          "Global",
					"allocationMethod": "Static",
					"ipVersion":        "IPv4",
				},
				wantRate: 0.01,
			},
			{
				name: "dotted native tags Basic Static",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzureNative,
					ResourceType: "azure-native:network:PublicIPAddress",
					Region:       "eastus",
					Tags: map[string]string{
						"sku.name":                 "Basic",
						"publicIPAllocationMethod": "Static",
					},
				},
				estimateAttr: map[string]any{
					"location":                 "eastus",
					"sku.name":                 "Basic",
					"publicIPAllocationMethod": "Static",
				},
				wantRate: 0.0036,
			},
			{
				name: "attributes object native Standard",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:PublicIPAddress",
					Region:       "eastus",
					Attributes: mustAttributes(t, map[string]any{
						"sku":                      map[string]any{"name": "Standard", "tier": "Regional"},
						"publicIPAllocationMethod": "Static",
						"publicIPAddressVersion":   "IPv4",
					}),
				},
				estimateAttr: map[string]any{
					"location":                 "eastus",
					"sku":                      map[string]any{"name": "Standard", "tier": "Regional"},
					"publicIPAllocationMethod": "Static",
					"publicIPAddressVersion":   "IPv4",
				},
				wantRate: 0.005,
			},
		}

		for _, tc := range shapes {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()

				calc := newRegionalGlobalCalc(t, regionalRows, globalRows, nil)
				calc.SetBillingAccountID("ba-pip")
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
					ResourceId:       "pip-1",
					Resource:         tc.desc,
					Start:            timestamppb.New(start),
					End:              timestamppb.New(start.Add(24 * time.Hour)),
					BillingAccountId: "ba-pip",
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
				if rec.GetListUnitPrice() != tc.wantRate || rec.GetPricingUnit() != focusUnitHours ||
					rec.GetPricingQuantity() != 24 {
					t.Fatalf(
						"FOCUS basis = %v %s @ %v",
						rec.GetPricingQuantity(),
						rec.GetPricingUnit(),
						rec.GetListUnitPrice(),
					)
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
					ResourceType: "network/PublicIPAddress",
					Sku:          "Standard",
				},
				estimateAttr: map[string]any{"sku": "Standard"},
				wantSub:      "region",
			},
			{
				name: "Standard with Dynamic allocation",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/publicIp:PublicIp",
					Region:       "eastus",
					Tags:         map[string]string{"sku": "Standard", "allocationMethod": "Dynamic"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard", "allocationMethod": "Dynamic"},
				wantSub:      "Dynamic",
			},
			{
				name: "defaulted Standard with Dynamic allocation",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:PublicIPAddress",
					Region:       "eastus",
					Tags:         map[string]string{"publicIPAllocationMethod": "dynamic"},
				},
				estimateAttr: map[string]any{"location": "eastus", "publicIPAllocationMethod": "dynamic"},
				wantSub:      "Dynamic",
			},
			{
				name: "Basic with Global tier classic",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/publicIp:PublicIp",
					Region:       "eastus",
					Tags:         map[string]string{"sku": "Basic", "skuTier": "Global"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Basic", "skuTier": "Global"},
				wantSub:      "Global",
			},
			{
				name: "Basic with Global tier native attributes",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:PublicIPAddress",
					Region:       "eastus",
					Attributes: mustAttributes(
						t,
						map[string]any{"sku": map[string]any{"name": "Basic", "tier": "Global"}},
					),
				},
				estimateAttr: map[string]any{
					"location": "eastus",
					"sku":      map[string]any{"name": "Basic", "tier": "Global"},
				},
				wantSub: "Global",
			},
			{
				name: "IPv6 classic",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure:network/publicIp:PublicIp",
					Region:       "eastus",
					Tags:         map[string]string{"sku": "Standard", "ipVersion": "IPv6"},
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Standard", "ipVersion": "IPv6"},
				wantSub:      "IPv6",
			},
			{
				name: "IPv6 native lowercase",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:PublicIPAddress",
					Region:       "eastus",
					Tags:         map[string]string{"publicIPAddressVersion": "ipv6"},
				},
				estimateAttr: map[string]any{"location": "eastus", "publicIPAddressVersion": "ipv6"},
				wantSub:      "meter",
			},
			{
				name: "StandardV2 SKU",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "azure-native:network:PublicIPAddress",
					Region:       "eastus",
					Attributes:   mustAttributes(t, map[string]any{"sku": map[string]any{"name": "StandardV2"}}),
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": map[string]any{"name": "StandardV2"}},
				wantSub:      "StandardV2",
			},
			{
				name: "other invalid SKU",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/PublicIPAddress",
					Region:       "eastus",
					Sku:          "Premium",
				},
				estimateAttr: map[string]any{"location": "eastus", "sku": "Premium"},
				wantSub:      "Premium",
			},
			{
				name: "invalid tier",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/PublicIPAddress",
					Region:       "eastus",
					Tags:         map[string]string{"skuTier": "Zonal"},
				},
				estimateAttr: map[string]any{"location": "eastus", "skuTier": "Zonal"},
				wantSub:      "Zonal",
			},
			{
				name: "invalid allocation method",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/PublicIPAddress",
					Region:       "eastus",
					Tags:         map[string]string{"allocationMethod": "Auto"},
				},
				estimateAttr: map[string]any{"location": "eastus", "allocationMethod": "Auto"},
				wantSub:      "Auto",
			},
			{
				name: "invalid IP version",
				desc: &finfocusv1.ResourceDescriptor{
					Provider:     providerAzure,
					ResourceType: "network/PublicIPAddress",
					Region:       "eastus",
					Tags:         map[string]string{"ipVersion": "DualStack"},
				},
				estimateAttr: map[string]any{"location": "eastus", "ipVersion": "DualStack"},
				wantSub:      "DualStack",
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

func TestPublicIP_NearMissTokens_ReturnUnimplemented(t *testing.T) {
	t.Parallel()

	calc := newRegionalGlobalCalc(t, publicIPFixture("eastus", false), publicIPFixture("Global", true), nil)
	tokens := []string{
		"azure:network/publicIpPrefix:PublicIpPrefix",
		"azure-native:network:PublicIPPrefix",
		"network/PublicIPPrefix",
		"azure:network/natGatewayPublicIpAssociation:NatGatewayPublicIpAssociation",
		"PublicIPAddress",
		"network/PublicIP",
		"azure:network/publicIp:PublicIpExtra",
	}
	assertTokensUnimplementedEverywhere(t, calc, tokens)
}

func TestPublicIP_LegacyActualTags_MatchesProjected(t *testing.T) {
	t.Parallel()

	calc := newRegionalGlobalCalc(t, publicIPFixture("eastus", false), nil, nil)
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	resp, err := calc.GetActualCost(context.Background(), &finfocusv1.GetActualCostRequest{
		ResourceId: "pip-legacy",
		Tags: map[string]string{
			"resource_type":    "azure:network/publicIp:PublicIp",
			"region":           "eastus",
			"sku":              "Basic",
			"allocationMethod": "Static",
		},
		Start: timestamppb.New(start),
		End:   timestamppb.New(start.Add(pluginsdk.HoursPerMonth * time.Hour)),
	})
	if err != nil {
		t.Fatalf("GetActualCost() error = %v", err)
	}
	want := 0.0036 * pluginsdk.HoursPerMonth
	if got := resp.GetResults()[0].GetCost(); math.Abs(got-want) > 1e-9 {
		t.Fatalf("legacy actual cost = %v, want %v", got, want)
	}
}
