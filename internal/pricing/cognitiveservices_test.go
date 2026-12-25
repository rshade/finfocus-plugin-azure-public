package pricing

import (
	"context"
	"encoding/json"
	"errors"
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
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

func aiDeploymentRow(
	product, sku, meter, armSKU, unit string,
	price float64,
	priceType, endDate, region string,
) azureclient.PriceItem {
	return azureclient.PriceItem{
		ServiceName:      "Foundry Models",
		ProductName:      product,
		SkuName:          sku,
		MeterName:        meter,
		ArmSkuName:       armSKU,
		ArmRegionName:    region,
		CurrencyCode:     "USD",
		UnitOfMeasure:    unit,
		Type:             priceType,
		EffectiveEndDate: endDate,
		RetailPrice:      price,
	}
}

func aiDeploymentEastUSFixture() []azureclient.PriceItem {
	return []azureclient.PriceItem{
		// OpenAI decoys first so exact matching is proven.
		aiDeploymentRow("Azure OpenAI", "Provisioned Throughput Units", "Provisioned Throughput Units",
			"Provisioned Throughput Units", "1/Month", 312.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure OpenAI", "Provisioned Throughput - Overage", "Provisioned Throughput - Overage Unit",
			"Provisioned Throughput - Overage", "1/Hour", 2.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure OpenAI", "Provisioned Throughput - Available", "Provisioned Throughput - Available Unit",
			"Provisioned Throughput - Available", "1/Hour", 2.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure OpenAI", "Az-Provisioned Throughput", "Az-Provisioned Throughput Unit",
			"Az-Provisioned Throughput", "1/Hour", 2.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure OpenAI", "Provisioned Managed Global", "Provisioned Managed Global Unit",
			"OpenAI_Provisioned_Managed_Global", "1/Hour", 9.99, "Reservation", "", "eastus"),
		aiDeploymentRow("Azure OpenAI", "Provisioned Managed Global", "Provisioned Managed Global Unit",
			"OpenAI_Provisioned_Managed_Global", "1/Hour", 8.88, "Consumption", "2025-01-01T00:00:00Z", "eastus"),
		aiDeploymentRow("Azure OpenAI", "Provisioned Managed Data Zone", "Provisioned Managed Data Zone Unit",
			"OpenAI_Provisioned_Managed_DataZone", "1/Hour", 7.77, "Consumption", "2025-01-01T00:00:00Z", "eastus"),
		aiDeploymentRow("Azure OpenAI", "Provisioned Managed Regional", "Provisioned Managed Regional Unit",
			"OpenAI_Provisioned_Throughput", "1/Hour", 6.66, "Consumption", "2025-01-01T00:00:00Z", "eastus"),
		// DeepSeek decoys.
		aiDeploymentRow("Azure Deepseek Models", "Provisioned Throughput Units", "Provisioned Throughput Units",
			"Provisioned Throughput Units", "1/Month", 312.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Deepseek Models", "Provisioned Throughput Units Overage",
			"Provisioned Throughput Units Overage", "Provisioned Throughput Units Overage",
			"1/Hour", 2.0, "Consumption", "", "eastus"),
		// Unpriced provider decoys.
		aiDeploymentRow("Azure BFL Flux Models", "Provisioned Managed Global", "Provisioned Managed Global Unit",
			"BFL_Provisioned_Managed_Global", "1/Hour", 1.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Kimi", "Provisioned Managed Regional", "Provisioned Managed Regional Unit",
			"Provisioned Managed Regional", "1/Hour", 2.0, "Consumption", "", "eastus"),
		// Real rows across all six accepted providers.
		aiDeploymentRow("Azure OpenAI", "Provisioned Managed Global", "Provisioned Managed Global Unit",
			"OpenAI_Provisioned_Managed_Global", "1/Hour", 1.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure OpenAI", "Provisioned Managed Data Zone", "Provisioned Managed Data Zone Unit",
			"OpenAI_Provisioned_Managed_DataZone", "1/Hour", 1.1, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure OpenAI", "Provisioned Managed Regional", "Provisioned Managed Regional Unit",
			"OpenAI_Provisioned_Throughput", "1/Hour", 2.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Deepseek Models", "Provisioned Managed Global", "Provisioned Managed Global Unit",
			"DeepSeek_Provisioned_Managed_Global", "1/Hour", 1.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Deepseek Models", "Provisioned Managed Data Zone", "Provisioned Managed Data Zone Unit",
			"DeepSeek_Provisioned_Managed_DataZone", "1/Hour", 1.1, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Deepseek Models", "Provisioned Managed Regional", "Provisioned Managed Regional Unit",
			"DeepSeek_Provisioned_Managed_Regional", "1/Hour", 2.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Llama Models", "Provisioned Managed Global", "Provisioned Managed Global Unit",
			"Llama_Provisioned_Managed_Global", "1/Hour", 1.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Llama Models", "Provisioned Managed Data Zone", "Provisioned Managed Data Zone Unit",
			"LLama_Provisioned_Managed_DataZone", "1/Hour", 1.1, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Llama Models", "Provisioned Managed Regional", "Provisioned Managed Regional Unit",
			"Llama_Provisioned_Managed_Regional", "1/Hour", 2.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Mistral Models", "Provisioned Managed Global", "Provisioned Managed Global Unit",
			"Mistral_Provisioned_Managed_Global", "1/Hour", 1.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Mistral Models", "Provisioned Managed Data Zone", "Provisioned Managed Data Zone Unit",
			"Mistral_Provisioned_Managed_DataZone", "1/Hour", 1.1, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Mistral Models", "Provisioned Managed Regional", "Provisioned Managed Regional Unit",
			"Mistral_Provisioned_Managed_Regional", "1/Hour", 2.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Grok Models", "Provisioned Managed Global", "Provisioned Managed Global Unit",
			"Grok_Provisioned_Managed_Global", "1/Hour", 1.0, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Grok Models", "Provisioned Managed Data Zone", "Provisioned Managed Data Zone Unit",
			"Grok_Provisioned_Managed_DataZone", "1/Hour", 1.1, "Consumption", "", "eastus"),
		aiDeploymentRow("Azure Grok Models", "Provisioned Managed Regional", "Provisioned Managed Regional Unit",
			"Grok_Provisioned_Managed_Regional", "1/Hour", 2.0, "Consumption", "", "eastus"),
		aiDeploymentRow("MAI Models", "Provisioned Managed Global", "Provisioned Managed Global Unit",
			"Provisioned Managed Global", "1/Hour", 1.0, "Consumption", "", "eastus"),
		aiDeploymentRow("MAI Models", "Provisioned Managed Data Zone", "Provisioned Managed Data Zone Unit",
			"Provisioned Managed Data Zone", "1/Hour", 1.1, "Consumption", "", "eastus"),
		aiDeploymentRow("MAI Models", "Provisioned Managed Regional", "Provisioned Managed Regional Unit",
			"Provisioned Managed Regional", "1/Hour", 2.0, "Consumption", "", "eastus"),
	}
}

func newAIDeploymentFixtureCalc(
	t *testing.T,
	items []azureclient.PriceItem,
	onFilter func(string),
) (*Calculator, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		filter := r.URL.Query().Get("$filter")
		if onFilter != nil {
			onFilter(filter)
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

func TestGetProjectedCost_AIDeployment_OpenAIAndDeepSeekAllTypesWithDecoys(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		format         string
		product        string
		sku            string
		wantRetailSKU  string
		units          int
		wantHourlyRate float64
	}{
		{
			"OpenAI Global", "OpenAI", "Azure OpenAI", "GlobalProvisionedManaged",
			"Provisioned Managed Global", 50, 1.0,
		},
		{
			"OpenAI DataZone", "OpenAI", "Azure OpenAI", "DataZoneProvisionedManaged",
			"Provisioned Managed Data Zone", 100, 1.1,
		},
		{
			"OpenAI Regional", "OpenAI", "Azure OpenAI", "ProvisionedManaged",
			"Provisioned Managed Regional", 15, 2.0,
		},
		{
			"DeepSeek Global", "DeepSeek", "Azure Deepseek Models", "globalprovisionedmanaged",
			"Provisioned Managed Global", 20, 1.0,
		},
		{
			"DeepSeek DataZone", "DEEPSEEK", "Azure Deepseek Models", "DATAZONEPROVISIONEDMANAGED",
			"Provisioned Managed Data Zone", 30, 1.1,
		},
		{
			"DeepSeek Regional", "deepseek", "Azure Deepseek Models", "provisionedmanaged",
			"Provisioned Managed Regional", 10, 2.0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var gotFilter string
			calc, hits := newAIDeploymentFixtureCalc(t, aiDeploymentEastUSFixture(), func(filter string) {
				gotFilter = filter
			})
			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "cognitiveservices/Deployment",
				Region:       "eastus",
				Sku:          tt.sku,
				Tags: map[string]string{
					"sku.capacity": jsonNumber(tt.units),
					"model.format": tt.format,
				},
			}
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: desc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if hits.Load() != 1 {
				t.Fatalf("HTTP hits = %d, want 1", hits.Load())
			}
			for _, want := range []string{
				"serviceName eq 'Foundry Models'",
				"productName eq '" + tt.product + "'",
				"skuName eq '" + tt.wantRetailSKU + "'",
				"armRegionName eq 'eastus'",
			} {
				if !strings.Contains(gotFilter, want) {
					t.Errorf("filter %q missing %q", gotFilter, want)
				}
			}
			wantMonthly := float64(tt.units) * tt.wantHourlyRate * pluginsdk.HoursPerMonth
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), wantMonthly)
			}
			bd := resp.GetCostBreakdown()
			if len(bd) != 1 || math.Abs(bd["provisioned_units"]-wantMonthly) > 1e-9 {
				t.Fatalf("breakdown = %v, want provisioned_units=%v", bd, wantMonthly)
			}
			detail := resp.GetBillingDetail()
			for _, want := range []string{
				jsonNumber(tt.units), "eastus", "idle", "reservations",
			} {
				if !strings.Contains(strings.ToLower(detail), strings.ToLower(want)) {
					t.Errorf("billing_detail %q missing %q", detail, want)
				}
			}

			specResp, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
				Resource: desc,
			})
			if err != nil {
				t.Fatalf("GetPricingSpec() error = %v", err)
			}
			if hits.Load() != 1 {
				t.Fatalf("HTTP hits after cached spec = %d, want 1", hits.Load())
			}
			spec := specResp.GetSpec()
			if spec.GetBillingMode() != billingModePerHour || spec.GetUnit() != specUnitHourName {
				t.Fatalf("spec = %s/%s, want per_hour/hour", spec.GetBillingMode(), spec.GetUnit())
			}
			if math.Abs(spec.GetRatePerUnit()*pluginsdk.HoursPerMonth-resp.GetCostPerMonth()) > 1e-9 {
				t.Fatalf("spec rate*730 = %v, projected = %v",
					spec.GetRatePerUnit()*pluginsdk.HoursPerMonth, resp.GetCostPerMonth())
			}
			if !hasHint(spec.GetMetricHints(), skuCapacityTag) {
				t.Fatalf("spec metric_hints %v missing sku.capacity", spec.GetMetricHints())
			}
			if !containsText(spec.GetAssumptions(), "deployed") {
				t.Fatalf("spec assumptions %v should state rate covers all deployed units", spec.GetAssumptions())
			}
		})
	}
}

