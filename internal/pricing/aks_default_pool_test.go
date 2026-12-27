package pricing

import (
	"context"
	"maps"
	"math"
	"strings"
	"testing"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

// Live westeurope prices for Standard_D4s_v5, queried 2026-12-27.
const (
	aksD4sV5LinuxHourly   = 0.23
	aksD4sV5WindowsHourly = 0.414
	aksD4sV5SpotHourly    = 0.042504
)

func aksD4sV5Items() []azureclient.PriceItem {
	row := func(product, sku string, price float64) azureclient.PriceItem {
		return azureclient.PriceItem{
			ArmRegionName: "westeurope",
			ArmSkuName:    "Standard_D4s_v5",
			CurrencyCode:  "USD",
			MeterName:     strings.TrimPrefix(strings.ReplaceAll(sku, "_", " "), "Standard "),
			ProductName:   product,
			RetailPrice:   price,
			ServiceName:   "Virtual Machines",
			SkuName:       sku,
			Type:          "Consumption",
			UnitOfMeasure: "1 Hour",
		}
	}
	return []azureclient.PriceItem{
		row("Virtual Machines Dsv5 Series Windows", "Standard_D4s_v5", aksD4sV5WindowsHourly),
		row("Virtual Machines Dsv5 Series", "Standard_D4s_v5 Spot", aksD4sV5SpotHourly),
		row("Virtual Machines Dsv5 Series", "Standard_D4s_v5", aksD4sV5LinuxHourly),
	}
}

// aksDefaultPoolInputs lists the forms a default node pool arrives in: the
// Pulumi object and the Terraform one-item list, each as attributes and as
// dotted tags.
func aksDefaultPoolInputs(
	t *testing.T,
	pool, cluster map[string]any,
) map[string]*finfocusv1.ResourceDescriptor {
	t.Helper()

	out := make(map[string]*finfocusv1.ResourceDescriptor)
	for shape, value := range map[string]any{"pulumi": pool, "terraform": []any{pool}} {
		inputs := map[string]any{"skuTier": "Standard", aksDefaultNodePoolTag: value}
		maps.Copy(inputs, cluster)
		attrs, err := structpb.NewStruct(inputs)
		if err != nil {
			t.Fatalf("attributes: %v", err)
		}
		out[shape+"/attributes"] = &finfocusv1.ResourceDescriptor{
			Provider: "azure", ResourceType: aksPulumiType, Region: "westeurope", Attributes: attrs,
		}
		tags := dottedTags(inputs)
		maps.Copy(tags, coreFlattenedTags(inputs))
		out[shape+"/dotted"] = &finfocusv1.ResourceDescriptor{
			Provider: "azure", ResourceType: aksPulumiType, Region: "westeurope", Tags: tags,
		}
	}
	return out
}

func TestGetProjectedCost_AKSDefaultNodePool_PricesNodes(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)
	controlHourly := requireOpenAKSMeter(t, aksLoaded.Items, aksStandardMeter).RetailPrice

	tests := []struct {
		name       string
		pool       map[string]any
		cluster    map[string]any
		wantKey    string
		wantHourly float64
		wantNote   string
	}{
		{
			name:       "node count",
			pool:       map[string]any{"name": "system", "vmSize": "Standard_D4s_v5", "nodeCount": 3},
			wantKey:    "node_pool_system",
			wantHourly: 3 * aksD4sV5LinuxHourly,
		},
		{
			name:       "unnamed pool without a count is one node",
			pool:       map[string]any{"vmSize": "Standard_D4s_v5"},
			wantKey:    "node_pool_default",
			wantHourly: aksD4sV5LinuxHourly,
			wantNote:   "pool default count not set; priced at Azure's default of 1 node",
		},
		{
			name: "autoscaled without a count uses minCount",
			pool: map[string]any{
				"name": "default", "vmSize": "Standard_D4s_v5",
				"autoScalingEnabled": true, "minCount": 2, "maxCount": 5,
			},
			wantKey:    "node_pool_default",
			wantHourly: 2 * aksD4sV5LinuxHourly,
			wantNote:   "pool default autoscales 2-5 nodes; priced at 2",
		},
		{
			name: "older autoscaling name",
			pool: map[string]any{
				"name": "default", "vmSize": "Standard_D4s_v5",
				"enableAutoScaling": true, "minCount": 2, "maxCount": 5,
			},
			wantKey:    "node_pool_default",
			wantHourly: 2 * aksD4sV5LinuxHourly,
			wantNote:   "pool default autoscales 2-5 nodes; priced at 2",
		},
		{
			name: "count wins over minCount",
			pool: map[string]any{
				"name": "default", "vmSize": "Standard_D4s_v5", "nodeCount": 4,
				"autoScalingEnabled": true, "minCount": 2, "maxCount": 5,
			},
			wantKey:    "node_pool_default",
			wantHourly: 4 * aksD4sV5LinuxHourly,
			wantNote:   "pool default autoscales 2-5 nodes; priced at 4",
		},
		{
			name: "zero count is unset",
			pool: map[string]any{
				"name": "default", "vmSize": "Standard_D4s_v5", "nodeCount": 0,
				"autoScalingEnabled": true, "minCount": 2, "maxCount": 0,
			},
			wantKey:    "node_pool_default",
			wantHourly: 2 * aksD4sV5LinuxHourly,
			wantNote:   "pool default autoscales from 2 nodes; priced at 2",
		},
		{
			name: "zero minimum is unset",
			pool: map[string]any{
				"name": "default", "vmSize": "Standard_D4s_v5", "nodeCount": 0,
				"autoScalingEnabled": true, "minCount": 0, "maxCount": 5,
			},
			wantKey:    "node_pool_default",
			wantHourly: aksD4sV5LinuxHourly,
			wantNote:   "pool default autoscales up to 5 nodes; priced at 1",
		},
		{
			name: "zero range without autoscaling",
			pool: map[string]any{
				"name": "default", "vmSize": "Standard_D4s_v5", "nodeCount": 2, "osSku": "",
				"autoScalingEnabled": false, "minCount": 0, "maxCount": 0,
			},
			wantKey:    "node_pool_default",
			wantHourly: 2 * aksD4sV5LinuxHourly,
		},
		{
			name: "Linux osSku",
			pool: map[string]any{
				"name": "default", "vmSize": "Standard_D4s_v5", "nodeCount": 1, "osSku": "AzureLinux3",
			},
			wantKey:    "node_pool_default",
			wantHourly: aksD4sV5LinuxHourly,
		},
		{
			name: "Windows osSku",
			pool: map[string]any{
				"name": "default", "vmSize": "Standard_D4s_v5", "nodeCount": 1, "osSku": "Windows2022",
			},
			wantKey:    "node_pool_default",
			wantHourly: aksD4sV5WindowsHourly,
		},
		{
			name:       "cluster priority does not reach the nodes",
			pool:       map[string]any{"name": "default", "vmSize": "Standard_D4s_v5", "nodeCount": 1},
			cluster:    map[string]any{"priority": "Spot"},
			wantKey:    "node_pool_default",
			wantHourly: aksD4sV5LinuxHourly,
		},
	}

	for _, tt := range tests {
		for form, desc := range aksDefaultPoolInputs(t, tt.pool, tt.cluster) {
			t.Run(tt.name+"/"+form, func(t *testing.T) {
				t.Parallel()

				calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, aksD4sV5Items())
				resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
					Resource: desc,
				})
				if err != nil {
					t.Fatalf("GetProjectedCost() error = %v", err)
				}
				assertAKSQuote(t, resp, controlHourly, map[string]float64{
					aksComponentControl: controlHourly * pluginsdk.HoursPerMonth,
					tt.wantKey:          tt.wantHourly * pluginsdk.HoursPerMonth,
				})
				detail := resp.GetBillingDetail()
				if !strings.Contains(detail, tt.wantNote) {
					t.Errorf("billing_detail = %q, want %q", detail, tt.wantNote)
				}
				if tt.wantNote == "" && strings.Contains(detail, "priced at") {
					t.Errorf("billing_detail = %q has an unexpected count note", detail)
				}
			})
		}
	}
}

