package pricing

import (
	"context"
	"maps"
	"testing"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

const aksUnknownPoolMessage = "defaultNodePool is not known until apply"

// aksUnknownInputs is a cluster as FinFocus core sends it from a Terraform plan:
// a block with an unknown value is missing and named in the unknown list.
func aksUnknownInputs(t *testing.T, unknown []any, extra map[string]any) *structpb.Struct {
	t.Helper()

	inputs := map[string]any{
		"location": "westeurope", "skuTier": "Standard", terraformUnknownTag: unknown,
	}
	maps.Copy(inputs, extra)
	attrs, err := structpb.NewStruct(inputs)
	if err != nil {
		t.Fatalf("attributes: %v", err)
	}
	return attrs
}

func aksUnknownDescriptor(attrs *structpb.Struct) *finfocusv1.ResourceDescriptor {
	return &finfocusv1.ResourceDescriptor{
		Provider: "azure", ResourceType: aksPulumiType, Region: "westeurope", Attributes: attrs,
	}
}

func TestDescriptorRPCs_AKSDefaultNodePoolUnknown_IsRefused(t *testing.T) {
	t.Parallel()

	aksLoaded := loadRetailFixture(t, aksFixturePath)
	attrs := aksUnknownInputs(t, []any{"id", "defaultNodePool", "identity"}, nil)
	desc := aksUnknownDescriptor(attrs)
	ctx := context.Background()

	calls := map[string]func(*Calculator) error{
		"GetProjectedCost": func(calc *Calculator) error {
			_, err := calc.GetProjectedCost(ctx, &finfocusv1.GetProjectedCostRequest{Resource: desc})
			return err
		},
		"GetPricingSpec": func(calc *Calculator) error {
			_, err := calc.GetPricingSpec(ctx, &finfocusv1.GetPricingSpecRequest{Resource: desc})
			return err
		},
		"EstimateCost": func(calc *Calculator) error {
			_, err := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
				ResourceType: aksPulumiType, Attributes: attrs,
			})
			return err
		},
	}
	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, aksD4sV5Items())
			assertInvalidArgument(t, call(calc), aksUnknownPoolMessage)
		})
	}
}

func TestGetProjectedCost_AKSOtherUnknowns_StillPriced(t *testing.T) {
	t.Parallel()

	const controlPlane, node = 73.0, aksD4sV5LinuxHourly * 730
	aksLoaded := loadRetailFixture(t, aksFixturePath)
	pool := map[string]any{"name": "default", "vmSize": "Standard_D4s_v5", "nodeCount": 3}

	tests := []struct {
		name    string
		unknown []any
		extra   map[string]any
		want    float64
	}{
		{name: "another block unknown", unknown: []any{"id", "identity"}, want: controlPlane},
		{name: "a longer name", unknown: []any{"defaultNodePoolName"}, want: controlPlane},
		{
			name:    "a field inside a pool that did arrive",
			unknown: []any{"defaultNodePool.osSku"},
			extra:   map[string]any{"defaultNodePool": []any{pool}},
			want:    controlPlane + 3*node,
		},
		{
			name:    "pools from agentPoolProfiles",
			unknown: []any{"defaultNodePool"},
			extra: map[string]any{"agentPoolProfiles": []any{
				map[string]any{"name": "system", "vmSize": "Standard_D4s_v5", "count": 2},
			}},
			want: controlPlane + 2*node,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, aksLoaded.Items, aksD4sV5Items())
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: aksUnknownDescriptor(aksUnknownInputs(t, tt.unknown, tt.extra)),
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if got := resp.GetCostPerMonth(); got < tt.want-0.01 || got > tt.want+0.01 {
				t.Errorf("cost_per_month = %.2f, want %.2f", got, tt.want)
			}
		})
	}
}