func jsonNumber(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func TestGetProjectedCost_AIDeployment_EveryAcceptedProvider(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		format      string
		modelName   string
		wantProduct string
		wantLabel   string
	}{
		{"OpenAI", "openai", "gpt-4o", "Azure OpenAI", "OpenAI"},
		{"DeepSeek", "DeepSeek", "DeepSeek-R1", "Azure Deepseek Models", "DeepSeek"},
		{"Meta", "META", "Meta-Llama-3.3-70B-Instruct", "Azure Llama Models", "Meta"},
		{"Mistral AI", "mistral ai", "Mistral-Large-2411", "Azure Mistral Models", "Mistral AI"},
		{"xAI", "XAI", "grok-3", "Azure Grok Models", "xAI"},
		{"Microsoft MAI upper", "Microsoft", "MAI-DS-R1", "MAI Models", "Microsoft"},
		{"Microsoft MAI lower", "microsoft", "mai-1-preview", "MAI Models", "Microsoft"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var gotFilter string
			calc, hits := newAIDeploymentFixtureCalc(t, aiDeploymentEastUSFixture(), func(filter string) {
				gotFilter = filter
			})
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: "cognitiveservices/Deployment",
					Region:       "eastus",
					Sku:          "ProvisionedManaged",
					Tags: map[string]string{
						"sku.capacity": "25",
						"model.format": tt.format,
						"model.name":   tt.modelName,
					},
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost(%s) error = %v", tt.name, err)
			}
			if hits.Load() != 1 {
				t.Fatalf("HTTP hits = %d, want 1", hits.Load())
			}
			if !strings.Contains(gotFilter, "productName eq '"+tt.wantProduct+"'") {
				t.Fatalf("filter %q missing productName %q", gotFilter, tt.wantProduct)
			}
			wantMonthly := 25 * 2.0 * pluginsdk.HoursPerMonth
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > 1e-9 {
				t.Fatalf("cost = %v, want %v", resp.GetCostPerMonth(), wantMonthly)
			}
			if !strings.Contains(resp.GetBillingDetail(), tt.wantLabel) {
				t.Fatalf("billing_detail %q missing provider %q", resp.GetBillingDetail(), tt.wantLabel)
			}
		})
	}
}