func TestGetProjectedCost_AKSDefaultNodePoolWithOtherSource_IsIgnored(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)
	pool := map[string]any{"name": "default", "vmSize": "Standard_D4s_v5", "nodeCount": 3}

	tests := map[string]map[string]any{
		"node_pool tags": {
			"node_pool_1_name": "other", "node_pool_1_sku": "Standard_D4s_v5", "node_pool_1_count": 1,
		},
		"agentPoolProfiles": {
			"agentPoolProfiles": []any{map[string]any{"name": "other", "vmSize": "Standard_D4s_v5", "count": 1}},
		},
	}
	for name, cluster := range tests {
		for form, desc := range aksDefaultPoolInputs(t, pool, cluster) {
			t.Run(name+"/"+form, func(t *testing.T) {
				t.Parallel()

				calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, aksD4sV5Items())
				resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
					Resource: desc,
				})
				if err != nil {
					t.Fatalf("GetProjectedCost() error = %v", err)
				}
				breakdown := resp.GetCostBreakdown()
				want := aksD4sV5LinuxHourly * pluginsdk.HoursPerMonth
				if len(breakdown) != 2 || math.Abs(breakdown["node_pool_other"]-want) > 1e-6 {
					t.Errorf("breakdown = %v, want control_plane and node_pool_other %v", breakdown, want)
				}
			})
		}
	}
}

