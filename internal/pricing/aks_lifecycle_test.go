package pricing

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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

const (
	testAKSRegion       = "eastus"
	testAKSStandardRate = 0.1
	testAKSLTSRate      = 0.6
	testAKSFreeRate     = 0.05
	testAKSProductSlug  = "azure-kubernetes-service"
)

func aksTestRows(currency string, standardPrice, ltsPrice float64) []azureclient.PriceItem {
	return []azureclient.PriceItem{
		{
			ArmRegionName: testAKSRegion,
			ProductName:   "Azure Kubernetes Service",
			ServiceName:   "Azure Kubernetes Service",
			SkuName:       "Standard",
			MeterName:     aksStandardMeter,
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
			CurrencyCode:  currency,
			RetailPrice:   standardPrice,
			UnitPrice:     standardPrice,
		},
		{
			ArmRegionName: testAKSRegion,
			ProductName:   "Azure Kubernetes Service",
			ServiceName:   "Azure Kubernetes Service",
			SkuName:       "Standard",
			MeterName:     aksLTSMeter,
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
			CurrencyCode:  currency,
			RetailPrice:   ltsPrice,
			UnitPrice:     ltsPrice,
		},
		{
			ArmRegionName: testAKSRegion,
			ProductName:   "Azure Kubernetes Service",
			ServiceName:   "Azure Kubernetes Service",
			SkuName:       "FreeTierInfrastructureCost",
			MeterName:     aksFreeMeter,
			UnitOfMeasure: "1 Hour",
			Type:          "Consumption",
			CurrencyCode:  currency,
			RetailPrice:   testAKSFreeRate,
			UnitPrice:     testAKSFreeRate,
		},
	}
}

type aksQueryCounter struct {
	mu         sync.Mutex
	aksFilters []string
	vmFilters  []string
}

func (c *aksQueryCounter) aksCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.aksFilters)
}

func (c *aksQueryCounter) recordAKS(filter string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.aksFilters = append(c.aksFilters, filter)
}

func (c *aksQueryCounter) recordVM(filter string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.vmFilters = append(c.vmFilters, filter)
}