func TestAIDeployment_RegionlessGlobal_EqualDifferentAndNotFound(t *testing.T) {
	t.Parallel()

	t.Run("equal price across regions succeeds on all six RPCs", func(t *testing.T) {
		t.Parallel()
		items := []azureclient.PriceItem{
			aiDeploymentRow("Azure OpenAI", "Provisioned Managed Global", "Provisioned Managed Global Unit",
				"OpenAI_Provisioned_Managed_Global", "1/Hour", 1.0, "Consumption", "", "eastus"),
			aiDeploymentRow("Azure OpenAI", "Provisioned Managed Global", "Provisioned Managed Global Unit",
				"OpenAI_Provisioned_Managed_Global", "1/Hour", 1.0, "Consumption", "", "swedencentral"),
			aiDeploymentRow("Azure OpenAI", "Provisioned Managed Global", "Provisioned Managed Global Unit",
				"OpenAI_Provisioned_Managed_Global", "1/Hour", 1.0, "Consumption", "", "westeurope"),
			aiDeploymentRow("Azure OpenAI", "Az-Provisioned Throughput", "Az-Provisioned Throughput Unit",
				"Az-Provisioned Throughput", "1/Hour", 2.0, "Consumption", "", "Global"),
		}
		var gotFilter string
		calc, hits := newAIDeploymentFixtureCalc(t, items, func(filter string) {
			gotFilter = filter
		})
		calc.SetBillingAccountID("ba-ai-global")
		desc := &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: "azure:cognitive/deployment:Deployment",
			Tags: map[string]string{
				"sku.name":     "GlobalProvisionedManaged",
				"sku.capacity": "50",
				"model.format": "OpenAI",
			},
		}
		ctx := context.Background()

		sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: desc})
		if err != nil || !sup.GetSupported() {
			t.Fatalf("Supports = %v, %v, want supported", sup.GetSupported(), err)
		}
		dr, err := calc.HandleDryRun(ctx, &finfocusv1.DryRunRequest{Resource: desc})
		if err != nil || !dr.GetResourceTypeSupported() || !dr.GetConfigurationValid() {
			t.Fatalf("DryRun supported=%v valid=%v errs=%v",
				dr.GetResourceTypeSupported(), dr.GetConfigurationValid(), dr.GetConfigurationErrors())
		}
		if hits.Load() != 0 {
			t.Fatalf("Supports/DryRun made %d HTTP calls, want 0", hits.Load())
		}

		proj, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: desc})
		if err != nil {
			t.Fatalf("GetProjectedCost() error = %v", err)
		}
		if hits.Load() != 1 {
			t.Fatalf("HTTP hits = %d, want 1", hits.Load())
		}
		if strings.Contains(gotFilter, "armRegionName") {
			t.Fatalf("regionless Global query should not filter by armRegionName: %s", gotFilter)
		}
		wantMonthly := 50 * 1.0 * pluginsdk.HoursPerMonth
		if math.Abs(proj.GetCostPerMonth()-wantMonthly) > 1e-9 {
			t.Fatalf("projected = %v, want %v", proj.GetCostPerMonth(), wantMonthly)
		}
		detail := strings.ToLower(proj.GetBillingDetail())
		if !strings.Contains(detail, "no region") || !strings.Contains(detail, "same price in every region") {
			t.Fatalf("billing_detail %q must state no region was given and same price in every region",
				proj.GetBillingDetail())
		}

		estAttrs, _ := structpb.NewStruct(map[string]any{
			"sku":   map[string]any{"name": "GlobalProvisionedManaged", "capacity": 50},
			"model": map[string]any{"format": "OpenAI", "name": "gpt-4o"},
		})
		est, err := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
			ResourceType: "azure:cognitive/deployment:Deployment",
			Attributes:   estAttrs,
		})
		if err != nil {
			t.Fatalf("EstimateCost() error = %v", err)
		}
		if math.Abs(est.GetCostMonthly()-wantMonthly) > 1e-9 {
			t.Fatalf("estimate = %v, want %v", est.GetCostMonthly(), wantMonthly)
		}

		specResp, err := calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: desc})
		if err != nil {
			t.Fatalf("GetPricingSpec() error = %v", err)
		}
		if math.Abs(specResp.GetSpec().GetRatePerUnit()-50.0) > 1e-9 {
			t.Fatalf("spec rate = %v, want 50.0", specResp.GetSpec().GetRatePerUnit())
		}

		start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
		act, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
			Resource: desc,
			Start:    timestamppb.New(start),
			End:      timestamppb.New(start.Add(24 * time.Hour)),
		})
		if err != nil {
			t.Fatalf("GetActualCost() error = %v", err)
		}
		want24h := 50 * 1.0 * 24.0
		if math.Abs(act.GetResults()[0].GetCost()-want24h) > 1e-9 {
			t.Fatalf("actual 24h = %v, want %v", act.GetResults()[0].GetCost(), want24h)
		}
		rec := act.GetResults()[0].GetFocusRecord()
		if rec == nil {
			t.Fatal("focus_record is nil")
		}
		if err := pluginsdk.ValidateFocusRecord(rec); err != nil {
			t.Fatalf("ValidateFocusRecord() = %v", err)
		}
		assertAIDeploymentFocus(t, rec, 24.0*50.0, 1.0)
	})

	t.Run("different prices across regions returns InvalidArgument asking for region", func(t *testing.T) {
		t.Parallel()
		items := []azureclient.PriceItem{
			aiDeploymentRow("Azure OpenAI", "Provisioned Managed Global", "Provisioned Managed Global Unit",
				"OpenAI_Provisioned_Managed_Global", "1/Hour", 1.0, "Consumption", "", "eastus"),
			aiDeploymentRow("Azure OpenAI", "Provisioned Managed Global", "Provisioned Managed Global Unit",
				"OpenAI_Provisioned_Managed_Global", "1/Hour", 1.2, "Consumption", "", "swedencentral"),
		}
		calc, _ := newAIDeploymentFixtureCalc(t, items, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "cognitiveservices/Deployment",
				Sku:          "GlobalProvisionedManaged",
				Tags:         map[string]string{"sku.capacity": "50", "model.format": "OpenAI"},
			},
		})
		assertInvalidArgument(t, err, "region")
	})

	t.Run("different currencies across regions returns InvalidArgument asking for region", func(t *testing.T) {
		t.Parallel()
		eurRow := aiDeploymentRow("Azure OpenAI", "Provisioned Managed Global", "Provisioned Managed Global Unit",
			"OpenAI_Provisioned_Managed_Global", "1/Hour", 1.0, "Consumption", "", "westeurope")
		eurRow.CurrencyCode = "EUR"
		items := []azureclient.PriceItem{
			aiDeploymentRow("Azure OpenAI", "Provisioned Managed Global", "Provisioned Managed Global Unit",
				"OpenAI_Provisioned_Managed_Global", "1/Hour", 1.0, "Consumption", "", "eastus"),
			eurRow,
		}
		calc, _ := newAIDeploymentFixtureCalc(t, items, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "cognitiveservices/Deployment",
				Sku:          "GlobalProvisionedManaged",
				Tags:         map[string]string{"sku.capacity": "50", "model.format": "OpenAI"},
			},
		})
		assertInvalidArgument(t, err, "region")
	})

	t.Run("no rows returns NotFound", func(t *testing.T) {
		t.Parallel()
		calc, _ := newAIDeploymentFixtureCalc(t, []azureclient.PriceItem{}, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "cognitiveservices/Deployment",
				Sku:          "GlobalProvisionedManaged",
				Tags:         map[string]string{"sku.capacity": "50", "model.format": "OpenAI"},
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
	})
}

