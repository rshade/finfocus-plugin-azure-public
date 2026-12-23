package pricing

import (
	"context"
	"fmt"
	"strings"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const (
	kindManagedRedis = "managedredis"

	managedRedisSegment          = "cache/managedredis"
	canonicalManagedRedis        = "cache/ManagedRedis"
	classicManagedRedisLower     = "azure:managedredis/managedredis:managedredis"
	nativeManagedRedisCacheLower = "azure-native:cache:redisenterprise"
	nativeManagedRedisEntLower   = "azure-native:redisenterprise:redisenterprise"

	managedRedisTierBalanced = "Balanced"
	managedRedisTierMemory   = "MemoryOptimized"
	managedRedisTierCompute  = "ComputeOptimized"
	managedRedisTierFlash    = "FlashOptimized"

	managedRedisProductBalanced = "Azure Managed Redis - Balanced"
	managedRedisProductMemory   = "Azure Managed Redis - Memory Optimized"
	managedRedisProductCompute  = "Azure Managed Redis - Compute Optimized"
	managedRedisProductFlash    = "Azure Managed Redis - Flash Optimized"

	managedRedisTagHAEnabled = "highAvailabilityEnabled"
	managedRedisTagHA        = "highAvailability"
	managedRedisHAEnabled    = "Enabled"
	managedRedisHADisabled   = "Disabled"

	managedRedisHANodes = 2
)

type managedRedisSpec struct {
	tier        string
	size        string
	fullSKU     string
	product     string
	haEnabled   bool
	haDefaulted bool
}

func (c *Calculator) quoteManagedRedis(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID string,
) (monthlyQuote, error) {
	spec, err := resolveManagedRedisSpec(resource)
	if err != nil {
		return monthlyQuote{}, err
	}
	region := descriptorRegion(resource)
	if reqErr := requireRegionAndField(region, spec.fullSKU, tagSKU); reqErr != nil {
		return monthlyQuote{}, reqErr
	}

	page, err := c.fetchPrices(ctx, azureclient.PriceQuery{
		ArmRegionName: region,
		ServiceName:   redisServiceName,
		ProductName:   spec.product,
		CurrencyCode:  descriptorCurrency(resource),
	}, taskID)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return monthlyQuote{}, status.Errorf(
				codes.NotFound,
				"no Azure Managed Redis price for %s in %s",
				spec.fullSKU,
				region,
			)
		}
		return monthlyQuote{}, err
	}

	return buildManagedRedisQuote(resource, region, spec, page)
}

func buildManagedRedisQuote(
	resource *finfocusv1.ResourceDescriptor,
	region string,
	spec managedRedisSpec,
	page azureclient.CachedResult,
) (monthlyQuote, error) {
	nodeItem, err := selectExactMeter(page.Items, exactMeterSpec{
		service:     redisServiceName,
		product:     spec.product,
		sku:         spec.size,
		exactSKU:    true,
		meter:       spec.size + " Cache Instance",
		unit:        appServiceUnitHour,
		notFoundFor: fmt.Sprintf("Azure Managed Redis %s in %s", spec.fullSKU, region),
	})
	if err != nil {
		return monthlyQuote{}, loadBalancerStatus(err)
	}

	nodeMonthly := nodeItem.RetailPrice * pluginsdk.HoursPerMonth
	components := map[string]float64{breakdownCompute: nodeMonthly}
	meters := []quoteMeter{{
		key:   breakdownCompute,
		price: nodeItem.RetailPrice,
		unit:  nodeItem.UnitOfMeasure,
	}}
	unitPrice := nodeItem.RetailPrice
	monthly := nodeMonthly

	if spec.haEnabled {
		components[flexComponentHA] = nodeMonthly
		meters = append(meters, quoteMeter{
			key:   flexComponentHA,
			price: nodeItem.RetailPrice,
			unit:  nodeItem.UnitOfMeasure,
		})
		unitPrice = managedRedisHANodes * nodeItem.RetailPrice
		monthly = nodeMonthly + nodeMonthly
	}

	quote := meterQuote(
		resource,
		spec.fullSKU,
		itemCurrency(nodeItem),
		managedRedisBillingDetail(region, spec),
		monthly,
		page.ExpiresAt,
		components,
	)
	quote.unitPrice = unitPrice
	quote.meters = meters
	quote.specRateFromUnitPrice = true
	return quote, nil
}

