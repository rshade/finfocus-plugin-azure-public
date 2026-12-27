package pricing

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const (
	aksNativeType        = "azure-native:containerservice:ManagedCluster"
	aksD4sFixturePath    = "testdata/retail/aks/standard_d4s_v3_eastus.json"
	aksH100FixturePath   = "testdata/retail/aks/standard_nd96isr_h100_v5_eastus.json"
	aicrInputsFixture    = "aicr-aks-inputs.json"
	aksDefaultTierPhrase = "tier not set; priced as Azure's default, Free"
)

func TestGetProjectedCost_AKSDefaultTier_PricesAsFreeWithNote(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)

	tests := []struct {
		name         string
		provider     string
		resourceType string
		tags         map[string]string
	}{
		{
			name:         "native managed cluster without sku",
			provider:     "azure",
			resourceType: aksNativeType,
		},
		{
			name:         "classic kubernetes cluster without sku",
			provider:     "azure",
			resourceType: aksPulumiType,
		},
		{
			name:         "canonical type without sku",
			provider:     "azure",
			resourceType: aksCanonicalType,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, filters := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, nil)
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     tt.provider,
					ResourceType: tt.resourceType,
					Region:       "eastus",
					Tags:         tt.tags,
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() failed: %v", err)
			}
			assertAKSQuote(t, resp, 0, map[string]float64{aksComponentControl: 0})
			if filters.aks != "" {
				t.Fatalf("defaulted Free tier queried AKS page: %q", filters.aks)
			}
			detail := resp.GetBillingDetail()
			for _, want := range []string{
				aksDefaultTierPhrase,
				aksFreeMeter,
				"not billed",
				"agentPoolProfiles",
				"defaultNodePool",
				"AgentPool",
				"KubernetesClusterNodePool",
			} {
				if !strings.Contains(detail, want) {
					t.Fatalf("billing_detail = %q, want %q", detail, want)
				}
			}
			for _, forbidden := range []string{"node_pool_N_sku", "node_pool_N_count"} {
				if strings.Contains(detail, forbidden) {
					t.Fatalf("billing_detail = %q must not tell users to set %q", detail, forbidden)
				}
			}
		})
	}
}

func TestGetProjectedCost_AKSUnknownTierPlaceholder_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)

	tests := []struct {
		name string
		sku  string
		tags map[string]string
		want string
	}{
		{
			name: "unknown descriptor Sku",
			sku:  pulumiUnknownValue,
			want: "tier",
		},
		{
			name: "unknown sku tag",
			tags: map[string]string{"sku": pulumiUnknownValue},
			want: "tier",
		},
		{
			name: "unknown sku.tier tag",
			tags: map[string]string{"sku.tier": pulumiUnknownValue},
			want: "tier",
		},
		{
			name: "unknown skuTier tag",
			tags: map[string]string{"skuTier": pulumiUnknownValue},
			want: "tier",
		},
		{
			name: "unknown tier tag",
			tags: map[string]string{"tier": pulumiUnknownValue},
			want: "tier",
		},
		{
			name: "native sku.name Base with unknown sku.tier",
			sku:  "Base",
			tags: map[string]string{"sku": "Base", "sku.tier": pulumiUnknownValue},
			want: "Base",
		},
		{
			name: "native sku.name Base with no tier",
			tags: map[string]string{"sku.name": "Base"},
			want: "Base",
		},
		{
			name: "native sku.name Automatic",
			tags: map[string]string{"sku.name": "Automatic", "sku.tier": "Standard"},
			want: "Automatic",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, nil)
			_, err := calc.GetProjectedCost(context.Background(), aksRequest(aksNativeType, tt.sku, tt.tags))
			assertInvalidArgument(t, err, tt.want)
		})
	}
}