func TestAIDeployment_RegionlessDataZoneAndRegional_RefusedOnAllSixRPCsWithoutHTTP(t *testing.T) {
	t.Parallel()

	calc, hits := newAIDeploymentFixtureCalc(t, aiDeploymentEastUSFixture(), nil)

	for _, deployType := range []string{"DataZoneProvisionedManaged", "ProvisionedManaged"} {
		t.Run(deployType, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "cognitiveservices/Deployment",
				Sku:          deployType,
				Tags:         map[string]string{"sku.capacity": "50", "model.format": "OpenAI"},
			}
			estAttrs, _ := structpb.NewStruct(map[string]any{
				"sku":   map[string]any{"name": deployType, "capacity": 50},
				"model": map[string]any{"format": "OpenAI"},
			})

			checkMsg := func(rpc, msg string) {
				t.Helper()
				if !strings.HasPrefix(msg, "missing required fields: region") {
					t.Errorf("%s message %q must start with 'missing required fields: region'", rpc, msg)
				}
				lower := strings.ToLower(msg)
				for _, want := range []string{"depends on the region", "account", "set region to the account's location"} {
					if !strings.Contains(lower, want) {
						t.Errorf("%s message %q missing %q", rpc, msg, want)
					}
				}
			}

			_, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: desc})
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("GetProjectedCost code = %s, want InvalidArgument (%v)", status.Code(err), err)
			}
			projMsg := status.Convert(err).Message()
			checkMsg("GetProjectedCost", projMsg)

			_, err = calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{Resource: desc})
			if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != projMsg {
				t.Fatalf("GetActualCost err = %v, want same message %q", err, projMsg)
			}

			_, err = calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: desc})
			if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != projMsg {
				t.Fatalf("GetPricingSpec err = %v, want same message %q", err, projMsg)
			}

			_, err = calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: "cognitiveservices/Deployment",
				Attributes:   estAttrs,
			})
			if status.Code(err) != codes.InvalidArgument || status.Convert(err).Message() != projMsg {
				t.Fatalf("EstimateCost err = %v, want same message %q", err, projMsg)
			}

			sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: desc})
			if err != nil || sup.GetSupported() {
				t.Fatalf("Supports = %v, %v, want unsupported", sup.GetSupported(), err)
			}
			if sup.GetReason() != projMsg {
				t.Fatalf("Supports reason = %q, want %q", sup.GetReason(), projMsg)
			}

			dr, err := calc.HandleDryRun(ctx, &finfocusv1.DryRunRequest{Resource: desc})
			if err != nil || !dr.GetResourceTypeSupported() || dr.GetConfigurationValid() {
				t.Fatalf("DryRun supported=%v valid=%v err=%v",
					dr.GetResourceTypeSupported(), dr.GetConfigurationValid(), err)
			}
			if len(dr.GetConfigurationErrors()) != 1 || dr.GetConfigurationErrors()[0] != projMsg {
				t.Fatalf("DryRun errors = %v, want [%q]", dr.GetConfigurationErrors(), projMsg)
			}

			_, mapErr := MapDescriptorToQuery(desc)
			if !errors.Is(mapErr, ErrMissingRequiredFields) {
				t.Fatalf("MapDescriptorToQuery err = %v, want ErrMissingRequiredFields", mapErr)
			}
		})
	}
	t.Cleanup(func() {
		if hits.Load() != 0 {
			t.Errorf("expected 0 HTTP hits, got %d", hits.Load())
		}
	})
}

func TestAIDeployment_PayPerTokenNames_RefusedOnAllSixRPCsWithoutHTTP(t *testing.T) {
	t.Parallel()

	calc, hits := newAIDeploymentFixtureCalc(t, aiDeploymentEastUSFixture(), nil)
	payPerToken := []string{
		"Standard", "GlobalStandard", "DataZoneStandard",
		"GlobalBatch", "DataZoneBatch", "DeveloperTier",
		"standard", "globalstandard",
	}

	for _, sku := range payPerToken {
		t.Run(sku, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "cognitiveservices/Deployment",
				Region:       "eastus",
				Sku:          sku,
				Tags:         map[string]string{"sku.capacity": "10", "model.format": "OpenAI"},
			}
			estAttrs, _ := structpb.NewStruct(map[string]any{
				"location": "eastus",
				"sku":      map[string]any{"name": sku, "capacity": 10},
				"model":    map[string]any{"format": "OpenAI"},
			})

			checkErr := func(rpc string, err error) {
				t.Helper()
				if status.Code(err) != codes.InvalidArgument {
					t.Fatalf("%s code = %s, want InvalidArgument (%v)", rpc, status.Code(err), err)
				}
				lower := strings.ToLower(status.Convert(err).Message())
				for _, want := range []string{"tokens", "token usage", "provisioned"} {
					if !strings.Contains(lower, want) {
						t.Errorf("%s message %q missing %q", rpc, lower, want)
					}
				}
			}

			resp, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: desc})
			if resp != nil {
				t.Fatalf("pay-per-token %s must not return a quote: %v", sku, resp)
			}
			checkErr("GetProjectedCost", err)

			_, err = calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{Resource: desc})
			checkErr("GetActualCost", err)

			_, err = calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: desc})
			checkErr("GetPricingSpec", err)

			_, err = calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: "cognitiveservices/Deployment",
				Attributes:   estAttrs,
			})
			checkErr("EstimateCost", err)

			sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: desc})
			if err != nil || sup.GetSupported() || !strings.Contains(strings.ToLower(sup.GetReason()), "tokens") {
				t.Fatalf("Supports = %v, reason=%q, err=%v", sup.GetSupported(), sup.GetReason(), err)
			}

			dr, err := calc.HandleDryRun(ctx, &finfocusv1.DryRunRequest{Resource: desc})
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

