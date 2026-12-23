package pricing

import (
	"context"
	"strings"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"
	"google.golang.org/protobuf/proto"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const (
	aksLifecycleProduct     = "azure-kubernetes-service"
	aksKubernetesVersionTag = "kubernetesVersion"
)

type aksLifecycleInput struct {
	tierLabel      string
	region         string
	currency       string
	standardTotal  float64
	nodePoolsTotal float64
	aksItems       []azureclient.PriceItem
	taskID         string
}

// aksSupportLifecycle builds the advisory AKS support lifecycle when the
// cluster declares kubernetesVersion. No dates or current phase are set; a
// separate lifecycle source supplies dates that core merges in.
func (c *Calculator) aksSupportLifecycle(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	in aksLifecycleInput,
) *finfocusv1.SupportLifecycle {
	version := pulumiTag(resource.GetTags(), aksKubernetesVersionTag)
	if version == "" {
		return nil
	}
	if err := plugintesting.ValidateSupportLifecycle(&finfocusv1.SupportLifecycle{
		Product: aksLifecycleProduct,
		Version: version,
	}); err != nil {
		c.logger.Debug().Err(err).Msg("skipping invalid aks support lifecycle version")
		return nil
	}

	var extendedCost *float64
	switch in.tierLabel {
	case aksLabelPremium, aksLabelLTS:
		extendedCost = proto.Float64(in.standardTotal)
	case aksLabelStandard:
		extendedCost = aksExtendedMonthlyCost(in.aksItems, in.currency, in.nodePoolsTotal)
	case aksLabelFree:
		items := c.fetchAdvisory(ctx, azureclient.PriceQuery{
			ArmRegionName: in.region,
			ServiceName:   aksServiceName,
			CurrencyCode:  in.currency,
		}, in.taskID)
		extendedCost = aksExtendedMonthlyCost(items, in.currency, in.nodePoolsTotal)
	}

	lifecycle := &finfocusv1.SupportLifecycle{
		Product: aksLifecycleProduct,
		Version: version,
		Phases: []*finfocusv1.SupportPhaseWindow{
			{
				Phase:       finfocusv1.SupportPhase_SUPPORT_PHASE_STANDARD,
				MonthlyCost: proto.Float64(in.standardTotal),
			},
			{
				Phase:       finfocusv1.SupportPhase_SUPPORT_PHASE_EXTENDED,
				MonthlyCost: extendedCost,
			},
		},
	}
	if err := plugintesting.ValidateSupportLifecycle(lifecycle); err != nil {
		c.logger.Debug().Err(err).Msg("dropping invalid aks support lifecycle")
		return nil
	}
	return lifecycle
}

func aksExtendedMonthlyCost(
	items []azureclient.PriceItem,
	currency string,
	nodePoolsTotal float64,
) *float64 {
	if len(items) == 0 {
		return nil
	}
	item, err := selectAKSControlPlane(items, aksMeterLTS)
	if err != nil {
		return nil
	}
	if !positiveFinite(item.RetailPrice) {
		return nil
	}
	if !strings.EqualFold(itemCurrency(item), currency) {
		return nil
	}
	monthly := item.RetailPrice*pluginsdk.HoursPerMonth + nodePoolsTotal
	if !positiveFinite(monthly) {
		return nil
	}
	return proto.Float64(monthly)
}