func resolveManagedRedisSpec(resource *finfocusv1.ResourceDescriptor) (managedRedisSpec, error) {
	haEnabled, haDefaulted, err := parseManagedRedisHA(resource.GetTags())
	if err != nil {
		return managedRedisSpec{}, err
	}
	rawSKU := managedRedisRawSKU(resource)
	if rawSKU == "" {
		return managedRedisSpec{haEnabled: haEnabled, haDefaulted: haDefaulted}, nil
	}
	spec, err := parseManagedRedisSKU(rawSKU)
	if err != nil {
		return managedRedisSpec{}, err
	}
	spec.haEnabled = haEnabled
	spec.haDefaulted = haDefaulted
	return spec, nil
}

func managedRedisRawSKU(resource *finfocusv1.ResourceDescriptor) string {
	raw := declaredSKU(resource, redisTagSKUName, redisTagSKUDotName)
	if strings.HasPrefix(raw, "map[") {
		return ""
	}
	tags := resource.GetTags()
	if raw != "" && pulumiTag(tags, redisTagSKUName, redisTagSKUDotName) == "" && hasTagWithPrefix(tags, "sku.") {
		// Native attributes {"sku": {"capacity": 2}} with no name collapse into tags["sku"].
		if strings.EqualFold(raw, pulumiTag(tags, tagSKU)) &&
			strings.EqualFold(raw, pulumiTag(tags, skuCapacityTag)) {
			return ""
		}
	}
	return raw
}

func parseManagedRedisSKU(rawSKU string) (managedRedisSpec, error) {
	trimmed := strings.TrimSpace(rawSKU)
	parts := strings.Split(trimmed, "_")
	if len(parts) != redisSplitParts {
		return managedRedisSpec{}, status.Errorf(
			codes.InvalidArgument,
			"unsupported Azure Managed Redis sku %q",
			rawSKU,
		)
	}
	tierPart, sizePart := parts[0], parts[1]
	lowerTier := strings.ToLower(tierPart)
	if lowerTier == "enterprise" || lowerTier == "enterpriseflash" {
		return managedRedisSpec{}, status.Errorf(
			codes.InvalidArgument,
			"Azure Managed Redis Enterprise tiers (%q) are not priced",
			rawSKU,
		)
	}

	canonicalTier, product, expectedLetter, ok := managedRedisTierMeta(lowerTier)
	if !ok {
		return managedRedisSpec{}, status.Errorf(
			codes.InvalidArgument,
			"unsupported Azure Managed Redis sku %q",
			rawSKU,
		)
	}
	letter, digits, ok := splitManagedRedisSize(sizePart)
	if !ok {
		return managedRedisSpec{}, status.Errorf(
			codes.InvalidArgument,
			"unsupported Azure Managed Redis sku %q",
			rawSKU,
		)
	}
	if letter != expectedLetter {
		return managedRedisSpec{}, status.Errorf(
			codes.InvalidArgument,
			"Azure Managed Redis sku %q size letter %c disagrees with tier %s (expected %c)",
			rawSKU,
			letter,
			canonicalTier,
			expectedLetter,
		)
	}
	size := string(expectedLetter) + digits
	return managedRedisSpec{
		tier:    canonicalTier,
		size:    size,
		fullSKU: canonicalTier + "_" + size,
		product: product,
	}, nil
}