func TestGetProjectedCost_AKSAICRCluster_PricesInlinePools(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)
	ltsMeter := requireOpenAKSMeter(t, aksLoaded.Items, aksLTSMeter)
	vmItems := loadAICRVMItems(t)
	baseInputs := loadAICRInputs(t)

	azureTagVariant := cloneInputMap(baseInputs)
	azureTagVariant["sku"] = map[string]any{"name": "Base", "tier": "Free"}
	azureTagVariant["tags"] = map[string]any{
		"nvidia.com/aicr":   "true",
		"nvidia.com/gpu":    "h100",
		"node_pool_1_name":  "system",
		"node_pool_1_sku":   "Standard_D4s_v3",
		"node_pool_1_count": "1",
		"node_pool_2_name":  "gpunodes",
		"node_pool_2_sku":   "Standard_ND96isr_H100_v5",
		"node_pool_2_count": "2",
	}

	wantBreakdown := map[string]float64{
		aksComponentControl:  0,
		"node_pool_system":   0.192 * pluginsdk.HoursPerMonth,
		"node_pool_gpunodes": 98.32 * pluginsdk.HoursPerMonth * 2,
	}
	wantMonthly := 143687.36

	tests := []struct {
		name          string
		req           *finfocusv1.GetProjectedCostRequest
		expectDefault bool
	}{
		{
			name:          "dotted form without sku",
			req:           aicrDottedRequest(baseInputs, ""),
			expectDefault: true,
		},
		{
			name:          "attributes only without sku",
			req:           aicrAttributesRequest(t, baseInputs, ""),
			expectDefault: true,
		},
		{
			name:          "azure tags with node_pool keys dotted form",
			req:           aicrDottedRequest(azureTagVariant, "Base"),
			expectDefault: false,
		},
		{
			name:          "azure tags with node_pool keys attributes only",
			req:           aicrAttributesRequest(t, azureTagVariant, "Base"),
			expectDefault: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, filters := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, vmItems)
			resp, err := calc.GetProjectedCost(context.Background(), tt.req)
			if err != nil {
				t.Fatalf("GetProjectedCost() failed: %v", err)
			}
			assertAKSQuote(t, resp, 0, wantBreakdown)
			tol := realPlanRelativeTolerance * wantMonthly
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > tol {
				t.Fatalf("cost_per_month = %.2f, want %.2f", resp.GetCostPerMonth(), wantMonthly)
			}
			// aicr-aks-inputs.json sets kubernetesVersion=1.30, so Free tier fetches the
			// AKS page once to price the advisory EXTENDED support lifecycle window.
			assertAKSPriceFilter(t, filters.aks)
			assertAKSSupportLifecycle(
				t,
				resp.GetSupportLifecycle(),
				"1.30",
				resp.GetCostPerMonth(),
				floatPtr(ltsMeter.RetailPrice*pluginsdk.HoursPerMonth+resp.GetCostPerMonth()),
			)
			detail := resp.GetBillingDetail()
			if tt.expectDefault && !strings.Contains(detail, aksDefaultTierPhrase) {
				t.Fatalf("billing_detail = %q, want %q", detail, aksDefaultTierPhrase)
			}
			if !tt.expectDefault && strings.Contains(detail, aksDefaultTierPhrase) {
				t.Fatalf("billing_detail = %q should not claim tier was not set", detail)
			}
			if !strings.Contains(detail, aksFreeMeter) {
				t.Fatalf("billing_detail = %q, want %q", detail, aksFreeMeter)
			}
			if !strings.Contains(detail, "AgentPool") {
				t.Fatalf("billing_detail = %q, want standalone AgentPool note", detail)
			}
		})
	}
}