func newCountingAKSCalc(
	t *testing.T,
	aksItems, vmItems []azureclient.PriceItem,
	aksStatusCode int,
) (*Calculator, *aksQueryCounter) {
	t.Helper()

	counter := &aksQueryCounter{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filter := r.URL.Query().Get("$filter")
		var items []azureclient.PriceItem
		switch {
		case strings.Contains(filter, "Azure Kubernetes Service"):
			counter.recordAKS(filter)
			if aksStatusCode != 0 && aksStatusCode != http.StatusOK {
				http.Error(w, "upstream failure", aksStatusCode)
				return
			}
			items = aksItems
		case strings.Contains(filter, "Virtual Machines"):
			counter.recordVM(filter)
			items = filterVMItemsBySKU(vmItems, filter)
		default:
			t.Errorf("unexpected price filter %s", filter)
		}
		resp := azureclient.PriceResponse{Items: items, Count: len(items)}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	cached := newCalculatorTestCachedClient(t, server.URL)
	t.Cleanup(func() { cached.Close() })
	return NewCalculator(zerolog.Nop(), cached), counter
}

func assertPhaseMonthlyCost(
	t *testing.T,
	name string,
	window *finfocusv1.SupportPhaseWindow,
	want *float64,
) {
	t.Helper()
	//nolint:protogetter // optional double presence cannot be distinguished via GetMonthlyCost.
	assertFloatPtr(t, name, window.MonthlyCost, want)
}

func assertAKSSupportLifecycle(
	t *testing.T,
	lifecycle *finfocusv1.SupportLifecycle,
	wantVersion string,
	wantStandard float64,
	wantExtended *float64,
) {
	t.Helper()

	if lifecycle == nil {
		t.Fatal("support_lifecycle = nil, want populated")
	}
	if err := plugintesting.ValidateSupportLifecycle(lifecycle); err != nil {
		t.Fatalf("ValidateSupportLifecycle() = %v", err)
	}
	if err := plugintesting.ValidateSupportLifecycleForResponse(lifecycle, false); err != nil {
		t.Fatalf("ValidateSupportLifecycleForResponse() = %v", err)
	}
	if warnings := pluginsdk.CheckSupportLifecycleConsistency(lifecycle, time.Now().UTC()); len(warnings) != 0 {
		t.Fatalf("CheckSupportLifecycleConsistency() = %v, want empty", warnings)
	}
	if lifecycle.GetProduct() != testAKSProductSlug {
		t.Fatalf("product = %q, want %q", lifecycle.GetProduct(), testAKSProductSlug)
	}
	if lifecycle.GetVersion() != wantVersion {
		t.Fatalf("version = %q, want %q", lifecycle.GetVersion(), wantVersion)
	}
	if lifecycle.GetCurrentPhase() != finfocusv1.SupportPhase_SUPPORT_PHASE_UNSPECIFIED {
		t.Fatalf("current_phase = %s, want UNSPECIFIED", lifecycle.GetCurrentPhase())
	}
	if lifecycle.GetAsOf() != nil {
		t.Fatalf("as_of = %v, want nil", lifecycle.GetAsOf())
	}
	phases := lifecycle.GetPhases()
	if len(phases) != 2 {
		t.Fatalf("len(phases) = %d, want 2", len(phases))
	}

	std := phases[0]
	if std.GetPhase() != finfocusv1.SupportPhase_SUPPORT_PHASE_STANDARD {
		t.Fatalf("phases[0].phase = %s, want STANDARD", std.GetPhase())
	}
	if std.GetStart() != nil || std.GetEnd() != nil {
		t.Fatalf("phases[0] dates = (%v, %v), want (nil, nil)", std.GetStart(), std.GetEnd())
	}
	assertPhaseMonthlyCost(t, "phases[0].monthly_cost", std, floatPtr(wantStandard))

	ext := phases[1]
	if ext.GetPhase() != finfocusv1.SupportPhase_SUPPORT_PHASE_EXTENDED {
		t.Fatalf("phases[1].phase = %s, want EXTENDED", ext.GetPhase())
	}
	if ext.GetStart() != nil || ext.GetEnd() != nil {
		t.Fatalf("phases[1] dates = (%v, %v), want (nil, nil)", ext.GetStart(), ext.GetEnd())
	}
	assertPhaseMonthlyCost(t, "phases[1].monthly_cost", ext, wantExtended)
}

func TestAKSSupportLifecycle_TiersWithVersion_ReportsStandardAndExtendedWindows(t *testing.T) {
	t.Parallel()

	stdMonthly := testAKSStandardRate * pluginsdk.HoursPerMonth
	ltsMonthly := testAKSLTSRate * pluginsdk.HoursPerMonth
	rows := aksTestRows("USD", testAKSStandardRate, testAKSLTSRate)

	tests := []struct {
		name           string
		sku            string
		tags           map[string]string
		attrs          map[string]any
		version        string
		wantCost       float64
		wantUnit       float64
		wantExtended   float64
		wantNilExpires bool
	}{
		{
			name:           "free declared",
			sku:            "Free",
			tags:           map[string]string{"kubernetesVersion": "1.30"},
			attrs:          map[string]any{"location": testAKSRegion, "sku": "Free", "kubernetesVersion": "1.30"},
			version:        "1.30",
			wantCost:       0,
			wantUnit:       0,
			wantExtended:   ltsMonthly,
			wantNilExpires: true,
		},
		{
			name:           "free defaulted",
			tags:           map[string]string{"kubernetesVersion": "1.30.2"},
			attrs:          map[string]any{"location": testAKSRegion, "kubernetesVersion": "1.30.2"},
			version:        "1.30.2",
			wantCost:       0,
			wantUnit:       0,
			wantExtended:   ltsMonthly,
			wantNilExpires: true,
		},
		{
			name:         "standard",
			sku:          "Standard",
			tags:         map[string]string{"kubernetesVersion": "1.30"},
			attrs:        map[string]any{"location": testAKSRegion, "sku": "Standard", "kubernetesVersion": "1.30"},
			version:      "1.30",
			wantCost:     stdMonthly,
			wantUnit:     testAKSStandardRate,
			wantExtended: ltsMonthly,
		},
		{
			name:         "premium",
			sku:          "Premium",
			tags:         map[string]string{"kubernetesVersion": "1.29.8"},
			attrs:        map[string]any{"location": testAKSRegion, "sku": "Premium", "kubernetesVersion": "1.29.8"},
			version:      "1.29.8",
			wantCost:     ltsMonthly,
			wantUnit:     testAKSLTSRate,
			wantExtended: ltsMonthly,
		},
		{
			name: "standard with support lts",
			sku:  "Standard",
			tags: map[string]string{"support": "lts", "kubernetesVersion": "1.29"},
			attrs: map[string]any{
				"location":          testAKSRegion,
				"sku":               "Standard",
				"support":           "lts",
				"kubernetesVersion": "1.29",
			},
			version:      "1.29",
			wantCost:     ltsMonthly,
			wantUnit:     testAKSLTSRate,
			wantExtended: ltsMonthly,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			projCalc, _ := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			projResp, err := projCalc.GetProjectedCost(context.Background(), aksRequest(aksPulumiType, tt.sku, tt.tags))
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			assertAKSQuote(t, projResp, tt.wantUnit, map[string]float64{aksComponentControl: tt.wantCost})
			assertAKSSupportLifecycle(
				t,
				projResp.GetSupportLifecycle(),
				tt.version,
				tt.wantCost,
				floatPtr(tt.wantExtended),
			)
			if tt.wantNilExpires && projResp.GetExpiresAt() != nil {
				t.Fatalf(
					"Free tier expires_at = %v, want nil (advisory page must not set expires_at)",
					projResp.GetExpiresAt(),
				)
			}
			if !tt.wantNilExpires && projResp.GetExpiresAt() == nil {
				t.Fatal("non-Free tier expires_at = nil, want non-nil")
			}

			// Compare against the unversioned quote to confirm billing fields are identical.
			unversionedTags := map[string]string{}
			for k, v := range tt.tags {
				if k != "kubernetesVersion" {
					unversionedTags[k] = v
				}
			}
			baseCalc, _ := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			baseResp, err := baseCalc.GetProjectedCost(
				context.Background(),
				aksRequest(aksPulumiType, tt.sku, unversionedTags),
			)
			if err != nil {
				t.Fatalf("unversioned GetProjectedCost() error = %v", err)
			}
			if projResp.GetBillingDetail() != baseResp.GetBillingDetail() {
				t.Fatalf(
					"billing_detail changed:\ngot:  %q\nwant: %q",
					projResp.GetBillingDetail(),
					baseResp.GetBillingDetail(),
				)
			}

			estCalc, _ := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			estResp, err := estCalc.EstimateCost(
				context.Background(),
				newEstimateCostRequest(t, aksPulumiType, tt.attrs),
			)
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if err := pluginsdk.ValidateEstimateCostResponse(estResp); err != nil {
				t.Fatalf("ValidateEstimateCostResponse() = %v", err)
			}
			if math.Abs(estResp.GetCostMonthly()-tt.wantCost) > 1e-9 {
				t.Fatalf("EstimateCost() cost_monthly = %v, want %v", estResp.GetCostMonthly(), tt.wantCost)
			}
			assertAKSSupportLifecycle(
				t,
				estResp.GetSupportLifecycle(),
				tt.version,
				tt.wantCost,
				floatPtr(tt.wantExtended),
			)
		})
	}
}