func TestGetProjectedCost_AKSDefaultNodePoolInvalid_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)

	tests := []struct {
		name string
		tags map[string]string
		want string
	}{
		{
			name: "collapsed name only",
			tags: map[string]string{"defaultNodePool": "system"},
			want: "missing defaultNodePool.vmSize",
		},
		{
			name: "unknown size",
			tags: map[string]string{
				"defaultNodePool": "system", "defaultNodePool.vmSize": pulumiUnknownValue,
				"defaultNodePool.nodeCount": "3",
			},
			want: "missing defaultNodePool.vmSize",
		},
		{
			name: "Terraform list without a size",
			tags: map[string]string{"defaultNodePool": "system", "defaultNodePool.0.nodeCount": "3"},
			want: "missing defaultNodePool.0.vmSize",
		},
		{
			name: "fractional count",
			tags: map[string]string{
				"defaultNodePool.vmSize": "Standard_D4s_v5", "defaultNodePool.nodeCount": "1.5",
			},
			want: "invalid defaultNodePool.nodeCount",
		},
		{
			name: "negative minimum",
			tags: map[string]string{
				"defaultNodePool.0.vmSize": "Standard_D4s_v5", "defaultNodePool.0.minCount": "-1",
			},
			want: "invalid defaultNodePool.0.minCount",
		},
		{
			name: "fractional maximum",
			tags: map[string]string{
				"defaultNodePool.vmSize": "Standard_D4s_v5", "defaultNodePool.maxCount": "2.5",
			},
			want: "invalid defaultNodePool.maxCount",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, aksD4sV5Items())
			_, err := calc.GetProjectedCost(context.Background(), aksRequest(aksPulumiType, "Standard", tt.tags))
			assertInvalidArgument(t, err, tt.want)
		})
	}

	// The unknown values are dropped from attributes, but the fields the
	// provider fills in still show that the pool is there.
	unknown := map[string]any{
		"name": pulumiUnknownValue, "vmSize": pulumiUnknownValue, "type": "VirtualMachineScaleSets",
	}
	for form, desc := range aksDefaultPoolInputs(t, unknown, nil) {
		t.Run("unknown name and size/"+form, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, aksD4sV5Items())
			_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{Resource: desc})
			assertInvalidArgument(t, err, "vmSize")
		})
	}
}

func TestGetPricingSpec_AKSDefaultNodePool_NamesNodeCount(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)
	pool := map[string]any{"name": "default", "vmSize": "Standard_D4s_v5", "nodeCount": 3}

	for form, desc := range aksDefaultPoolInputs(t, pool, nil) {
		t.Run(form, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, aksD4sV5Items())
			resp, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{Resource: desc})
			if err != nil {
				t.Fatalf("GetPricingSpec() error = %v", err)
			}
			hints := resp.GetSpec().GetMetricHints()
			if !hasHint(hints, "defaultNodePool.nodeCount") || hasHint(hints, "agentPoolProfiles.N.count") {
				t.Errorf("metric_hints = %v, want only defaultNodePool.nodeCount as the pool input", hints)
			}
		})
	}
}