func TestGetProjectedCost_AKSNodePoolTagOverride_IgnoresAgentPoolProfiles(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)
	vmItems := loadAICRVMItems(t)
	baseInputs := loadAICRInputs(t)

	dottedReq := aicrDottedRequest(baseInputs, "")
	dottedReq.Resource.Tags["node_pool_1_sku"] = "Standard_D4s_v3"
	dottedReq.Resource.Tags["node_pool_1_count"] = "3"
	dottedReq.Resource.Tags["node_pool_1_name"] = "override"

	attrReq := aicrAttributesRequest(t, baseInputs, "")
	attrReq.Resource.Tags = map[string]string{
		"node_pool_1_sku":   "Standard_D4s_v3",
		"node_pool_1_count": "3",
		"node_pool_1_name":  "override",
	}

	wantBreakdown := map[string]float64{
		aksComponentControl:  0,
		"node_pool_override": 0.192 * pluginsdk.HoursPerMonth * 3,
	}

	for _, tt := range []struct {
		name string
		req  *finfocusv1.GetProjectedCostRequest
	}{
		{name: "dotted agentPoolProfiles overridden by node_pool tags", req: dottedReq},
		{name: "attributes agentPoolProfiles overridden by node_pool tags", req: attrReq},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, vmItems)
			resp, err := calc.GetProjectedCost(context.Background(), tt.req)
			if err != nil {
				t.Fatalf("GetProjectedCost() failed: %v", err)
			}
			assertAKSQuote(t, resp, 0, wantBreakdown)
		})
	}
}

func TestGetProjectedCost_AKSAgentPoolCountRule_PricesExpectedCount(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)
	d4sLoaded := loadRetailFixture(t, aksD4sFixturePath)
	d4sHourly := 0.192
	stdHourly := requireOpenAKSMeter(t, aksLoaded.Items, aksStandardMeter).RetailPrice

	tests := []struct {
		name       string
		sku        string
		tags       map[string]string
		wantUnit   float64
		wantBreak  map[string]float64
		wantDetail []string
		wantErrKey string
	}{
		{
			name: "count wins over minCount",
			sku:  "Standard",
			tags: map[string]string{
				"agentPoolProfiles.0.name":              "system",
				"agentPoolProfiles.0.vmSize":            "Standard_D4s_v3",
				"agentPoolProfiles.0.count":             "5",
				"agentPoolProfiles.0.enableAutoScaling": "true",
				"agentPoolProfiles.0.minCount":          "3",
				"agentPoolProfiles.0.maxCount":          "6",
			},
			wantUnit: stdHourly,
			wantBreak: map[string]float64{
				aksComponentControl: stdHourly * pluginsdk.HoursPerMonth,
				"node_pool_system":  d4sHourly * pluginsdk.HoursPerMonth * 5,
			},
			wantDetail: []string{"pool system autoscales 3-6 nodes; priced at 5"},
		},
		{
			name: "count present with autoscaling range",
			sku:  "Standard",
			tags: map[string]string{
				"agentPoolProfiles.0.name":              "system",
				"agentPoolProfiles.0.vmSize":            "Standard_D4s_v3",
				"agentPoolProfiles.0.count":             "3",
				"agentPoolProfiles.0.enableAutoScaling": "true",
				"agentPoolProfiles.0.minCount":          "3",
				"agentPoolProfiles.0.maxCount":          "6",
			},
			wantUnit: stdHourly,
			wantBreak: map[string]float64{
				aksComponentControl: stdHourly * pluginsdk.HoursPerMonth,
				"node_pool_system":  d4sHourly * pluginsdk.HoursPerMonth * 3,
			},
			wantDetail: []string{"pool system autoscales 3-6 nodes; priced at 3"},
		},
		{
			name: "count absent with autoscaling uses minCount",
			sku:  "Free",
			tags: map[string]string{
				"agentPoolProfiles.0.name":              "gpunodes",
				"agentPoolProfiles.0.vmSize":            "Standard_D4s_v3",
				"agentPoolProfiles.0.enableAutoScaling": "true",
				"agentPoolProfiles.0.minCount":          "2",
				"agentPoolProfiles.0.maxCount":          "4",
			},
			wantUnit: 0,
			wantBreak: map[string]float64{
				aksComponentControl:  0,
				"node_pool_gpunodes": d4sHourly * pluginsdk.HoursPerMonth * 2,
			},
			wantDetail: []string{"pool gpunodes autoscales 2-4 nodes; priced at 2"},
		},
		{
			name: "count absent and no autoscaling defaults to 1 with note",
			sku:  "Free",
			tags: map[string]string{
				"agentPoolProfiles.0.vmSize": "Standard_D4s_v3",
			},
			wantUnit: 0,
			wantBreak: map[string]float64{
				aksComponentControl: 0,
				"node_pool_pool_1":  d4sHourly * pluginsdk.HoursPerMonth,
			},
			wantDetail: []string{"pool pool_1", "default", "1"},
		},
		{
			name: "count 0 on User pool prices 0",
			sku:  "Free",
			tags: map[string]string{
				"agentPoolProfiles.0.name":   "batch",
				"agentPoolProfiles.0.mode":   "User",
				"agentPoolProfiles.0.vmSize": "Standard_D4s_v3",
				"agentPoolProfiles.0.count":  "0",
			},
			wantUnit: 0,
			wantBreak: map[string]float64{
				aksComponentControl: 0,
				"node_pool_batch":   0,
			},
		},
		{
			name: "non-numeric count is InvalidArgument",
			sku:  "Free",
			tags: map[string]string{
				"agentPoolProfiles.0.name":   "system",
				"agentPoolProfiles.0.vmSize": "Standard_D4s_v3",
				"agentPoolProfiles.0.count":  "x",
			},
			wantErrKey: "agentPoolProfiles.0.count",
		},
		{
			name: "negative count is InvalidArgument",
			sku:  "Free",
			tags: map[string]string{
				"agentPoolProfiles.0.name":   "system",
				"agentPoolProfiles.0.vmSize": "Standard_D4s_v3",
				"agentPoolProfiles.0.count":  "-1",
			},
			wantErrKey: "agentPoolProfiles.0.count",
		},
		{
			name: "fractional count is InvalidArgument",
			sku:  "Free",
			tags: map[string]string{
				"agentPoolProfiles.0.name":   "system",
				"agentPoolProfiles.0.vmSize": "Standard_D4s_v3",
				"agentPoolProfiles.0.count":  "1.5",
			},
			wantErrKey: "agentPoolProfiles.0.count",
		},
		{
			name: "invalid minCount is InvalidArgument",
			sku:  "Free",
			tags: map[string]string{
				"agentPoolProfiles.0.name":              "system",
				"agentPoolProfiles.0.vmSize":            "Standard_D4s_v3",
				"agentPoolProfiles.0.enableAutoScaling": "true",
				"agentPoolProfiles.0.minCount":          "two",
			},
			wantErrKey: "agentPoolProfiles.0.minCount",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, d4sLoaded.Items)
			resp, err := calc.GetProjectedCost(context.Background(), aksRequest(aksNativeType, tt.sku, tt.tags))
			if tt.wantErrKey != "" {
				assertInvalidArgument(t, err, tt.wantErrKey)
				return
			}
			if err != nil {
				t.Fatalf("GetProjectedCost() failed: %v", err)
			}
			assertAKSQuote(t, resp, tt.wantUnit, tt.wantBreak)
			detail := resp.GetBillingDetail()
			for _, sub := range tt.wantDetail {
				if !strings.Contains(detail, sub) {
					t.Fatalf("billing_detail = %q, want %q", detail, sub)
				}
			}
		})
	}
}

