package pricing

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const (
	globalPriceRegion  = "Global"
	tagDataProcessedGB = "data_processed_gb"
	tagLocation        = "location"
	tagSizeGBCamel     = "sizeGb"
)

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
	now := time.Now()
	var chosen *azureclient.PriceItem
	for i := range items {
		item := items[i]
		if !exactMeterRowMatches(item, spec) || !item.InForce(now) {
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
	raw := firstNonEmptyTag(tags, tagDataProcessedGB, "dataProcessedGb")
	if raw == "" {
		return 0, false, nil
	}
	gb, err := parseNonNegative(tagDataProcessedGB, raw)
	if err != nil {
		return 0, false, err
	}
	return gb, true, nil
}

// declaredSKU is the descriptor Sku, then the Pulumi properties in keys, then
// the sku tag. A Pulumi unknown reads as not set at each step. EstimateCost sets
// Sku to the text of a whole sku object ("map[...]"), so its fields win.
func declaredSKU(resource *finfocusv1.ResourceDescriptor, keys ...string) string {
	if sku := pulumiSKU(resource); sku != "" && !strings.HasPrefix(sku, "map[") {
		return sku
	}
	return pulumiTag(resource.GetTags(), append(keys, tagSKU)...)
}

type networkAddonSpec struct {
	component  string
	meter      exactMeterSpec
	multiplier float64
}

type networkHourlyQuoteSpec struct {
	serviceLabel     string
	skuLabel         string
	primaryComponent string
	primaryMeter     exactMeterSpec
	addon            *networkAddonSpec
	detail           string
}

func (c *Calculator) fetchNetworkProductPage(
	ctx context.Context,
	region, currency, service, product string,
	primary exactMeterSpec,
	taskID string,
) (azureclient.CachedResult, string, error) {
	return c.fetchRegionalOrGlobal(
		ctx,
		region,
		func(priceRegion string) azureclient.PriceQuery {
			return azureclient.PriceQuery{
				ArmRegionName: priceRegion,
				ServiceName:   service,
				ProductName:   product,
				CurrencyCode:  currency,
			}
		},
		func(items []azureclient.PriceItem) bool {
			_, err := selectExactMeter(items, primary)
			return pageHasMeterOrConflict(err)
		},
		taskID,
	)
}

func buildNetworkHourlyQuote(
	resource *finfocusv1.ResourceDescriptor,
	page azureclient.CachedResult,
	spec networkHourlyQuoteSpec,
) (monthlyQuote, error) {
	primary, err := selectExactMeter(page.Items, spec.primaryMeter)
	if err != nil {
		return monthlyQuote{}, loadBalancerStatus(err)
	}
	primaryMonthly := primary.RetailPrice * pluginsdk.HoursPerMonth
	components := map[string]float64{spec.primaryComponent: primaryMonthly}
	meters := []quoteMeter{{
		key:   spec.primaryComponent,
		price: primary.RetailPrice,
		unit:  primary.UnitOfMeasure,
	}}
	monthly := primaryMonthly

	if spec.addon != nil && spec.addon.multiplier > 0 {
		addonItem, addonErr := selectExactMeter(page.Items, spec.addon.meter)
		if addonErr != nil {
			return monthlyQuote{}, loadBalancerStatus(addonErr)
		}
		if itemCurrency(addonItem) != itemCurrency(primary) {
			return monthlyQuote{}, status.Errorf(
				codes.InvalidArgument,
				"%s meters use different currencies",
				spec.serviceLabel,
			)
		}
		addonMonthly := spec.addon.multiplier * addonItem.RetailPrice
		components[spec.addon.component] = addonMonthly
		meters = append(meters, quoteMeter{
			key:   spec.addon.component,
			price: addonItem.RetailPrice,
			unit:  addonItem.UnitOfMeasure,
		})
		monthly += addonMonthly
	}

	quote := meterQuote(
		resource,
		spec.skuLabel,
		itemCurrency(primary),
		spec.detail,
		monthly,
		page.ExpiresAt,
		components,
	)
	quote.unitPrice = primary.RetailPrice
	quote.meters = meters
	return quote, nil
}

func requireRegionAndField(region, value, fieldName string) error {
	var missing []string
	if region == "" {
		missing = append(missing, missingFieldRegion)
	}
	if value == "" && fieldName != "" {
		missing = append(missing, fieldName)
	}
	if len(missing) > 0 {
		return missingFieldsError(missing)
	}
	return nil
}

func parseBoundedInt(name, raw string, limit int) (int, error) {
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 || value > limit {
		return 0, status.Errorf(
			codes.InvalidArgument,
			"invalid %s %q; must be an integer from 0 to %d",
			name,
			raw,
			limit,
		)
	}
	return value, nil
}

// refuseUnknownEstimateInputs rejects an EstimateCost request whose price depends
// on a value Pulumi does not know yet. The shared resolvers read such a value as
// not set and would price a default. Inputs the kind does not read are ignored.
func refuseUnknownEstimateInputs(kind string, attributes *structpb.Struct) error {
	kindInputs := unknownEstimateFields(kind)
	if kindInputs == nil {
		return nil
	}
	names := append([]string{tagLocation, missingFieldRegion}, estimateSKUNames()...)
	names = append(names, "sku.name")
	for _, name := range append(names, kindInputs...) {
		if strings.Contains(attributeText(attributes, name), pulumiUnknownValue) {
			return status.Errorf(codes.InvalidArgument, "%s is not known yet, so the cost cannot be estimated", name)
		}
	}
	return nil
}

const (
	networkTagSKUTier     = "sku.tier"
	networkTagSKUTierFlat = "skuTier"
)

// unknownEstimateFields lists the inputs, beyond region and SKU, that the quote of a
// kind reads. It is nil for a kind whose estimate has no unknown-input check.
func unknownEstimateFields(kind string) []string {
	switch kind {
	case kindNATGateway:
		return []string{"skuName", tagDataProcessedGB, "dataProcessedGb"}
	case kindPublicIP:
		return []string{
			networkTagSKUTier, networkTagSKUTierFlat, "publicIPAllocationMethod",
			"allocationMethod", "publicIPAddressVersion", "ipVersion",
		}
	case kindAppGateway:
		return []string{networkTagSKUTier, skuCapacityTag, appGatewayTagMinCapacity}
	case kindFirewall:
		return []string{
			"skuName", networkTagSKUTierFlat, networkTagSKUTier, firewallFieldTier,
			tagDataProcessedGB, "dataProcessedGb",
		}
	case kindBastion:
		return []string{bastionTagScaleUnits, "scale_units"}
	case kindVPNGateway:
		return []string{"gatewayType", "type"}
	case kindPostgreSQLFlex, kindMySQLFlex:
		return []string{
			flexTagSKUName, flexTagSKUDotTier,
			"storage", "storage.storageSizeGB", "storage.sizeGb", "storage.type", "storageMb",
			tagSizeGB, tagSizeGBCamel,
			"highAvailability", flexTagHAMode,
		}
	case kindRedisCache:
		return []string{
			redisTagSKUName, redisTagFamily, redisTagSKUDotFamily, redisTagCapacity, skuCapacityTag,
			redisTagShardCount, redisTagShardCountSnake, redisTagReplicasPrimary, redisTagReplicasMaster,
		}
	case kindManagedRedis:
		return []string{redisTagSKUName, managedRedisTagHAEnabled, managedRedisTagHA}
	case kindContainerRegistry:
		return []string{tagSizeGB, tagSizeGBCamel}
	case kindAIDeployment:
		return []string{
			skuCapacityTag, aiDeploymentTagCapacity, aiDeploymentTagModel, aiDeploymentTagModelFormat,
			aiDeploymentTagProperties, aiDeploymentTagPropertiesModel, aiDeploymentTagPropertiesModelFormat,
		}
	default:
		return nil
	}
}

func attributeText(attributes *structpb.Struct, name string) string {
	fields := attributes.GetFields()
	if value, ok := fields[name]; ok {
		return value.GetStringValue()
	}
	if !strings.Contains(name, ".") {
		return ""
	}
	current := attributes
	for segment := range strings.SplitSeq(name, ".") {
		value := current.GetFields()[segment]
		if value == nil {
			return ""
		}
		if text := value.GetStringValue(); text != "" {
			return text
		}
		if entries := value.GetListValue().GetValues(); len(entries) == 1 && isSingleBlock(segment) {
			value = entries[0]
		}
		current = value.GetStructValue()
		if current == nil {
			return ""
		}
	}
	return ""
}