func TestAIDeployment_InvalidInputs_RefusedOnAllSixRPCsWithoutHTTP(t *testing.T) {
	t.Parallel()

	calc, hits := newAIDeploymentFixtureCalc(t, aiDeploymentEastUSFixture(), nil)
	capOnlyObj, _ := structpb.NewStruct(map[string]any{
		"sku":   map[string]any{"capacity": 10},
		"model": map[string]any{"format": "OpenAI"},
	})

	tests := []struct {
		name        string
		desc        *finfocusv1.ResourceDescriptor
		estAttrs    map[string]any
		wantSubstrs []string
	}{
		{
			name: "missing sku",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment", Region: "eastus",
				Tags: map[string]string{"sku.capacity": "10", "model.format": "OpenAI"},
			},
			estAttrs: map[string]any{
				"location": "eastus", "capacity": 10, "model": map[string]any{"format": "OpenAI"},
			},
			wantSubstrs: []string{"sku"},
		},
		{
			name: "missing sku in capacity-only native object",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure-native", ResourceType: "azure-native:cognitiveservices:Deployment",
				Region: "eastus", Attributes: capOnlyObj,
			},
			estAttrs: map[string]any{
				"location": "eastus",
				"sku":      map[string]any{"capacity": 10},
				"model":    map[string]any{"format": "OpenAI"},
			},
			wantSubstrs: []string{"sku"},
		},
		{
			name: "unknown sku lists all three accepted names",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment", Region: "eastus", Sku: "CustomTier",
				Tags: map[string]string{"sku.capacity": "10", "model.format": "OpenAI"},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": "CustomTier", "capacity": 10, "model": map[string]any{"format": "OpenAI"},
			},
			wantSubstrs: []string{"GlobalProvisionedManaged", "DataZoneProvisionedManaged", "ProvisionedManaged"},
		},
		{
			name: "missing sku.capacity",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment", Region: "eastus",
				Sku: "GlobalProvisionedManaged", Tags: map[string]string{"model.format": "OpenAI"},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": "GlobalProvisionedManaged", "model": map[string]any{"format": "OpenAI"},
			},
			wantSubstrs: []string{"sku.capacity"},
		},
		{
			name: "zero capacity",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment", Region: "eastus",
				Sku: "GlobalProvisionedManaged", Tags: map[string]string{"sku.capacity": "0", "model.format": "OpenAI"},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": map[string]any{"name": "GlobalProvisionedManaged", "capacity": 0},
				"model": map[string]any{"format": "OpenAI"},
			},
			wantSubstrs: []string{"capacity"},
		},
		{
			name: "negative capacity",
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "cognitiveservices/Deployment",
				Region:       "eastus",
				Sku:          "GlobalProvisionedManaged",
				Tags:         map[string]string{"sku.capacity": "-5", "model.format": "OpenAI"},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": map[string]any{"name": "GlobalProvisionedManaged", "capacity": -5},
				"model": map[string]any{"format": "OpenAI"},
			},
			wantSubstrs: []string{"capacity"},
		},
		{
			name: "fractional capacity",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment", Region: "eastus",
				Sku:  "GlobalProvisionedManaged",
				Tags: map[string]string{"sku.capacity": "1.5", "model.format": "OpenAI"},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": map[string]any{"name": "GlobalProvisionedManaged", "capacity": 1.5},
				"model": map[string]any{"format": "OpenAI"},
			},
			wantSubstrs: []string{"capacity"},
		},
		{
			name: "capacity over 1000000",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment", Region: "eastus",
				Sku:  "GlobalProvisionedManaged",
				Tags: map[string]string{"sku.capacity": "1000001", "model.format": "OpenAI"},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": map[string]any{"name": "GlobalProvisionedManaged", "capacity": 1000001},
				"model": map[string]any{"format": "OpenAI"},
			},
			wantSubstrs: []string{"capacity"},
		},
		{
			name: "non-numeric capacity",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment", Region: "eastus",
				Sku:  "GlobalProvisionedManaged",
				Tags: map[string]string{"sku.capacity": "ten", "model.format": "OpenAI"},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": map[string]any{"name": "GlobalProvisionedManaged", "capacity": "ten"},
				"model": map[string]any{"format": "OpenAI"},
			},
			wantSubstrs: []string{"capacity"},
		},
		{
			name: "missing model.format",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment", Region: "eastus",
				Sku: "GlobalProvisionedManaged", Tags: map[string]string{"sku.capacity": "10"},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": map[string]any{"name": "GlobalProvisionedManaged", "capacity": 10},
			},
			wantSubstrs: []string{"model.format"},
		},
		{
			name: "collapsed model tag only leaves model.format missing",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment", Region: "eastus",
				Sku: "GlobalProvisionedManaged", Tags: map[string]string{"sku.capacity": "10", "model": "gpt-4o"},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": map[string]any{"name": "GlobalProvisionedManaged", "capacity": 10},
				"model": "gpt-4o",
			},
			wantSubstrs: []string{"model.format"},
		},
		{
			name: "unsupported model provider Cohere",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment", Region: "eastus",
				Sku:  "GlobalProvisionedManaged",
				Tags: map[string]string{"sku.capacity": "10", "model.format": "Cohere"},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": map[string]any{"name": "GlobalProvisionedManaged", "capacity": 10},
				"model": map[string]any{"format": "Cohere"},
			},
			wantSubstrs: []string{"Cohere"},
		},
		{
			name: "Microsoft non-MAI model Phi-4 refused",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment", Region: "eastus",
				Sku: "GlobalProvisionedManaged",
				Tags: map[string]string{
					"sku.capacity": "10", "model.format": "Microsoft", "model.name": "Phi-4",
				},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": map[string]any{"name": "GlobalProvisionedManaged", "capacity": 10},
				"model": map[string]any{"format": "Microsoft", "name": "Phi-4"},
			},
			wantSubstrs: []string{"Microsoft"},
		},
		{
			name: "Microsoft with missing model.name refused",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment", Region: "eastus",
				Sku: "GlobalProvisionedManaged",
				Tags: map[string]string{
					"sku.capacity": "10", "model.format": "Microsoft",
				},
			},
			estAttrs: map[string]any{
				"location": "eastus", "sku": map[string]any{"name": "GlobalProvisionedManaged", "capacity": 10},
				"model": map[string]any{"format": "Microsoft"},
			},
			wantSubstrs: []string{"Microsoft"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()

			check := func(rpc string, err error) {
				t.Helper()
				if status.Code(err) != codes.InvalidArgument {
					t.Fatalf("%s code = %s, want InvalidArgument (%v)", rpc, status.Code(err), err)
				}
				msg := status.Convert(err).Message()
				for _, sub := range tt.wantSubstrs {
					if !strings.Contains(msg, sub) {
						t.Errorf("%s message %q missing %q", rpc, msg, sub)
					}
				}
			}

			_, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: tt.desc})
			check("GetProjectedCost", err)

			_, err = calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{Resource: tt.desc})
			check("GetActualCost", err)

			_, err = calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: tt.desc})
			check("GetPricingSpec", err)

			estStruct, _ := structpb.NewStruct(tt.estAttrs)
			_, err = calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: tt.desc.GetResourceType(), Attributes: estStruct,
			})
			check("EstimateCost", err)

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

func TestAIDeployment_InputShapes_AllTokensTagsAndAttributes(t *testing.T) {
	t.Parallel()

	calc, _ := newAIDeploymentFixtureCalc(t, aiDeploymentEastUSFixture(), nil)
	calc.SetBillingAccountID("ba-ai-shapes")

	classicAttrs, _ := structpb.NewStruct(map[string]any{
		"sku":   map[string]any{"name": "ProvisionedManaged", "capacity": 15},
		"model": map[string]any{"format": "OpenAI", "name": "gpt-4o", "version": "2024-08-06"},
	})
	nativeAttrs, _ := structpb.NewStruct(map[string]any{
		"sku": map[string]any{"name": "DataZoneProvisionedManaged", "capacity": 20},
		"properties": map[string]any{
			"model": map[string]any{"format": "Microsoft", "name": "MAI-DS-R1", "version": "1"},
		},
	})

	cases := []struct {
		name          string
		desc          *finfocusv1.ResourceDescriptor
		estType       string
		estAttrs      map[string]any
		wantUnits     float64
		wantUnitPrice float64
	}{
		{
			name: "descriptor Sku with flat tags and boundary capacity 1",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment",
				Region: "eastus", Sku: "ProvisionedManaged",
				Tags: map[string]string{"capacity": "1", "model.format": "OpenAI"},
			},
			estType: "COGNITIVESERVICES/DEPLOYMENT",
			estAttrs: map[string]any{
				"region": "eastus", "sku": "ProvisionedManaged", "capacity": 1, "model.format": "OpenAI",
			},
			wantUnits: 1, wantUnitPrice: 2.0,
		},
		{
			name: "flat tags with location tag and boundary capacity 1000000",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure:cognitive/deployment:Deployment",
				Tags: map[string]string{
					"location":     "eastus",
					"sku":          "DataZoneProvisionedManaged",
					"capacity":     "1000000",
					"model.format": "DeepSeek",
				},
			},
			estType: "AZURE:COGNITIVE/DEPLOYMENT:DEPLOYMENT",
			estAttrs: map[string]any{
				"location": "eastus", "sku": "DataZoneProvisionedManaged",
				"capacity": 1000000, "model.format": "DeepSeek",
			},
			wantUnits: 1000000, wantUnitPrice: 1.1,
		},
		{
			name: "dotted native tags with region tag",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure-native", ResourceType: "azure-native:cognitiveservices:Deployment",
				Tags: map[string]string{
					"region":                  "eastus",
					"sku.name":                "ProvisionedManaged",
					"sku.capacity":            "40",
					"properties.model.format": "Meta",
					"properties.model.name":   "Llama-3.3-70B",
				},
			},
			estType: "AZURE-NATIVE:COGNITIVESERVICES:DEPLOYMENT",
			estAttrs: map[string]any{
				"region": "eastus", "sku.name": "ProvisionedManaged", "sku.capacity": 40,
				"properties.model.format": "Meta",
			},
			wantUnits: 40, wantUnitPrice: 2.0,
		},
		{
			name: "classic attributes object",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "azure:cognitive/deployment:Deployment",
				Region: "eastus", Attributes: classicAttrs,
			},
			estType: "azure:cognitive/deployment:Deployment",
			estAttrs: map[string]any{
				"location": "eastus",
				"sku":      map[string]any{"name": "ProvisionedManaged", "capacity": 15},
				"model":    map[string]any{"format": "OpenAI", "name": "gpt-4o", "version": "2024-08-06"},
			},
			wantUnits: 15, wantUnitPrice: 2.0,
		},
		{
			name: "native attributes object with Microsoft MAI",
			desc: &finfocusv1.ResourceDescriptor{
				Provider: "azure-native", ResourceType: "azure-native:cognitiveservices:Deployment",
				Region: "eastus", Attributes: nativeAttrs,
			},
			estType: "azure-native:cognitiveservices:Deployment",
			estAttrs: map[string]any{
				"location": "eastus",
				"sku":      map[string]any{"name": "DataZoneProvisionedManaged", "capacity": 20},
				"properties": map[string]any{
					"model": map[string]any{"format": "Microsoft", "name": "MAI-DS-R1", "version": "1"},
				},
			},
			wantUnits: 20, wantUnitPrice: 1.1,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			wantMonthly := tt.wantUnits * tt.wantUnitPrice * pluginsdk.HoursPerMonth

			proj, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: tt.desc})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if math.Abs(proj.GetCostPerMonth()-wantMonthly) > 1e-6 {
				t.Fatalf("projected = %v, want %v", proj.GetCostPerMonth(), wantMonthly)
			}

			estStruct, _ := structpb.NewStruct(tt.estAttrs)
			est, err := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: tt.estType, Attributes: estStruct,
			})
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if math.Abs(est.GetCostMonthly()-wantMonthly) > 1e-6 {
				t.Fatalf("estimate = %v, want %v", est.GetCostMonthly(), wantMonthly)
			}

			start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
			act, err := calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{
				Resource: tt.desc,
				Start:    timestamppb.New(start),
				End:      timestamppb.New(start.Add(24 * time.Hour)),
			})
			if err != nil {
				t.Fatalf("GetActualCost() error = %v", err)
			}
			want24h := tt.wantUnits * tt.wantUnitPrice * 24.0
			if math.Abs(act.GetResults()[0].GetCost()-want24h) > 1e-6 {
				t.Fatalf("actual = %v, want %v", act.GetResults()[0].GetCost(), want24h)
			}
			assertAIDeploymentFocus(t, act.GetResults()[0].GetFocusRecord(), 24.0*tt.wantUnits, tt.wantUnitPrice)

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