func TestGetProjectedCost_AKSAgentPoolOSAndPriority_SelectsMatchingMeter(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)
	d4sLoaded := loadRetailFixture(t, aksD4sFixturePath)

	tests := []struct {
		name       string
		tags       map[string]string
		wantHourly float64
		wantErrKey string
	}{
		{
			name: "Windows pool uses Windows on-demand meter",
			tags: map[string]string{
				"agentPoolProfiles.0.name":   "win",
				"agentPoolProfiles.0.vmSize": "Standard_D4s_v3",
				"agentPoolProfiles.0.count":  "2",
				"agentPoolProfiles.0.osType": "Windows",
			},
			wantHourly: 0.376,
		},
		{
			name: "Spot pool uses Linux Spot meter",
			tags: map[string]string{
				"agentPoolProfiles.0.name":             "spot",
				"agentPoolProfiles.0.vmSize":           "Standard_D4s_v3",
				"agentPoolProfiles.0.count":            "2",
				"agentPoolProfiles.0.osType":           "Linux",
				"agentPoolProfiles.0.scaleSetPriority": "Spot",
			},
			wantHourly: 0.038554,
		},
		{
			name: "Windows Spot pool uses Windows Spot meter",
			tags: map[string]string{
				"agentPoolProfiles.0.name":             "winspot",
				"agentPoolProfiles.0.vmSize":           "Standard_D4s_v3",
				"agentPoolProfiles.0.count":            "2",
				"agentPoolProfiles.0.osType":           "Windows",
				"agentPoolProfiles.0.scaleSetPriority": "Spot",
			},
			wantHourly: 0.075501,
		},
		{
			name: "Regular priority uses on-demand meter",
			tags: map[string]string{
				"agentPoolProfiles.0.name":             "reg",
				"agentPoolProfiles.0.vmSize":           "Standard_D4s_v3",
				"agentPoolProfiles.0.count":            "2",
				"agentPoolProfiles.0.scaleSetPriority": "Regular",
			},
			wantHourly: 0.192,
		},
		{
			name: "cluster priority Spot does not reach agentPoolProfiles nodes",
			tags: map[string]string{
				"priority":                   "Spot",
				"agentPoolProfiles.0.name":   "sys",
				"agentPoolProfiles.0.vmSize": "Standard_D4s_v3",
				"agentPoolProfiles.0.count":  "2",
			},
			wantHourly: 0.192,
		},
		{
			name: "unsupported osType is InvalidArgument",
			tags: map[string]string{
				"agentPoolProfiles.0.name":   "bad",
				"agentPoolProfiles.0.vmSize": "Standard_D4s_v3",
				"agentPoolProfiles.0.count":  "1",
				"agentPoolProfiles.0.osType": "Solaris",
			},
			wantErrKey: "agentPoolProfiles.0.osType",
		},
		{
			name: "unsupported scaleSetPriority is InvalidArgument",
			tags: map[string]string{
				"agentPoolProfiles.0.name":             "bad",
				"agentPoolProfiles.0.vmSize":           "Standard_D4s_v3",
				"agentPoolProfiles.0.count":            "1",
				"agentPoolProfiles.0.scaleSetPriority": "Low",
			},
			wantErrKey: "agentPoolProfiles.0.scaleSetPriority",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, d4sLoaded.Items)
			resp, err := calc.GetProjectedCost(context.Background(), aksRequest(aksNativeType, "Free", tt.tags))
			if tt.wantErrKey != "" {
				assertInvalidArgument(t, err, tt.wantErrKey)
				return
			}
			if err != nil {
				t.Fatalf("GetProjectedCost() failed: %v", err)
			}
			poolKey := "node_pool_" + tt.tags["agentPoolProfiles.0.name"]
			assertAKSQuote(t, resp, 0, map[string]float64{
				aksComponentControl: 0,
				poolKey:             tt.wantHourly * pluginsdk.HoursPerMonth * 2,
			})
		})
	}
}

