package pricing

import (
	"math"
	"strings"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

// licenseCosts holds advisory license-model pricing for a quote.
// A nil price pointer means the price for that model is absent; a pointer to
// zero is a real zero cost (for example, a scale set with zero instances).
type licenseCosts struct {
	model    finfocusv1.LicenseModel
	included *float64
	byol     *float64
}

func (l licenseCosts) hasFields() bool {
	return l.model != finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED ||
		l.included != nil ||
		l.byol != nil
}

func (l licenseCosts) projectedOption() pluginsdk.GetProjectedCostResponseOption {
	return pluginsdk.WithProjectedCostLicense(l.model, l.included, l.byol, "", "", "")
}

func (l licenseCosts) estimateOption() pluginsdk.EstimateCostResponseOption {
	return pluginsdk.WithEstimateLicense(l.model, l.included, l.byol, "", "", "")
}

// vmLicenseCosts derives license-included and bring-your-own monthly costs for
// a Windows VM from the already-fetched price page. Linux guests leave all
// fields unset. Missing or non-positive rows leave their price nil.
func vmLicenseCosts(
	items []azureclient.PriceItem,
	spot, windows, hybrid bool,
	count int,
	currency string,
) licenseCosts {
	if !windows {
		return licenseCosts{}
	}
	model := finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED
	if hybrid {
		model = finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN
	}
	return licenseCosts{
		model:    model,
		included: vmLicenseRowMonthly(items, spot, true, count, currency),
		byol:     vmLicenseRowMonthly(items, spot, false, count, currency),
	}
}

func vmLicenseRowMonthly(
	items []azureclient.PriceItem,
	spot, windows bool,
	count int,
	currency string,
) *float64 {
	item, err := selectVMProduct(items, spot, windows)
	if err != nil {
		return nil
	}
	unit, itemCurrency, err := unitPriceAndCurrency([]azureclient.PriceItem{item})
	if err != nil || !positiveFinite(unit) {
		return nil
	}
	if !strings.EqualFold(itemCurrency, currency) {
		return nil
	}
	monthly := unit * pluginsdk.HoursPerMonth * float64(count)
	return &monthly
}

func positiveFinite(value float64) bool {
	return value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}