func assertAIDeploymentFocus(
	t *testing.T,
	rec *finfocusv1.FocusCostRecord,
	wantQty, wantUnitPrice float64,
) {
	t.Helper()
	if rec == nil {
		t.Fatal("focus_record is nil")
	}
	if rec.GetServiceName() != "Azure AI Services" ||
		rec.GetServiceCategory() != finfocusv1.FocusServiceCategory_FOCUS_SERVICE_CATEGORY_MACHINE_LEARNING ||
		rec.GetServiceSubcategory() != "AI Platforms" {
		t.Fatalf("FOCUS service = %q / %s / %q",
			rec.GetServiceName(), rec.GetServiceCategory(), rec.GetServiceSubcategory())
	}
	if rec.GetPricingUnit() != "Units/Hour" || rec.GetConsumedUnit() != "Units/Hour" {
		t.Fatalf("FOCUS units = %q/%q, want Units/Hour", rec.GetPricingUnit(), rec.GetConsumedUnit())
	}
	if math.Abs(rec.GetPricingQuantity()-wantQty) > 1e-9 || math.Abs(rec.GetConsumedQuantity()-wantQty) > 1e-9 {
		t.Fatalf("FOCUS qty = %v/%v, want %v", rec.GetPricingQuantity(), rec.GetConsumedQuantity(), wantQty)
	}
	if math.Abs(rec.GetListUnitPrice()-wantUnitPrice) > 1e-9 ||
		math.Abs(rec.GetContractedUnitPrice()-wantUnitPrice) > 1e-9 {
		t.Fatalf("FOCUS unit price = %v/%v, want %v",
			rec.GetListUnitPrice(), rec.GetContractedUnitPrice(), wantUnitPrice)
	}
}

func TestAIDeployment_GetActualCost_TagOnlyPathReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	calc, hits := newAIDeploymentFixtureCalc(t, aiDeploymentEastUSFixture(), nil)
	_, err := calc.GetActualCost(context.Background(), &finfocusv1.GetActualCostRequest{
		ResourceId: "ai-dep-1",
		Tags: map[string]string{
			"resource_type": "cognitiveservices/Deployment",
			"sku":           "GlobalProvisionedManaged",
			"region":        "eastus",
		},
	})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %s, want InvalidArgument (%v)", status.Code(err), err)
	}
	msg := status.Convert(err).Message()
	if !strings.Contains(msg, "sku.capacity") || !strings.Contains(msg, "model.format") {
		t.Fatalf("message = %q, want sku.capacity and model.format", msg)
	}
	if hits.Load() != 0 {
		t.Fatalf("HTTP hits = %d, want 0", hits.Load())
	}
}

func TestAIDeployment_NearMissTokens_StayUnimplemented(t *testing.T) {
	t.Parallel()

	calc, hits := newAIDeploymentFixtureCalc(t, aiDeploymentEastUSFixture(), nil)
	nearMisses := []string{
		"azure:cognitive/account:Account",
		"azure:cognitive/aIServices:AIServices",
		"azure-native:cognitiveservices:Account",
		"azure-native:cognitiveservices:CommitmentPlan",
		"azure-native:machinelearningservices:OnlineDeployment",
		"azure-native:machinelearningservices:EndpointDeployment",
	}

	for _, token := range nearMisses {
		t.Run(token, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: token,
				Region:       "eastus",
				Sku:          "GlobalProvisionedManaged",
				Tags:         map[string]string{"sku.capacity": "10", "model.format": "OpenAI"},
			}
			_, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: desc})
			if status.Code(err) != codes.Unimplemented {
				t.Fatalf("GetProjectedCost(%s) code = %s, want Unimplemented", token, status.Code(err))
			}
			_, err = calc.GetActualCost(ctx, &finfocusv1.GetActualCostRequest{Resource: desc})
			if status.Code(err) != codes.Unimplemented {
				t.Fatalf("GetActualCost(%s) code = %s, want Unimplemented", token, status.Code(err))
			}
			_, err = calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: desc})
			if status.Code(err) != codes.Unimplemented {
				t.Fatalf("GetPricingSpec(%s) code = %s, want Unimplemented", token, status.Code(err))
			}
			st, _ := structpb.NewStruct(map[string]any{
				"location": "eastus", "sku": "GlobalProvisionedManaged",
				"capacity": 10, "model": map[string]any{"format": "OpenAI"},
			})
			_, err = calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{ResourceType: token, Attributes: st})
			if status.Code(err) != codes.Unimplemented {
				t.Fatalf("EstimateCost(%s) code = %s, want Unimplemented", token, status.Code(err))
			}
			sup, err := calc.Supports(ctx, &finfocusv1.SupportsRequest{Resource: desc})
			if err != nil || sup.GetSupported() {
				t.Fatalf("Supports(%s) = %v, %v, want unsupported", token, sup.GetSupported(), err)
			}
			dr, err := calc.HandleDryRun(ctx, &finfocusv1.DryRunRequest{Resource: desc})
			if err != nil || dr.GetResourceTypeSupported() {
				t.Fatalf("DryRun(%s) supported=%v err=%v, want unsupported", token, dr.GetResourceTypeSupported(), err)
			}
		})
	}
	t.Cleanup(func() {
		if hits.Load() != 0 {
			t.Errorf("expected 0 HTTP hits, got %d", hits.Load())
		}
	})
}

