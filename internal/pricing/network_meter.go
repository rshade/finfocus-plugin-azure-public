package pricing

import (
	"context"
	"errors"
	"fmt"
	"strings"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const globalPriceRegion = "Global"

// fetchRegionalOrGlobal queries the resource's region first. When that page has
// no wanted row or returns NotFound, it queries the Global price region instead
// (unless region is already Global). Any other error is returned immediately.
// The returned string names the price region whose page was used.
func (c *Calculator) fetchRegionalOrGlobal(
	ctx context.Context,
	region string,
	queryFor func(priceRegion string) azureclient.PriceQuery,
	hasWanted func([]azureclient.PriceItem) bool,
	taskID string,
) (azureclient.CachedResult, string, error) {
	result, err := c.fetchPrices(ctx, queryFor(region), taskID)
	if err == nil && (hasWanted(result.Items) || strings.EqualFold(region, globalPriceRegion)) {
		return result, region, nil
	}
	if err != nil && status.Code(err) != codes.NotFound {
		return azureclient.CachedResult{}, "", err
	}
	if strings.EqualFold(region, globalPriceRegion) {
		if err != nil {
			return azureclient.CachedResult{}, "", err
		}
		return result, region, nil
	}
	global, globalErr := c.fetchPrices(ctx, queryFor(globalPriceRegion), taskID)
	if globalErr != nil {
		return azureclient.CachedResult{}, "", globalErr
	}
	return global, globalPriceRegion, nil
}

type exactMeterSpec struct {
	service     string
	product     string
	sku         string
	exactSKU    bool
	meter       string
	unit        string
	notFoundFor string
}

func selectExactMeter(items []azureclient.PriceItem, spec exactMeterSpec) (azureclient.PriceItem, error) {
	var chosen *azureclient.PriceItem
	for i := range items {
		item := items[i]
		if !exactMeterRowMatches(item, spec) || strings.TrimSpace(item.EffectiveEndDate) != "" {
			continue
		}
		if chosen != nil && (item.RetailPrice != chosen.RetailPrice || itemCurrency(item) != itemCurrency(*chosen)) {
			return azureclient.PriceItem{}, status.Errorf(
				codes.InvalidArgument,
				"ambiguous price for meter %s",
				spec.meter,
			)
		}
		chosen = &item
	}
	if chosen == nil {
		return azureclient.PriceItem{}, fmt.Errorf(
			"no %s price for meter %s: %w",
			spec.notFoundFor,
			spec.meter,
			azureclient.ErrNotFound,
		)
	}
	return *chosen, nil
}

func exactMeterRowMatches(item azureclient.PriceItem, spec exactMeterSpec) bool {
	if item.ServiceName != spec.service ||
		item.MeterName != spec.meter ||
		item.UnitOfMeasure != spec.unit ||
		item.Type != storagePriceTypeConsumption {
		return false
	}
	if spec.product != "" && item.ProductName != spec.product {
		return false
	}
	if spec.exactSKU {
		return item.SkuName == spec.sku
	}
	return strings.EqualFold(item.SkuName, spec.sku)
}

func pageHasMeterOrConflict(err error) bool {
	return err == nil || !errors.Is(err, azureclient.ErrNotFound)
}

func formatPriceLocation(region, priceRegion string) string {
	if !strings.EqualFold(region, priceRegion) {
		return region + " using " + priceRegion + " prices"
	}
	return region
}

func parseDataProcessedGB(tags map[string]string) (float64, bool, error) {
	raw := firstNonEmptyTag(tags, "data_processed_gb", "dataProcessedGb")
	if raw == "" {
		return 0, false, nil
	}
	gb, err := parseNonNegative("data_processed_gb", raw)
	if err != nil {
		return 0, false, err
	}
	return gb, true, nil
}

// declaredSKU is the descriptor Sku, then the Pulumi properties in keys, then
// the sku tag. A Pulumi unknown reads as not set at each step.
func declaredSKU(resource *finfocusv1.ResourceDescriptor, keys ...string) string {
	if sku := pulumiSKU(resource); sku != "" {
		return sku
	}
	return pulumiTag(resource.GetTags(), append(keys, tagSKU)...)
}