func TestAKSSupportLifecycle_NodePools_IncludedInBothWindows(t *testing.T) {
	t.Parallel()

	aksRows := aksTestRows("USD", testAKSStandardRate, testAKSLTSRate)
	vmRows := d2sv5EastUSRows()
	spotNodeMonthly := testVMSpotBaseHourly * pluginsdk.HoursPerMonth
	winNodeMonthly := testVMWindowsHourly * pluginsdk.HoursPerMonth
	baseNodeMonthly := testVMBaseHourly * pluginsdk.HoursPerMonth
	stdControl := testAKSStandardRate * pluginsdk.HoursPerMonth
	ltsControl := testAKSLTSRate * pluginsdk.HoursPerMonth

	inlinePoolsTotal := spotNodeMonthly*2 + winNodeMonthly*1
	tagPoolsTotal := baseNodeMonthly * 2

	inlinePoolsAttr := []any{
		map[string]any{
			"name":             "spotpool",
			"vmSize":           testVMSKU,
			"count":            2,
			"scaleSetPriority": "Spot",
		},
		map[string]any{
			"name":   "winpool",
			"vmSize": testVMSKU,
			"count":  1,
			"osType": "Windows",
		},
	}

	tests := []struct {
		name         string
		resourceType string
		sku          string
		tags         map[string]string
		attrs        map[string]any
		wantStandard float64
		wantExtended float64
	}{
		{
			name:         "free declared with spot and windows inline pools",
			resourceType: aksNativeType,
			attrs: map[string]any{
				"location":          testAKSRegion,
				"sku":               map[string]any{"name": "Base", "tier": "Free"},
				"kubernetesVersion": "1.30",
				"agentPoolProfiles": inlinePoolsAttr,
			},
			wantStandard: inlinePoolsTotal,
			wantExtended: ltsControl + inlinePoolsTotal,
		},
		{
			name:         "free defaulted with spot and windows inline pools",
			resourceType: aksNativeType,
			attrs: map[string]any{
				"location":          testAKSRegion,
				"kubernetesVersion": "1.30",
				"agentPoolProfiles": inlinePoolsAttr,
			},
			wantStandard: inlinePoolsTotal,
			wantExtended: ltsControl + inlinePoolsTotal,
		},
		{
			name:         "standard with spot and windows inline pools",
			resourceType: aksNativeType,
			attrs: map[string]any{
				"location":          testAKSRegion,
				"sku":               map[string]any{"name": "Base", "tier": "Standard"},
				"kubernetesVersion": "1.30",
				"agentPoolProfiles": inlinePoolsAttr,
			},
			wantStandard: stdControl + inlinePoolsTotal,
			wantExtended: ltsControl + inlinePoolsTotal,
		},
		{
			name:         "standard with node_pool_N override tags",
			resourceType: aksPulumiType,
			sku:          "Standard",
			tags: map[string]string{
				"kubernetesVersion": "1.30",
				"node_pool_1_sku":   testVMSKU,
				"node_pool_1_count": "2",
			},
			attrs: map[string]any{
				"location":          testAKSRegion,
				"sku":               "Standard",
				"kubernetesVersion": "1.30",
				"node_pool_1_sku":   testVMSKU,
				"node_pool_1_count": 2,
			},
			wantStandard: stdControl + tagPoolsTotal,
			wantExtended: ltsControl + tagPoolsTotal,
		},
		{
			name:         "premium with spot and windows inline pools",
			resourceType: aksNativeType,
			attrs: map[string]any{
				"location":          testAKSRegion,
				"sku":               map[string]any{"name": "Base", "tier": "Premium"},
				"kubernetesVersion": "1.30",
				"agentPoolProfiles": inlinePoolsAttr,
			},
			wantStandard: ltsControl + inlinePoolsTotal,
			wantExtended: ltsControl + inlinePoolsTotal,
		},
		{
			name:         "standard support=lts with node pools",
			resourceType: aksPulumiType,
			sku:          "Standard",
			tags: map[string]string{
				"support":           "lts",
				"kubernetesVersion": "1.30",
				"node_pool_1_sku":   testVMSKU,
				"node_pool_1_count": "2",
			},
			attrs: map[string]any{
				"location":          testAKSRegion,
				"sku":               "Standard",
				"support":           "lts",
				"kubernetesVersion": "1.30",
				"node_pool_1_sku":   testVMSKU,
				"node_pool_1_count": 2,
			},
			wantStandard: ltsControl + tagPoolsTotal,
			wantExtended: ltsControl + tagPoolsTotal,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			projDesc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: tt.resourceType,
				Region:       testAKSRegion,
				Sku:          tt.sku,
				Tags:         tt.tags,
			}
			if tt.tags == nil {
				projDesc.Attributes = mustAttributes(t, tt.attrs)
			}

			projCalc, _ := newCountingAKSCalc(t, aksRows, vmRows, http.StatusOK)
			projResp, err := projCalc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: projDesc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if err := pluginsdk.ValidateGetProjectedCostResponse(projResp); err != nil {
				t.Fatalf("ValidateGetProjectedCostResponse() = %v", err)
			}
			if math.Abs(projResp.GetCostPerMonth()-tt.wantStandard) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", projResp.GetCostPerMonth(), tt.wantStandard)
			}
			assertAKSSupportLifecycle(
				t,
				projResp.GetSupportLifecycle(),
				"1.30",
				tt.wantStandard,
				floatPtr(tt.wantExtended),
			)

			estCalc, _ := newCountingAKSCalc(t, aksRows, vmRows, http.StatusOK)
			estResp, err := estCalc.EstimateCost(
				context.Background(),
				newEstimateCostRequest(t, tt.resourceType, tt.attrs),
			)
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if err := pluginsdk.ValidateEstimateCostResponse(estResp); err != nil {
				t.Fatalf("ValidateEstimateCostResponse() = %v", err)
			}
			if math.Abs(estResp.GetCostMonthly()-tt.wantStandard) > 1e-9 {
				t.Fatalf("cost_monthly = %v, want %v", estResp.GetCostMonthly(), tt.wantStandard)
			}
			assertAKSSupportLifecycle(
				t,
				estResp.GetSupportLifecycle(),
				"1.30",
				tt.wantStandard,
				floatPtr(tt.wantExtended),
			)
		})
	}
}