func TestAIDeployment_RegionalNotFoundAndDecoysOnly_NamesProviderTypeAndRegion(t *testing.T) {
	t.Parallel()

	t.Run("empty page returns NotFound naming provider type region", func(t *testing.T) {
		t.Parallel()
		calc, hits := newAIDeploymentFixtureCalc(t, []azureclient.PriceItem{}, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment",
				Region: "japaneast", Sku: "ProvisionedManaged",
				Tags: map[string]string{"sku.capacity": "10", "model.format": "DeepSeek"},
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
		msg := status.Convert(err).Message()
		for _, want := range []string{"DeepSeek", "ProvisionedManaged", "japaneast"} {
			if !strings.Contains(msg, want) {
				t.Errorf("NotFound message %q missing %q", msg, want)
			}
		}
		if hits.Load() != 1 {
			t.Fatalf("HTTP hits = %d, want 1", hits.Load())
		}
	})

	t.Run("decoys-only page returns NotFound naming provider type region", func(t *testing.T) {
		t.Parallel()
		decoys := []azureclient.PriceItem{
			aiDeploymentRow("Azure OpenAI", "Provisioned Throughput Units", "Provisioned Throughput Units",
				"Provisioned Throughput Units", "1/Month", 312.0, "Consumption", "", "eastus"),
			aiDeploymentRow("Azure OpenAI", "Provisioned Throughput - Overage", "Provisioned Throughput - Overage Unit",
				"Provisioned Throughput - Overage", "1/Hour", 2.0, "Consumption", "", "eastus"),
			aiDeploymentRow("Azure OpenAI", "Provisioned Throughput - Available",
				"Provisioned Throughput - Available Unit",
				"Provisioned Throughput - Available", "1/Hour", 2.0, "Consumption", "", "eastus"),
			aiDeploymentRow("Azure OpenAI", "Az-Provisioned Throughput", "Az-Provisioned Throughput Unit",
				"Az-Provisioned Throughput", "1/Hour", 2.0, "Consumption", "", "eastus"),
			aiDeploymentRow("Azure OpenAI", "Provisioned Managed Regional", "Provisioned Managed Regional Unit",
				"OpenAI_Provisioned_Throughput", "1/Hour", 2.0, "Reservation", "", "eastus"),
			aiDeploymentRow("Azure OpenAI", "Provisioned Managed Regional", "Provisioned Managed Regional Unit",
				"OpenAI_Provisioned_Throughput", "1/Hour", 2.0, "Consumption", "2025-01-01T00:00:00Z", "eastus"),
		}
		calc, hits := newAIDeploymentFixtureCalc(t, decoys, nil)
		_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider: "azure", ResourceType: "cognitiveservices/Deployment",
				Region: "eastus", Sku: "ProvisionedManaged",
				Tags: map[string]string{"sku.capacity": "10", "model.format": "OpenAI"},
			},
		})
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
		msg := status.Convert(err).Message()
		for _, want := range []string{"OpenAI", "ProvisionedManaged", "eastus"} {
			if !strings.Contains(msg, want) {
				t.Errorf("NotFound message %q missing %q", msg, want)
			}
		}
		if hits.Load() != 1 {
			t.Fatalf("HTTP hits = %d, want 1", hits.Load())
		}
	})
}

func TestEstimateCost_AIDeployment_UnknownInputsRefusedByName(t *testing.T) {
	t.Parallel()

	calc, hits := newAIDeploymentFixtureCalc(t, aiDeploymentEastUSFixture(), nil)
	unk := pulumiUnknownValue

	tests := []struct {
		name      string
		attrs     map[string]any
		wantField string
	}{
		{
			"location",
			map[string]any{
				"location": unk,
				"sku":      map[string]any{"name": "ProvisionedManaged", "capacity": 10},
				"model":    map[string]any{"format": "OpenAI"},
			},
			"location",
		},
		{
			"region",
			map[string]any{
				"region": unk,
				"sku":    map[string]any{"name": "ProvisionedManaged", "capacity": 10},
				"model":  map[string]any{"format": "OpenAI"},
			},
			"region",
		},
		{
			"whole sku",
			map[string]any{"sku": unk, "capacity": 10, "model": map[string]any{"format": "OpenAI"}},
			"sku",
		},
		{
			"vmSize",
			map[string]any{"vmSize": unk, "capacity": 10, "model": map[string]any{"format": "OpenAI"}},
			"vmSize",
		},
		{
			"armSkuName",
			map[string]any{"armSkuName": unk, "capacity": 10, "model": map[string]any{"format": "OpenAI"}},
			"armSkuName",
		},
		{
			"disk_type",
			map[string]any{"disk_type": unk, "capacity": 10, "model": map[string]any{"format": "OpenAI"}},
			"disk_type",
		},
		{
			"diskType",
			map[string]any{"diskType": unk, "capacity": 10, "model": map[string]any{"format": "OpenAI"}},
			"diskType",
		},
		{
			"nested sku.name",
			map[string]any{
				"sku":   map[string]any{"name": unk, "capacity": 10},
				"model": map[string]any{"format": "OpenAI"},
			},
			"sku.name",
		},
		{
			"nested sku.capacity",
			map[string]any{
				"sku":   map[string]any{"name": "GlobalProvisionedManaged", "capacity": unk},
				"model": map[string]any{"format": "OpenAI"},
			},
			"sku.capacity",
		},
		{
			"flat capacity",
			map[string]any{
				"sku": "GlobalProvisionedManaged", "capacity": unk, "model": map[string]any{"format": "OpenAI"},
			},
			"capacity",
		},
		{
			"whole model object",
			map[string]any{
				"sku": map[string]any{"name": "GlobalProvisionedManaged", "capacity": 10}, "model": unk,
			},
			"model",
		},
		{
			"classic nested model.format",
			map[string]any{
				"sku":   map[string]any{"name": "GlobalProvisionedManaged", "capacity": 10},
				"model": map[string]any{"format": unk, "name": "gpt-4o"},
			},
			"model.format",
		},
		{
			"whole properties object",
			map[string]any{
				"sku":        map[string]any{"name": "GlobalProvisionedManaged", "capacity": 10},
				"properties": unk,
			},
			"properties",
		},
		{
			"native nested properties.model",
			map[string]any{
				"sku":        map[string]any{"name": "GlobalProvisionedManaged", "capacity": 10},
				"properties": map[string]any{"model": unk},
			},
			"properties.model",
		},
		{
			"native two-level properties.model.format",
			map[string]any{
				"sku":        map[string]any{"name": "GlobalProvisionedManaged", "capacity": 10},
				"properties": map[string]any{"model": map[string]any{"format": unk, "name": "gpt-4o"}},
			},
			"properties.model.format",
		},
		{
			"flat dotted properties.model.format",
			map[string]any{
				"sku":                     map[string]any{"name": "GlobalProvisionedManaged", "capacity": 10},
				"properties.model.format": unk,
			},
			"properties.model.format",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			st, _ := structpb.NewStruct(tt.attrs)
			_, err := calc.EstimateCost(context.Background(), &finfocusv1.EstimateCostRequest{
				ResourceType: "azure-native:cognitiveservices:Deployment",
				Attributes:   st,
			})
			assertInvalidArgument(t, err, tt.wantField)
		})
	}
	t.Cleanup(func() {
		if hits.Load() != 0 {
			t.Errorf("expected 0 HTTP hits, got %d", hits.Load())
		}
	})

	t.Run("unpriced unknown field still prices", func(t *testing.T) {
		t.Parallel()
		okCalc, _ := newAIDeploymentFixtureCalc(t, aiDeploymentEastUSFixture(), nil)
		st, _ := structpb.NewStruct(map[string]any{
			"location":      "eastus",
			"sku":           map[string]any{"name": "GlobalProvisionedManaged", "capacity": 10},
			"model":         map[string]any{"format": "OpenAI", "name": "gpt-4o", "version": unk},
			"raiPolicyName": unk,
		})
		resp, err := okCalc.EstimateCost(context.Background(), &finfocusv1.EstimateCostRequest{
			ResourceType: "azure:cognitive/deployment:Deployment",
			Attributes:   st,
		})
		if err != nil {
			t.Fatalf("EstimateCost() error = %v", err)
		}
		want := 10 * 1.0 * pluginsdk.HoursPerMonth
		if math.Abs(resp.GetCostMonthly()-want) > 1e-9 {
			t.Fatalf("cost = %v, want %v", resp.GetCostMonthly(), want)
		}
	})
}