func TestGetProjectedCost_AKSAgentPoolValidation_RejectsInvalidAndTruncated(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)
	d4sLoaded := loadRetailFixture(t, aksD4sFixturePath)

	tests := []struct {
		name     string
		tags     map[string]string
		wantText string
	}{
		{
			name: "missing vmSize",
			tags: map[string]string{
				"agentPoolProfiles":         "system",
				"agentPoolProfiles.0.name":  "system",
				"agentPoolProfiles.0.count": "1",
			},
			wantText: "agentPoolProfiles.0.vmSize",
		},
		{
			name:     "empty vmSize alone",
			tags:     map[string]string{"agentPoolProfiles.0.vmSize": ""},
			wantText: "agentPoolProfiles.0.vmSize",
		},
		{
			name: "unknown vmSize placeholder",
			tags: map[string]string{
				"agentPoolProfiles.0.name":   "system",
				"agentPoolProfiles.0.vmSize": pulumiUnknownValue,
				"agentPoolProfiles.0.count":  "1",
			},
			wantText: "agentPoolProfiles.0.vmSize",
		},
		{
			name: "truncated dotted keys missing second pool",
			tags: map[string]string{
				"agentPoolProfiles":          "system,gpunodes",
				"agentPoolProfiles.0.name":   "system",
				"agentPoolProfiles.0.vmSize": "Standard_D4s_v3",
				"agentPoolProfiles.0.count":  "1",
			},
			wantText: "agentPoolProfiles incomplete",
		},
		{
			name: "collapsed pool list with no dotted keys",
			tags: map[string]string{
				"agentPoolProfiles": "system",
			},
			wantText: "agentPoolProfiles incomplete",
		},
		{
			name: "index gap in agentPoolProfiles",
			tags: map[string]string{
				"agentPoolProfiles.0.name":   "system",
				"agentPoolProfiles.0.vmSize": "Standard_D4s_v3",
				"agentPoolProfiles.0.count":  "1",
				"agentPoolProfiles.2.name":   "gpu",
				"agentPoolProfiles.2.vmSize": "Standard_D4s_v3",
				"agentPoolProfiles.2.count":  "1",
			},
			wantText: "agentPoolProfiles incomplete",
		},
		{
			name: "duplicate pool breakdown keys",
			tags: map[string]string{
				"agentPoolProfiles.0.name":   "User",
				"agentPoolProfiles.0.vmSize": "Standard_D4s_v3",
				"agentPoolProfiles.0.count":  "1",
				"agentPoolProfiles.1.name":   "user",
				"agentPoolProfiles.1.vmSize": "Standard_D4s_v3",
				"agentPoolProfiles.1.count":  "1",
			},
			wantText: "duplicate node pool",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, d4sLoaded.Items)
			_, err := calc.GetProjectedCost(context.Background(), aksRequest(aksNativeType, "Free", tt.tags))
			assertInvalidArgument(t, err, tt.wantText)
		})
	}
}