func TestAKSSupportLifecycle_NoVersionUnknownOrOverlong_LeavesLifecycleUnset(t *testing.T) {
	t.Parallel()

	rows := aksTestRows("USD", testAKSStandardRate, testAKSLTSRate)
	overlong := strings.Repeat("1", 129)
	exactMax := strings.Repeat("1", 128)

	unsetTests := []struct {
		name      string
		sku       string
		tags      map[string]string
		attrs     map[string]any
		estAttrs  map[string]any
		wantQuery int
	}{
		{
			name:      "free no version",
			sku:       "Free",
			estAttrs:  map[string]any{"location": testAKSRegion, "sku": "Free"},
			wantQuery: 0,
		},
		{
			name:      "defaulted free no version",
			estAttrs:  map[string]any{"location": testAKSRegion},
			wantQuery: 0,
		},
		{
			name:      "standard no version",
			sku:       "Standard",
			estAttrs:  map[string]any{"location": testAKSRegion, "sku": "Standard"},
			wantQuery: 1,
		},
		{
			name:      "premium no version",
			sku:       "Premium",
			estAttrs:  map[string]any{"location": testAKSRegion, "sku": "Premium"},
			wantQuery: 1,
		},
		{
			name:      "standard support=lts no version",
			sku:       "Standard",
			tags:      map[string]string{"support": "lts"},
			estAttrs:  map[string]any{"location": testAKSRegion, "sku": "Standard", "support": "lts"},
			wantQuery: 1,
		},
		{
			name: "free unknown placeholder in tag",
			sku:  "Free",
			tags: map[string]string{"kubernetesVersion": pulumiUnknownValue},
			estAttrs: map[string]any{
				"location":          testAKSRegion,
				"sku":               "Free",
				"kubernetesVersion": pulumiUnknownValue,
			},
			wantQuery: 0,
		},
		{
			name:  "free unknown placeholder in attributes",
			sku:   "Free",
			attrs: map[string]any{"kubernetesVersion": pulumiUnknownValue},
			estAttrs: map[string]any{
				"location":          testAKSRegion,
				"sku":               "Free",
				"kubernetesVersion": pulumiUnknownValue,
			},
			wantQuery: 0,
		},
		{
			name: "standard unknown placeholder in tag",
			sku:  "Standard",
			tags: map[string]string{"kubernetesVersion": pulumiUnknownValue},
			estAttrs: map[string]any{
				"location":          testAKSRegion,
				"sku":               "Standard",
				"kubernetesVersion": pulumiUnknownValue,
			},
			wantQuery: 1,
		},
		{
			name:      "free overlong version 129 bytes",
			sku:       "Free",
			tags:      map[string]string{"kubernetesVersion": overlong},
			estAttrs:  map[string]any{"location": testAKSRegion, "sku": "Free", "kubernetesVersion": overlong},
			wantQuery: 0,
		},
		{
			name:      "standard overlong version 129 bytes",
			sku:       "Standard",
			tags:      map[string]string{"kubernetesVersion": overlong},
			estAttrs:  map[string]any{"location": testAKSRegion, "sku": "Standard", "kubernetesVersion": overlong},
			wantQuery: 1,
		},
	}

	for _, tt := range unsetTests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksPulumiType,
				Region:       testAKSRegion,
				Sku:          tt.sku,
				Tags:         tt.tags,
			}
			if tt.attrs != nil {
				desc.Attributes = mustAttributes(t, tt.attrs)
			}

			projCalc, projCount := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			projResp, err := projCalc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: desc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if err := pluginsdk.ValidateGetProjectedCostResponse(projResp); err != nil {
				t.Fatalf("ValidateGetProjectedCostResponse() = %v", err)
			}
			if projResp.GetSupportLifecycle() != nil {
				t.Fatalf("GetProjectedCost() support_lifecycle = %v, want nil", projResp.GetSupportLifecycle())
			}
			if got := projCount.aksCount(); got != tt.wantQuery {
				t.Fatalf("projected AKS queries = %d, want %d", got, tt.wantQuery)
			}

			estCalc, estCount := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			estResp, err := estCalc.EstimateCost(
				context.Background(),
				newEstimateCostRequest(t, aksPulumiType, tt.estAttrs),
			)
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if err := pluginsdk.ValidateEstimateCostResponse(estResp); err != nil {
				t.Fatalf("ValidateEstimateCostResponse() = %v", err)
			}
			if estResp.GetSupportLifecycle() != nil {
				t.Fatalf("EstimateCost() support_lifecycle = %v, want nil", estResp.GetSupportLifecycle())
			}
			if got := estCount.aksCount(); got != tt.wantQuery {
				t.Fatalf("estimate AKS queries = %d, want %d", got, tt.wantQuery)
			}
		})
	}

	t.Run("exact 128 byte version is accepted", func(t *testing.T) {
		t.Parallel()

		stdMonthly := testAKSStandardRate * pluginsdk.HoursPerMonth
		ltsMonthly := testAKSLTSRate * pluginsdk.HoursPerMonth

		projCalc, _ := newCountingAKSCalc(t, rows, nil, http.StatusOK)
		projResp, err := projCalc.GetProjectedCost(
			context.Background(),
			aksRequest(aksPulumiType, "Standard", map[string]string{"kubernetesVersion": exactMax}),
		)
		if err != nil {
			t.Fatalf("GetProjectedCost() error = %v", err)
		}
		assertAKSSupportLifecycle(t, projResp.GetSupportLifecycle(), exactMax, stdMonthly, floatPtr(ltsMonthly))

		estCalc, _ := newCountingAKSCalc(t, rows, nil, http.StatusOK)
		estResp, err := estCalc.EstimateCost(context.Background(), newEstimateCostRequest(
			t,
			aksPulumiType,
			map[string]any{"location": testAKSRegion, "sku": "Standard", "kubernetesVersion": exactMax},
		))
		if err != nil {
			t.Fatalf("EstimateCost() error = %v", err)
		}
		assertAKSSupportLifecycle(t, estResp.GetSupportLifecycle(), exactMax, stdMonthly, floatPtr(ltsMonthly))
	})
}

func TestAKSSupportLifecycle_AdvisoryFailures_KeepsWindowWithUnsetExtendedCost(t *testing.T) {
	t.Parallel()

	baseRows := aksTestRows("USD", testAKSStandardRate, testAKSLTSRate)
	stdMonthly := testAKSStandardRate * pluginsdk.HoursPerMonth

	withModifiedLTS := func(fn func(item *azureclient.PriceItem)) []azureclient.PriceItem {
		out := append([]azureclient.PriceItem(nil), baseRows...)
		for i := range out {
			if out[i].MeterName == aksLTSMeter {
				fn(&out[i])
			}
		}
		return out
	}

	closedLTS := withModifiedLTS(func(item *azureclient.PriceItem) {
		item.EffectiveEndDate = "2020-01-01T00:00:00Z"
	})
	zeroLTS := withModifiedLTS(func(item *azureclient.PriceItem) {
		item.RetailPrice = 0
		item.UnitPrice = 0
	})
	negativeLTS := withModifiedLTS(func(item *azureclient.PriceItem) {
		item.RetailPrice = -0.1
		item.UnitPrice = -0.1
	})
	eurLTS := withModifiedLTS(func(item *azureclient.PriceItem) {
		item.CurrencyCode = "EUR"
	})
	extraLTS := baseRows[1]
	extraLTS.RetailPrice = testAKSLTSRate + 0.1
	ambiguousPriceLTS := append(append([]azureclient.PriceItem(nil), baseRows...), extraLTS)

	extraCurrencyLTS := baseRows[1]
	extraCurrencyLTS.CurrencyCode = "EUR"
	ambiguousCurrencyLTS := append(append([]azureclient.PriceItem(nil), baseRows...), extraCurrencyLTS)

	missingLTS := withoutMeterName(baseRows, aksLTSMeter)

	tests := []struct {
		name       string
		sku        string
		rows       []azureclient.PriceItem
		statusCode int
		wantCost   float64
	}{
		{
			name:       "free upstream 500 error",
			sku:        "Free",
			statusCode: http.StatusInternalServerError,
			wantCost:   0,
		},
		{
			name:       "free empty page",
			sku:        "Free",
			rows:       []azureclient.PriceItem{},
			statusCode: http.StatusOK,
			wantCost:   0,
		},
		{
			name:       "free missing LTS row",
			sku:        "Free",
			rows:       missingLTS,
			statusCode: http.StatusOK,
			wantCost:   0,
		},
		{
			name:       "free closed LTS row",
			sku:        "Free",
			rows:       closedLTS,
			statusCode: http.StatusOK,
			wantCost:   0,
		},
		{
			name:       "free ambiguous LTS price",
			sku:        "Free",
			rows:       ambiguousPriceLTS,
			statusCode: http.StatusOK,
			wantCost:   0,
		},
		{
			name:       "free ambiguous LTS currency",
			sku:        "Free",
			rows:       ambiguousCurrencyLTS,
			statusCode: http.StatusOK,
			wantCost:   0,
		},
		{
			name:       "free zero LTS price",
			sku:        "Free",
			rows:       zeroLTS,
			statusCode: http.StatusOK,
			wantCost:   0,
		},
		{
			name:       "free negative LTS price",
			sku:        "Free",
			rows:       negativeLTS,
			statusCode: http.StatusOK,
			wantCost:   0,
		},
		{
			name:       "free different currency LTS row",
			sku:        "Free",
			rows:       eurLTS,
			statusCode: http.StatusOK,
			wantCost:   0,
		},
		{
			name:       "standard missing LTS row",
			sku:        "Standard",
			rows:       missingLTS,
			statusCode: http.StatusOK,
			wantCost:   stdMonthly,
		},
		{
			name:       "standard closed LTS row",
			sku:        "Standard",
			rows:       closedLTS,
			statusCode: http.StatusOK,
			wantCost:   stdMonthly,
		},
		{
			name:       "standard ambiguous LTS price",
			sku:        "Standard",
			rows:       ambiguousPriceLTS,
			statusCode: http.StatusOK,
			wantCost:   stdMonthly,
		},
		{
			name:       "standard ambiguous LTS currency",
			sku:        "Standard",
			rows:       ambiguousCurrencyLTS,
			statusCode: http.StatusOK,
			wantCost:   stdMonthly,
		},
		{
			name:       "standard zero LTS price",
			sku:        "Standard",
			rows:       zeroLTS,
			statusCode: http.StatusOK,
			wantCost:   stdMonthly,
		},
		{
			name:       "standard negative LTS price",
			sku:        "Standard",
			rows:       negativeLTS,
			statusCode: http.StatusOK,
			wantCost:   stdMonthly,
		},
		{
			name:       "standard different currency LTS row",
			sku:        "Standard",
			rows:       eurLTS,
			statusCode: http.StatusOK,
			wantCost:   stdMonthly,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			projCalc, _ := newCountingAKSCalc(t, tt.rows, nil, tt.statusCode)
			projResp, err := projCalc.GetProjectedCost(
				context.Background(),
				aksRequest(aksPulumiType, tt.sku, map[string]string{"kubernetesVersion": "1.30"}),
			)
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if err := pluginsdk.ValidateGetProjectedCostResponse(projResp); err != nil {
				t.Fatalf("ValidateGetProjectedCostResponse() = %v", err)
			}
			if math.Abs(projResp.GetCostPerMonth()-tt.wantCost) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", projResp.GetCostPerMonth(), tt.wantCost)
			}
			assertAKSSupportLifecycle(t, projResp.GetSupportLifecycle(), "1.30", tt.wantCost, nil)

			estCalc, _ := newCountingAKSCalc(t, tt.rows, nil, tt.statusCode)
			estResp, err := estCalc.EstimateCost(context.Background(), newEstimateCostRequest(
				t,
				aksPulumiType,
				map[string]any{"location": testAKSRegion, "sku": tt.sku, "kubernetesVersion": "1.30"},
			))
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if err := pluginsdk.ValidateEstimateCostResponse(estResp); err != nil {
				t.Fatalf("ValidateEstimateCostResponse() = %v", err)
			}
			if math.Abs(estResp.GetCostMonthly()-tt.wantCost) > 1e-9 {
				t.Fatalf("cost_monthly = %v, want %v", estResp.GetCostMonthly(), tt.wantCost)
			}
			assertAKSSupportLifecycle(t, estResp.GetSupportLifecycle(), "1.30", tt.wantCost, nil)
		})
	}
}

