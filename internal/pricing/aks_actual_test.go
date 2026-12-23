package pricing

import (
	"context"
	"testing"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
)

func TestGetActualCost_AKSTagsWithoutTier_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	for _, resourceType := range []string{aksNativeType, aksPulumiType} {
		t.Run(resourceType, func(t *testing.T) {
			t.Parallel()

			calc, _ := newAKSMultiSKUPricingCalc(t, loadRetailFixture(t, aksFixturePath).Items, nil)
			_, err := calc.GetActualCost(context.Background(), &finfocusv1.GetActualCostRequest{
				ResourceId: "cluster",
				Tags: map[string]string{
					"provider":      "azure",
					"resource_type": resourceType,
					"region":        "eastus",
				},
			})
			assertInvalidArgument(t, err, "tier")
		})
	}
}

func TestVMOSWindows_OSTag_DoesNotChangeLinuxVM(t *testing.T) {
	t.Parallel()

	if vmOSWindows(&finfocusv1.ResourceDescriptor{
		ResourceType: "azure:compute/linuxVirtualMachine:LinuxVirtualMachine",
		Tags:         map[string]string{"os": "windows"},
	}) {
		t.Fatal("vmOSWindows() = true for a Linux VM with tag os=windows")
	}
}