func TestGetProjectedCost_AKSAgentPoolsOverTen_OrdersNumerically(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)
	d4sLoaded := loadRetailFixture(t, aksD4sFixturePath)
	d4sMonthly := 0.192 * pluginsdk.HoursPerMonth

	const poolCount = 12
	tags := make(map[string]string, poolCount*3+1)
	names := make([]string, poolCount)
	wantBreak := map[string]float64{aksComponentControl: 0}
	for i := range poolCount {
		name := fmt.Sprintf("p%d", i)
		names[i] = name
		prefix := fmt.Sprintf("agentPoolProfiles.%d.", i)
		tags[prefix+"name"] = name
		tags[prefix+"vmSize"] = "Standard_D4s_v3"
		tags[prefix+"enableAutoScaling"] = "true"
		tags[prefix+"minCount"] = strconv.Itoa(i + 1)
		tags[prefix+"maxCount"] = strconv.Itoa(i + 2)
		wantBreak["node_pool_"+name] = d4sMonthly * float64(i+1)
	}
	tags["agentPoolProfiles"] = strings.Join(names, ",")

	calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, d4sLoaded.Items)
	resp, err := calc.GetProjectedCost(context.Background(), aksRequest(aksNativeType, "Free", tags))
	if err != nil {
		t.Fatalf("GetProjectedCost() failed: %v", err)
	}
	assertAKSQuote(t, resp, 0, wantBreak)

	detail := resp.GetBillingDetail()
	pos2 := strings.Index(detail, "pool p2 autoscales")
	pos10 := strings.Index(detail, "pool p10 autoscales")
	pos11 := strings.Index(detail, "pool p11 autoscales")
	if pos2 < 0 || pos10 < 0 || pos11 < 0 {
		t.Fatalf("billing_detail missing autoscaling pool notes: %q", detail)
	}
	if !(pos2 < pos10 && pos10 < pos11) {
		t.Fatalf("pools not ordered numerically in billing_detail (p2=%d p10=%d p11=%d): %q",
			pos2, pos10, pos11, detail)
	}
}