func TestAKSSupportLifecycle_Currency_MatchesClusterCurrency(t *testing.T) {
	t.Parallel()

	eurStd := 0.09
	eurLTS := 0.54
	eurRows := aksTestRows("EUR", eurStd, eurLTS)

	tests := []struct {
		name         string
		sku          string
		rows         []azureclient.PriceItem
		wantStandard float64
		wantExtended *float64
	}{
		{
			name:         "free EUR",
			sku:          "Free",
			rows:         eurRows,
			wantStandard: 0,
			wantExtended: floatPtr(eurLTS * pluginsdk.HoursPerMonth),
		},
		{
			name:         "standard EUR",
			sku:          "Standard",
			rows:         eurRows,
			wantStandard: eurStd * pluginsdk.HoursPerMonth,
			wantExtended: floatPtr(eurLTS * pluginsdk.HoursPerMonth),
		},
		{
			name:         "premium EUR",
			sku:          "Premium",
			rows:         eurRows,
			wantStandard: eurLTS * pluginsdk.HoursPerMonth,
			wantExtended: floatPtr(eurLTS * pluginsdk.HoursPerMonth),
		},
		{
			name:         "free EUR with USD LTS row leaves extended unset",
			sku:          "Free",
			rows:         aksTestRows("USD", testAKSStandardRate, testAKSLTSRate),
			wantStandard: 0,
			wantExtended: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			projCalc, _ := newCountingAKSCalc(t, tt.rows, nil, http.StatusOK)
			projResp, err := projCalc.GetProjectedCost(
				context.Background(),
				aksRequest(aksPulumiType, tt.sku, map[string]string{
					"currency":          "EUR",
					"kubernetesVersion": "1.30",
				}),
			)
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if projResp.GetCurrency() != "EUR" {
				t.Fatalf("currency = %q, want EUR", projResp.GetCurrency())
			}
			assertAKSSupportLifecycle(t, projResp.GetSupportLifecycle(), "1.30", tt.wantStandard, tt.wantExtended)

			estCalc, _ := newCountingAKSCalc(t, tt.rows, nil, http.StatusOK)
			estResp, err := estCalc.EstimateCost(context.Background(), newEstimateCostRequest(
				t,
				aksPulumiType,
				map[string]any{
					"location":          testAKSRegion,
					"sku":               tt.sku,
					"currencyCode":      "EUR",
					"kubernetesVersion": "1.30",
				},
			))
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if estResp.GetCurrency() != "EUR" {
				t.Fatalf("currency = %q, want EUR", estResp.GetCurrency())
			}
			assertAKSSupportLifecycle(t, estResp.GetSupportLifecycle(), "1.30", tt.wantStandard, tt.wantExtended)
		})
	}
}