func TestAIDeployment_RegionAndLocationDiffer_EveryCostRPCQueriesRegion(t *testing.T) {
	t.Parallel()

	const resourceType = "azure:cognitive/deployment:Deployment"
	attributes, err := structpb.NewStruct(map[string]any{
		"region":   "eastus",
		"location": "swedencentral",
		"sku":      map[string]any{"name": "ProvisionedManaged", "capacity": 10},
		"model":    map[string]any{"format": "OpenAI"},
	})
	if err != nil {
		t.Fatalf("NewStruct() error = %v", err)
	}
	resource := &finfocusv1.ResourceDescriptor{
		Provider: "azure", ResourceType: resourceType, Attributes: attributes,
	}

	for name, call := range map[string]func(*Calculator) error{
		"GetProjectedCost": func(calc *Calculator) error {
			_, callErr := calc.GetProjectedCost(
				context.Background(), &finfocusv1.GetProjectedCostRequest{Resource: resource})
			return callErr
		},
		"GetActualCost": func(calc *Calculator) error {
			_, callErr := calc.GetActualCost(
				context.Background(), &finfocusv1.GetActualCostRequest{Resource: resource})
			return callErr
		},
		"GetPricingSpec": func(calc *Calculator) error {
			_, callErr := calc.GetPricingSpec(
				context.Background(), &finfocusv1.GetPricingSpecRequest{Resource: resource})
			return callErr
		},
		"EstimateCost": func(calc *Calculator) error {
			_, callErr := calc.EstimateCost(
				context.Background(),
				&finfocusv1.EstimateCostRequest{ResourceType: resourceType, Attributes: attributes},
			)
			return callErr
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			filters := make(chan string, 8)
			calc, _ := newAIDeploymentFixtureCalc(t, aiDeploymentEastUSFixture(), func(filter string) {
				filters <- filter
			})
			if callErr := call(calc); callErr != nil {
				t.Fatalf("%s() error = %v", name, callErr)
			}
			close(filters)
			queried := 0
			for filter := range filters {
				queried++
				if !strings.Contains(filter, "armRegionName eq 'eastus'") {
					t.Errorf("filter = %q, want region eastus", filter)
				}
			}
			if queried == 0 {
				t.Error("no price query was sent")
			}
		})
	}
}

func TestMapDescriptorToQuery_AIDeployment_FiltersByServiceProductAndSkuName(t *testing.T) {
	t.Parallel()

	q, err := MapDescriptorToQuery(&finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: "cognitiveservices/Deployment",
		Sku:          "GlobalProvisionedManaged",
		Tags:         map[string]string{"sku.capacity": "50", "model.format": "OpenAI"},
	})
	if err != nil {
		t.Fatalf("MapDescriptorToQuery(regionless Global) error = %v", err)
	}
	if q.ArmRegionName != "" || q.ArmSkuName != "" ||
		q.ServiceName != "Foundry Models" ||
		q.ProductName != "Azure OpenAI" ||
		q.SkuName != "Provisioned Managed Global" {
		t.Fatalf("unexpected query = %+v", q)
	}

	qReg, err := MapDescriptorToQuery(&finfocusv1.ResourceDescriptor{
		Provider:     "azure-native",
		ResourceType: "azure-native:cognitiveservices:Deployment",
		Tags: map[string]string{
			"location":                "swedencentral",
			"sku.name":                "DataZoneProvisionedManaged",
			"sku.capacity":            "25",
			"properties.model.format": "DeepSeek",
		},
	})
	if err != nil {
		t.Fatalf("MapDescriptorToQuery(regional DataZone) error = %v", err)
	}
	if qReg.ArmRegionName != "swedencentral" || qReg.ArmSkuName != "" ||
		qReg.ServiceName != "Foundry Models" ||
		qReg.ProductName != "Azure Deepseek Models" ||
		qReg.SkuName != "Provisioned Managed Data Zone" {
		t.Fatalf("unexpected query = %+v", qReg)
	}
}

func TestGetActualCost_CosmosDB1PerHourFOCUS_UnchangedByAIDeployment(t *testing.T) {
	t.Parallel()

	cosmosItems := loadRetailFixture(t, cosmosTestFile).Items
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		resp := azureclient.PriceResponse{Items: cosmosItems, Count: len(cosmosItems)}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(server.Close)

	cached := newCalculatorTestCachedClient(t, server.URL)
	t.Cleanup(func() { cached.Close() })
	calc := NewCalculator(zerolog.Nop(), cached)
	calc.SetBillingAccountID("ba-cosmos-pin")

	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	for _, ru := range []string{"100", "400"} {
		t.Run("cosmos_"+ru+"_RUs", func(t *testing.T) {
			t.Parallel()
			resp, err := calc.GetActualCost(context.Background(), &finfocusv1.GetActualCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: "cosmosdb/Account",
					Region:       "eastus",
					Tags:         map[string]string{"ru_per_second": ru},
				},
				Start: timestamppb.New(start),
				End:   timestamppb.New(start.Add(24 * time.Hour)),
			})
			if err != nil {
				t.Fatalf("GetActualCost(cosmos %s) error = %v", ru, err)
			}
			rec := resp.GetResults()[0].GetFocusRecord()
			if rec == nil {
				t.Fatal("focus_record is nil")
			}
			if rec.GetPricingUnit() != focusUnitHours || rec.GetConsumedUnit() != focusUnitHours {
				t.Fatalf("cosmos FOCUS unit = %q/%q, want Hours", rec.GetPricingUnit(), rec.GetConsumedUnit())
			}
			if rec.GetPricingQuantity() != 24.0 || rec.GetListUnitPrice() != 0 {
				t.Fatalf("cosmos FOCUS qty=%v price=%v, want 24/0", rec.GetPricingQuantity(), rec.GetListUnitPrice())
			}
		})
	}
}