func TestSupportsDryRunAndPricingSpec_AKSDefaultTier_AgreesWithProjectedCost(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)
	vmItems := loadAICRVMItems(t)
	baseInputs := loadAICRInputs(t)

	accepted := []struct {
		name string
		desc *finfocusv1.ResourceDescriptor
	}{
		{
			name: "native cluster without sku dotted",
			desc: aicrDottedRequest(baseInputs, "").GetResource(),
		},
		{
			name: "native cluster without sku attributes",
			desc: aicrAttributesRequest(t, baseInputs, "").GetResource(),
		},
		{
			name: "classic cluster without sku",
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksPulumiType,
				Region:       "eastus",
			},
		},
	}

	for _, tt := range accepted {
		t.Run("accept/"+tt.name, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, vmItems)
			supResp, err := calc.Supports(context.Background(), &finfocusv1.SupportsRequest{Resource: tt.desc})
			if err != nil {
				t.Fatalf("Supports() error = %v", err)
			}
			if !supResp.GetSupported() {
				t.Fatalf("Supports() = false, reason %q", supResp.GetReason())
			}

			dryResp, err := calc.DryRun(context.Background(), &finfocusv1.DryRunRequest{Resource: tt.desc})
			if err != nil {
				t.Fatalf("DryRun() error = %v", err)
			}
			assertSupportedDryRun(t, dryResp)

			specResp, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
				Resource: tt.desc,
			})
			if err != nil {
				t.Fatalf("GetPricingSpec() error = %v", err)
			}
			spec := specResp.GetSpec()
			if err := plugintesting.ValidatePricingSpec(spec); err != nil {
				t.Fatalf("ValidatePricingSpec() error = %v", err)
			}
			if spec.GetSku() != aksLabelFree || spec.GetRatePerUnit() != 0 {
				t.Fatalf("spec sku=%q rate=%v, want Free / 0", spec.GetSku(), spec.GetRatePerUnit())
			}
			if !strings.Contains(spec.GetDescription(), aksDefaultTierPhrase) {
				t.Fatalf("spec description = %q, want %q", spec.GetDescription(), aksDefaultTierPhrase)
			}
			if !hasHint(spec.GetMetricHints(), "agentPoolProfiles.N.count") {
				t.Fatalf("metric_hints = %v, want agentPoolProfiles.N.count", spec.GetMetricHints())
			}
			if hasHint(spec.GetMetricHints(), "node_pool_N_count") {
				t.Fatalf("metric_hints = %v must not suggest node_pool_N_count", spec.GetMetricHints())
			}
		})
	}

	rejected := []struct {
		name string
		desc *finfocusv1.ResourceDescriptor
	}{
		{
			name: "unknown Sku placeholder",
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksNativeType,
				Region:       "eastus",
				Sku:          pulumiUnknownValue,
			},
		},
		{
			name: "unknown tier tag",
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksNativeType,
				Region:       "eastus",
				Tags:         map[string]string{"tier": pulumiUnknownValue},
			},
		},
		{
			name: "Base without tier",
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksNativeType,
				Region:       "eastus",
				Sku:          "Base",
			},
		},
		{
			name: "Automatic",
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksNativeType,
				Region:       "eastus",
				Sku:          "Automatic",
				Tags:         map[string]string{"sku.tier": "Standard"},
			},
		},
		{
			name: "defaulted Free with supportPlan AKSLongTermSupport",
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: aksNativeType,
				Region:       "eastus",
				Tags:         map[string]string{"supportPlan": "AKSLongTermSupport"},
			},
		},
	}

	for _, tt := range rejected {
		t.Run("reject/"+tt.name, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, vmItems)
			supResp, err := calc.Supports(context.Background(), &finfocusv1.SupportsRequest{Resource: tt.desc})
			if err != nil {
				t.Fatalf("Supports() error = %v", err)
			}
			if supResp.GetSupported() {
				t.Fatal("Supports() = true, want false")
			}

			dryResp, err := calc.DryRun(context.Background(), &finfocusv1.DryRunRequest{Resource: tt.desc})
			if err != nil {
				t.Fatalf("DryRun() error = %v", err)
			}
			if dryResp.GetConfigurationValid() {
				t.Fatal("DryRun() configuration_valid = true, want false")
			}

			_, projErr := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: tt.desc,
			})
			if status.Code(projErr) != codes.InvalidArgument {
				t.Fatalf("GetProjectedCost() err = %v, want InvalidArgument", projErr)
			}

			_, specErr := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
				Resource: tt.desc,
			})
			if status.Code(specErr) != codes.InvalidArgument {
				t.Fatalf("GetPricingSpec() err = %v, want InvalidArgument", specErr)
			}
		})
	}
}