func TestAKSSupportLifecycle_QueryCountsPerTier_MatchesExpectedLookups(t *testing.T) {
	t.Parallel()

	rows := aksTestRows("USD", testAKSStandardRate, testAKSLTSRate)

	tests := []struct {
		name       string
		sku        string
		support    string
		version    string
		wantCounts int
	}{
		{name: "free declared no version", sku: "Free", wantCounts: 0},
		{name: "free declared with version", sku: "Free", version: "1.30", wantCounts: 1},
		{name: "free defaulted no version", wantCounts: 0},
		{name: "free defaulted with version", version: "1.30", wantCounts: 1},
		{name: "standard no version", sku: "Standard", wantCounts: 1},
		{name: "standard with version", sku: "Standard", version: "1.30", wantCounts: 1},
		{name: "premium no version", sku: "Premium", wantCounts: 1},
		{name: "premium with version", sku: "Premium", version: "1.30", wantCounts: 1},
		{name: "standard lts no version", sku: "Standard", support: "lts", wantCounts: 1},
		{name: "standard lts with version", sku: "Standard", support: "lts", version: "1.30", wantCounts: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tags := map[string]string{}
			attrs := map[string]any{"location": testAKSRegion}
			if tt.sku != "" {
				attrs["sku"] = tt.sku
			}
			if tt.support != "" {
				tags["support"] = tt.support
				attrs["support"] = tt.support
			}
			if tt.version != "" {
				tags["kubernetesVersion"] = tt.version
				attrs["kubernetesVersion"] = tt.version
			}

			projCalc, projCount := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			if _, err := projCalc.GetProjectedCost(
				context.Background(),
				aksRequest(aksPulumiType, tt.sku, tags),
			); err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if got := projCount.aksCount(); got != tt.wantCounts {
				t.Fatalf("GetProjectedCost() AKS queries = %d, want %d", got, tt.wantCounts)
			}

			estCalc, estCount := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			if _, err := estCalc.EstimateCost(
				context.Background(),
				newEstimateCostRequest(t, aksPulumiType, attrs),
			); err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if got := estCount.aksCount(); got != tt.wantCounts {
				t.Fatalf("EstimateCost() AKS queries = %d, want %d", got, tt.wantCounts)
			}
		})
	}
}

func TestAKSSupportLifecycle_OtherRPCsAndDryRun_DoNotQueryFreeOrAttachLifecycle(t *testing.T) {
	t.Parallel()

	rows := aksTestRows("USD", testAKSStandardRate, testAKSLTSRate)

	freeDescriptors := []struct {
		name string
		desc *finfocusv1.ResourceDescriptor
	}{
		{
			name: "declared free tags",
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksPulumiType,
				Region:       testAKSRegion,
				Sku:          "Free",
				Tags:         map[string]string{"kubernetesVersion": "1.30"},
			},
		},
		{
			name: "defaulted free attributes",
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksNativeType,
				Region:       testAKSRegion,
				Attributes:   mustAttributes(t, map[string]any{"kubernetesVersion": "1.30"}),
			},
		},
	}

	for _, tt := range freeDescriptors {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// GetProjectedCost dry run must leave support_lifecycle unset and make 0 AKS queries on Free.
			dryProjCalc, dryProjCount := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			dryProjResp, err := dryProjCalc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: tt.desc,
				DryRun:   true,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost(DryRun=true) error = %v", err)
			}
			if err := pluginsdk.ValidateGetProjectedCostResponse(dryProjResp); err != nil {
				t.Fatalf("ValidateGetProjectedCostResponse() = %v", err)
			}
			if err := plugintesting.ValidateSupportLifecycleForResponse(
				dryProjResp.GetSupportLifecycle(),
				true,
			); err != nil {
				t.Fatalf("ValidateSupportLifecycleForResponse() = %v", err)
			}
			if dryProjResp.GetSupportLifecycle() != nil {
				t.Fatalf(
					"GetProjectedCost(DryRun=true) support_lifecycle = %v, want nil",
					dryProjResp.GetSupportLifecycle(),
				)
			}
			if got := dryProjCount.aksCount(); got != 0 {
				t.Fatalf("GetProjectedCost(DryRun=true) AKS queries = %d, want 0", got)
			}

			// GetActualCost with resource must make 0 AKS queries on Free.
			actualCalc, actualCount := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			actualResp, err := actualCalc.GetActualCost(context.Background(), &finfocusv1.GetActualCostRequest{
				ResourceId: "aks-1",
				Resource:   tt.desc,
			})
			if err != nil {
				t.Fatalf("GetActualCost() error = %v", err)
			}
			if len(actualResp.GetResults()) != 1 || actualResp.GetResults()[0].GetCost() != 0 {
				t.Fatalf("GetActualCost() = %v, want 1 zero-cost result", actualResp.GetResults())
			}
			if got := actualCount.aksCount(); got != 0 {
				t.Fatalf("GetActualCost() AKS queries = %d, want 0", got)
			}

			// GetPricingSpec must make 0 AKS queries on Free.
			specCalc, specCount := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			specResp, err := specCalc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
				Resource: tt.desc,
			})
			if err != nil {
				t.Fatalf("GetPricingSpec() error = %v", err)
			}
			if specResp.GetSpec().GetRatePerUnit() != 0 {
				t.Fatalf("GetPricingSpec() rate = %v, want 0", specResp.GetSpec().GetRatePerUnit())
			}
			if got := specCount.aksCount(); got != 0 {
				t.Fatalf("GetPricingSpec() AKS queries = %d, want 0", got)
			}

			// Supports must make 0 AKS queries.
			supCalc, supCount := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			supResp, err := supCalc.Supports(context.Background(), &finfocusv1.SupportsRequest{Resource: tt.desc})
			if err != nil || !supResp.GetSupported() {
				t.Fatalf("Supports() = (%v, %v), want supported", supResp, err)
			}
			if got := supCount.aksCount(); got != 0 {
				t.Fatalf("Supports() AKS queries = %d, want 0", got)
			}

			// DryRun RPC must make 0 AKS queries.
			drCalc, drCount := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			drResp, err := drCalc.DryRun(context.Background(), &finfocusv1.DryRunRequest{Resource: tt.desc})
			if err != nil {
				t.Fatalf("DryRun() error = %v", err)
			}
			assertSupportedDryRun(t, drResp)
			if got := drCount.aksCount(); got != 0 {
				t.Fatalf("DryRun() AKS queries = %d, want 0", got)
			}
		})
	}

	t.Run("dry run projected cost on Standard and Premium leaves support_lifecycle unset", func(t *testing.T) {
		t.Parallel()

		for _, sku := range []string{"Standard", "Premium"} {
			calc, _ := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: aksPulumiType,
					Region:       testAKSRegion,
					Sku:          sku,
					Tags:         map[string]string{"kubernetesVersion": "1.30"},
				},
				DryRun: true,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost(DryRun=true, %s) error = %v", sku, err)
			}
			if resp.GetSupportLifecycle() != nil {
				t.Fatalf("DryRun %s support_lifecycle = %v, want nil", sku, resp.GetSupportLifecycle())
			}
		}
	})
}