func managedRedisTierMeta(lowerTier string) (string, string, byte, bool) {
	switch lowerTier {
	case strings.ToLower(managedRedisTierBalanced):
		return managedRedisTierBalanced, managedRedisProductBalanced, 'B', true
	case strings.ToLower(managedRedisTierMemory):
		return managedRedisTierMemory, managedRedisProductMemory, 'M', true
	case strings.ToLower(managedRedisTierCompute):
		return managedRedisTierCompute, managedRedisProductCompute, 'X', true
	case strings.ToLower(managedRedisTierFlash):
		return managedRedisTierFlash, managedRedisProductFlash, 'A', true
	default:
		return "", "", 0, false
	}
}

func splitManagedRedisSize(sizePart string) (byte, string, bool) {
	if len(sizePart) < redisSplitParts || !isASCIILetter(sizePart[0]) {
		return 0, "", false
	}
	digits := sizePart[1:]
	if len(digits) > 1 && digits[0] == '0' {
		return 0, "", false
	}
	for i := range len(digits) {
		if !isASCIIDigit(digits[i]) {
			return 0, "", false
		}
	}
	letter := strings.ToUpper(sizePart[:1])[0]
	return letter, digits, true
}

func parseManagedRedisHA(tags map[string]string) (bool, bool, error) {
	rawClassic := pulumiTag(tags, managedRedisTagHAEnabled)
	rawNative := pulumiTag(tags, managedRedisTagHA)

	var classicVal, nativeVal bool
	if rawClassic != "" {
		switch strings.ToLower(rawClassic) {
		case "true":
			classicVal = true
		case "false":
			classicVal = false
		default:
			return false, false, status.Errorf(
				codes.InvalidArgument,
				"invalid Azure Managed Redis %s %q; accepted values are true, false",
				managedRedisTagHAEnabled,
				rawClassic,
			)
		}
	}
	if rawNative != "" {
		switch {
		case strings.EqualFold(rawNative, managedRedisHAEnabled):
			nativeVal = true
		case strings.EqualFold(rawNative, managedRedisHADisabled):
			nativeVal = false
		default:
			return false, false, status.Errorf(
				codes.InvalidArgument,
				"invalid Azure Managed Redis %s %q; accepted values are Enabled, Disabled",
				managedRedisTagHA,
				rawNative,
			)
		}
	}
	if rawClassic != "" && rawNative != "" && classicVal != nativeVal {
		return false, false, status.Errorf(
			codes.InvalidArgument,
			"Azure Managed Redis %s (%s) disagrees with %s (%s)",
			managedRedisTagHAEnabled,
			rawClassic,
			managedRedisTagHA,
			rawNative,
		)
	}
	if rawClassic != "" {
		return classicVal, false, nil
	}
	if rawNative != "" {
		return nativeVal, false, nil
	}
	return true, true, nil
}

func managedRedisProductForSKU(sku string) string {
	tier, _, ok := strings.Cut(sku, "_")
	if !ok {
		return ""
	}
	_, product, _, _ := managedRedisTierMeta(strings.ToLower(tier))
	return product
}

func managedRedisBillingDetail(region string, spec managedRedisSpec) string {
	if !spec.haEnabled {
		return fmt.Sprintf(
			"Azure Managed Redis %s in %s: 1 node (high availability disabled).",
			spec.fullSKU,
			region,
		)
	}
	if spec.haDefaulted {
		return fmt.Sprintf(
			"Azure Managed Redis %s in %s: 2 nodes (high availability not set; default of 2 nodes priced).",
			spec.fullSKU,
			region,
		)
	}
	return fmt.Sprintf(
		"Azure Managed Redis %s in %s: 2 nodes (high availability enabled).",
		spec.fullSKU,
		region,
	)
}

func isManagedRedisResourceType(lower string) bool {
	switch lower {
	case managedRedisSegment, classicManagedRedisLower, nativeManagedRedisCacheLower, nativeManagedRedisEntLower:
		return true
	default:
		return false
	}
}