func loadAICRInputs(t *testing.T) map[string]any {
	t.Helper()
	var inputs map[string]any
	readRealJSON(t, filepath.Join(realPlanDir, aicrInputsFixture), &inputs)
	return inputs
}

func loadAICRVMItems(t *testing.T) []azureclient.PriceItem {
	t.Helper()
	d4s := loadRetailFixture(t, aksD4sFixturePath)
	h100 := loadRetailFixture(t, aksH100FixturePath)
	items := make([]azureclient.PriceItem, 0, len(d4s.Items)+len(h100.Items))
	items = append(items, d4s.Items...)
	items = append(items, h100.Items...)
	return items
}

func aicrDottedRequest(inputs map[string]any, sku string) *finfocusv1.GetProjectedCostRequest {
	tags := coreFlattenedTags(inputs)
	for key, val := range dottedTags(inputs) {
		if strings.HasPrefix(key, "tags.") {
			continue
		}
		if strings.Contains(val, pulumiUnknownValue) {
			continue
		}
		if _, exists := tags[key]; !exists {
			tags[key] = val
		}
	}
	return &finfocusv1.GetProjectedCostRequest{
		Resource: &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: aksNativeType,
			Region:       "eastus",
			Sku:          sku,
			Tags:         tags,
		},
	}
}

func aicrAttributesRequest(t *testing.T, inputs map[string]any, sku string) *finfocusv1.GetProjectedCostRequest {
	t.Helper()
	attrs, err := structpb.NewStruct(redactPreviewInputs(inputs))
	if err != nil {
		t.Fatalf("structpb.NewStruct() error = %v", err)
	}
	return &finfocusv1.GetProjectedCostRequest{
		Resource: &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: aksNativeType,
			Region:       "eastus",
			Sku:          sku,
			Attributes:   attrs,
		},
	}
}

func coreFlattenedTags(inputs map[string]any) map[string]string {
	tags := make(map[string]string, len(inputs))
	for key, val := range inputs {
		text := collapsedTagValue(val)
		if strings.Contains(text, pulumiUnknownValue) {
			continue
		}
		tags[key] = text
	}
	return tags
}

func cloneInputMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	maps.Copy(out, in)
	return out
}

func newAKSMultiSKUPricingCalc(
	t *testing.T,
	aksItems, vmItems []azureclient.PriceItem,
) (*Calculator, *aksCapturedFilters) {
	t.Helper()

	got := &aksCapturedFilters{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filter := r.URL.Query().Get("$filter")
		var items []azureclient.PriceItem
		switch {
		case strings.Contains(filter, "Azure Kubernetes Service"):
			got.aks = filter
			items = aksItems
		case strings.Contains(filter, "Virtual Machines"):
			got.vm = filter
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
	return NewCalculator(zerolog.Nop(), cached), got
}

func filterVMItemsBySKU(items []azureclient.PriceItem, filter string) []azureclient.PriceItem {
	const marker = "armSkuName eq '"
	idx := strings.Index(filter, marker)
	if idx < 0 {
		return items
	}
	rest := filter[idx+len(marker):]
	sku, _, ok := strings.Cut(rest, "'")
	if !ok {
		return items
	}
	matched := make([]azureclient.PriceItem, 0, len(items))
	for _, item := range items {
		if strings.EqualFold(item.ArmSkuName, sku) {
			matched = append(matched, item)
		}
	}
	return matched
}