func TestAKSSupportLifecycle_ProviderInputsAndNonAKS_MatchesScope(t *testing.T) {
	t.Parallel()

	rows := aksTestRows("USD", testAKSStandardRate, testAKSLTSRate)
	stdMonthly := testAKSStandardRate * pluginsdk.HoursPerMonth
	ltsMonthly := testAKSLTSRate * pluginsdk.HoursPerMonth

	tfResource := terraformResource{
		Address: "azurerm_kubernetes_cluster.aks",
		Type:    "azurerm_kubernetes_cluster",
		Values: map[string]any{
			"location":           testAKSRegion,
			"sku_tier":           "Standard",
			"kubernetes_version": "1.30.1",
		},
	}
	tfDesc := terraformDescriptor(t, tfResource)
	tfAttrs, ok := camelCaseKeys(tfResource.Values).(map[string]any)
	if !ok {
		t.Fatal("camelCaseKeys did not return map")
	}

	providerCases := []struct {
		name         string
		projDesc     *finfocusv1.ResourceDescriptor
		estType      string
		estAttrs     map[string]any
		wantVersion  string
		wantStandard float64
		wantExtended float64
	}{
		{
			name: "native ManagedCluster dotted tags",
			projDesc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksNativeType,
				Region:       testAKSRegion,
				Sku:          "Base",
				Tags: map[string]string{
					"sku.name":          "Base",
					"sku.tier":          "Standard",
					"kubernetesVersion": "1.30",
				},
			},
			estType: aksNativeType,
			estAttrs: map[string]any{
				"location":          testAKSRegion,
				"sku.name":          "Base",
				"sku.tier":          "Standard",
				"kubernetesVersion": "1.30",
			},
			wantVersion:  "1.30",
			wantStandard: stdMonthly,
			wantExtended: ltsMonthly,
		},
		{
			name: "native ManagedCluster attributes",
			projDesc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksNativeType,
				Region:       testAKSRegion,
				Attributes: mustAttributes(t, map[string]any{
					"location":          testAKSRegion,
					"sku":               map[string]any{"name": "Base", "tier": "Standard"},
					"kubernetesVersion": "1.30",
				}),
			},
			estType: aksNativeType,
			estAttrs: map[string]any{
				"location":          testAKSRegion,
				"sku":               map[string]any{"name": "Base", "tier": "Standard"},
				"kubernetesVersion": "1.30",
			},
			wantVersion:  "1.30",
			wantStandard: stdMonthly,
			wantExtended: ltsMonthly,
		},
		{
			name: "classic KubernetesCluster dotted tags",
			projDesc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksPulumiType,
				Region:       testAKSRegion,
				Tags: map[string]string{
					"skuTier":           "Standard",
					"kubernetesVersion": "1.31",
				},
			},
			estType: aksPulumiType,
			estAttrs: map[string]any{
				"location":          testAKSRegion,
				"skuTier":           "Standard",
				"kubernetesVersion": "1.31",
			},
			wantVersion:  "1.31",
			wantStandard: stdMonthly,
			wantExtended: ltsMonthly,
		},
		{
			name: "classic KubernetesCluster attributes",
			projDesc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksPulumiType,
				Region:       testAKSRegion,
				Attributes: mustAttributes(t, map[string]any{
					"skuTier":           "Premium",
					"kubernetesVersion": "1.29",
				}),
			},
			estType: aksPulumiType,
			estAttrs: map[string]any{
				"location":          testAKSRegion,
				"skuTier":           "Premium",
				"kubernetesVersion": "1.29",
			},
			wantVersion:  "1.29",
			wantStandard: ltsMonthly,
			wantExtended: ltsMonthly,
		},
		{
			name:         "terraform azurerm_kubernetes_cluster",
			projDesc:     tfDesc,
			estType:      tfDesc.GetResourceType(),
			estAttrs:     tfAttrs,
			wantVersion:  "1.30.1",
			wantStandard: stdMonthly,
			wantExtended: ltsMonthly,
		},
	}

	for _, tt := range providerCases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			projCalc, _ := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			projResp, err := projCalc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: tt.projDesc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			assertAKSSupportLifecycle(
				t,
				projResp.GetSupportLifecycle(),
				tt.wantVersion,
				tt.wantStandard,
				floatPtr(tt.wantExtended),
			)

			estCalc, _ := newCountingAKSCalc(t, rows, nil, http.StatusOK)
			estResp, err := estCalc.EstimateCost(
				context.Background(),
				newEstimateCostRequest(t, tt.estType, tt.estAttrs),
			)
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			assertAKSSupportLifecycle(
				t,
				estResp.GetSupportLifecycle(),
				tt.wantVersion,
				tt.wantStandard,
				floatPtr(tt.wantExtended),
			)
		})
	}

	t.Run("VMs never carry support_lifecycle even with kubernetesVersion set", func(t *testing.T) {
		t.Parallel()

		vmCalc := newPricingCalc(t, d2sv5EastUSRows())
		for _, rt := range []string{
			"azure:compute/linuxVirtualMachine:LinuxVirtualMachine",
			"azure-native:compute:VirtualMachine",
		} {
			projResp, err := vmCalc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: rt,
					Region:       testVMRegion,
					Sku:          testVMSKU,
					Tags:         map[string]string{"kubernetesVersion": "1.30"},
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost(%s) error = %v", rt, err)
			}
			if projResp.GetSupportLifecycle() != nil {
				t.Fatalf("GetProjectedCost(%s) support_lifecycle = %v, want nil", rt, projResp.GetSupportLifecycle())
			}

			estResp, err := vmCalc.EstimateCost(context.Background(), newEstimateCostRequest(
				t,
				rt,
				map[string]any{
					"location":          testVMRegion,
					"vmSize":            testVMSKU,
					"kubernetesVersion": "1.30",
				},
			))
			if err != nil {
				t.Fatalf("EstimateCost(%s) error = %v", rt, err)
			}
			if estResp.GetSupportLifecycle() != nil {
				t.Fatalf("EstimateCost(%s) support_lifecycle = %v, want nil", rt, estResp.GetSupportLifecycle())
			}
		}
	})

	t.Run("AgentPool resources remain unimplemented and never carry support_lifecycle", func(t *testing.T) {
		t.Parallel()

		calc, _ := newCountingAKSCalc(t, rows, d2sv5EastUSRows(), http.StatusOK)
		for _, rt := range []string{
			"azure-native:containerservice:AgentPool",
			"azure:containerservice/kubernetesClusterNodePool:KubernetesClusterNodePool",
		} {
			projResp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: rt,
					Region:       testAKSRegion,
					Sku:          testVMSKU,
					Tags:         map[string]string{"kubernetesVersion": "1.30"},
				},
			})
			if status.Code(err) != codes.Unimplemented || projResp != nil {
				t.Fatalf("GetProjectedCost(%s) = (%v, %v), want Unimplemented", rt, projResp, err)
			}

			estResp, err := calc.EstimateCost(context.Background(), newEstimateCostRequest(
				t,
				rt,
				map[string]any{
					"location":          testAKSRegion,
					"vmSize":            testVMSKU,
					"kubernetesVersion": "1.30",
				},
			))
			if status.Code(err) != codes.Unimplemented || estResp != nil {
				t.Fatalf("EstimateCost(%s) = (%v, %v), want Unimplemented", rt, estResp, err)
			}
		}
	})
}

func TestAKSSupportLifecycle_MergeWithDatedSource_KeepsPluginCostsWithoutWarning(t *testing.T) {
	t.Parallel()

	stdStart := time.Date(2024, time.July, 1, 0, 0, 0, 0, time.UTC)
	stdEnd := time.Date(2025, time.July, 1, 0, 0, 0, 0, time.UTC)
	extEnd := time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC)

	datedSource := &finfocusv1.SupportLifecycle{
		Product: testAKSProductSlug,
		Version: "1.30",
		Phases: []*finfocusv1.SupportPhaseWindow{
			{
				Phase: finfocusv1.SupportPhase_SUPPORT_PHASE_STANDARD,
				Start: timestamppb.New(stdStart),
				End:   timestamppb.New(stdEnd),
			},
			{
				Phase: finfocusv1.SupportPhase_SUPPORT_PHASE_EXTENDED,
				Start: timestamppb.New(stdEnd),
				End:   timestamppb.New(extEnd),
			},
			{
				Phase: finfocusv1.SupportPhase_SUPPORT_PHASE_END_OF_LIFE,
				Start: timestamppb.New(extEnd),
			},
		},
	}

	stdMonthly := testAKSStandardRate * pluginsdk.HoursPerMonth
	ltsMonthly := testAKSLTSRate * pluginsdk.HoursPerMonth
	fullRows := aksTestRows("USD", testAKSStandardRate, testAKSLTSRate)

	tests := []struct {
		name         string
		sku          string
		rows         []azureclient.PriceItem
		wantStandard float64
		wantExtended *float64
	}{
		{
			name:         "free with LTS price",
			sku:          "Free",
			rows:         fullRows,
			wantStandard: 0,
			wantExtended: floatPtr(ltsMonthly),
		},
		{
			name:         "standard with LTS price",
			sku:          "Standard",
			rows:         fullRows,
			wantStandard: stdMonthly,
			wantExtended: floatPtr(ltsMonthly),
		},
		{
			name:         "premium",
			sku:          "Premium",
			rows:         fullRows,
			wantStandard: ltsMonthly,
			wantExtended: floatPtr(ltsMonthly),
		},
		{
			name:         "free with missing LTS keeps extended nil",
			sku:          "Free",
			rows:         withoutMeterName(fullRows, aksLTSMeter),
			wantStandard: 0,
			wantExtended: nil,
		},
	}

	checkMerged := func(t *testing.T, pluginLifecycle *finfocusv1.SupportLifecycle, wantStd float64, wantExt *float64) {
		t.Helper()
		if pluginLifecycle == nil {
			t.Fatal("plugin support_lifecycle = nil, want populated")
		}
		merged, warned := pluginsdk.MergeSupportLifecycle(pluginLifecycle, datedSource)
		if warned {
			t.Fatal("MergeSupportLifecycle() warned = true, want false")
		}
		if err := plugintesting.ValidateSupportLifecycle(merged); err != nil {
			t.Fatalf("ValidateSupportLifecycle(merged) = %v", err)
		}
		if len(merged.GetPhases()) != 3 {
			t.Fatalf("len(merged.phases) = %d, want 3", len(merged.GetPhases()))
		}

		p0 := merged.GetPhases()[0]
		if p0.GetPhase() != finfocusv1.SupportPhase_SUPPORT_PHASE_STANDARD ||
			!p0.GetStart().AsTime().Equal(stdStart) ||
			!p0.GetEnd().AsTime().Equal(stdEnd) {
			t.Fatalf("merged.phases[0] = %v, want STANDARD [%v, %v)", p0, stdStart, stdEnd)
		}
		assertPhaseMonthlyCost(t, "merged.phases[0].monthly_cost", p0, floatPtr(wantStd))

		p1 := merged.GetPhases()[1]
		if p1.GetPhase() != finfocusv1.SupportPhase_SUPPORT_PHASE_EXTENDED ||
			!p1.GetStart().AsTime().Equal(stdEnd) ||
			!p1.GetEnd().AsTime().Equal(extEnd) {
			t.Fatalf("merged.phases[1] = %v, want EXTENDED [%v, %v)", p1, stdEnd, extEnd)
		}
		assertPhaseMonthlyCost(t, "merged.phases[1].monthly_cost", p1, wantExt)

		p2 := merged.GetPhases()[2]
		if p2.GetPhase() != finfocusv1.SupportPhase_SUPPORT_PHASE_END_OF_LIFE ||
			!p2.GetStart().AsTime().Equal(extEnd) ||
			p2.GetEnd() != nil {
			t.Fatalf("merged.phases[2] = %v, want END_OF_LIFE [%v, nil)", p2, extEnd)
		}
		assertPhaseMonthlyCost(t, "merged.phases[2].monthly_cost", p2, nil)

		for _, tc := range []struct {
			at        time.Time
			wantPhase finfocusv1.SupportPhase
		}{
			{at: stdStart.Add(24 * time.Hour), wantPhase: finfocusv1.SupportPhase_SUPPORT_PHASE_STANDARD},
			{at: stdEnd.Add(24 * time.Hour), wantPhase: finfocusv1.SupportPhase_SUPPORT_PHASE_EXTENDED},
			{at: extEnd.Add(24 * time.Hour), wantPhase: finfocusv1.SupportPhase_SUPPORT_PHASE_END_OF_LIFE},
		} {
			gotPhase, ok := pluginsdk.SupportPhaseAt(merged, tc.at)
			if !ok || gotPhase != tc.wantPhase {
				t.Fatalf("SupportPhaseAt(%v) = (%s, %v), want (%s, true)", tc.at, gotPhase, ok, tc.wantPhase)
			}
			if warnings := pluginsdk.CheckSupportLifecycleConsistency(merged, tc.at); len(warnings) != 0 {
				t.Fatalf("CheckSupportLifecycleConsistency(%v) = %v, want nil", tc.at, warnings)
			}
		}
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			projCalc, _ := newCountingAKSCalc(t, tt.rows, nil, http.StatusOK)
			projResp, err := projCalc.GetProjectedCost(
				context.Background(),
				aksRequest(aksPulumiType, tt.sku, map[string]string{"kubernetesVersion": "1.30"}),
			)
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			checkMerged(t, projResp.GetSupportLifecycle(), tt.wantStandard, tt.wantExtended)

			estCalc, _ := newCountingAKSCalc(t, tt.rows, nil, http.StatusOK)
			estResp, err := estCalc.EstimateCost(context.Background(), newEstimateCostRequest(
				t,
				aksPulumiType,
				map[string]any{"location": testAKSRegion, "sku": tt.sku, "kubernetesVersion": "1.30"},
			))
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			checkMerged(t, estResp.GetSupportLifecycle(), tt.wantStandard, tt.wantExtended)
		})
	}
}
