package pricing

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const (
	kindRedisCache = "rediscache"

	redisServiceName       = "Redis Cache"
	redisCacheSegment      = "cache/redis"
	canonicalRedisCache    = "cache/Redis"
	classicRedisCacheLower = "azure:redis/cache:cache" //nolint:gosec // G101: Pulumi resource type token.
	nativeRedisCacheLower  = "azure-native:cache:redis"
	nativeRedisAltLower    = "azure-native:redis:redis"

	redisProductBasic    = "Azure Redis Cache Basic"
	redisProductStandard = "Azure Redis Cache Standard"
	redisProductPremium  = "Azure Redis Cache Premium"

	redisTierBasic    = "Basic"
	redisTierStandard = "Standard"
	redisTierPremium  = "Premium"

	redisFamilyC = "C"
	redisFamilyP = "P"

	redisMinCCapacity    = 0
	redisMaxCCapacity    = 6
	redisMinPCapacity    = 1
	redisMaxPCapacity    = 5
	redisMaxShards       = 30
	redisMaxReplicas     = 3
	redisDefaultShards   = 1
	redisDefaultReplicas = 1
	redisSplitParts      = 2

	redisComponentAdditional = "additional_replicas"

	redisTagSKUName         = "skuName"
	redisTagSKUDotName      = "sku.name"
	redisTagFamily          = "family"
	redisTagSKUDotFamily    = "sku.family"
	redisTagCapacity        = "capacity"
	redisTagShardCount      = "shardCount"
	redisTagShardCountSnake = "shard_count"
	redisTagReplicasPrimary = "replicasPerPrimary"
	redisTagReplicasMaster  = "replicasPerMaster"
)

type redisCacheSpec struct {
	tier          string
	family        string
	capacity      int
	hasCapacity   bool
	size          string
	fullSKU       string
	product       string
	shards        int
	shardCountSet bool
	replicas      int
	replicasSet   bool
}

func (c *Calculator) quoteRedisCache(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID string,
) (monthlyQuote, error) {
	spec, err := resolveRedisCacheSpec(resource)
	if err != nil {
		return monthlyQuote{}, err
	}
	region := descriptorRegion(resource)
	if missing := missingRedisCacheFields(region, spec); len(missing) > 0 {
		return monthlyQuote{}, missingFieldsError(missing)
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
				"no Azure Cache for Redis price for %s in %s",
				spec.fullSKU,
				region,
			)
		}
		return monthlyQuote{}, err
	}

	return buildRedisCacheQuote(resource, region, spec, page)
}

func buildRedisCacheQuote(
	resource *finfocusv1.ResourceDescriptor,
	region string,
	spec redisCacheSpec,
	page azureclient.CachedResult,
) (monthlyQuote, error) {
	pairItem, err := selectExactMeter(page.Items, exactMeterSpec{
		service:     redisServiceName,
		product:     spec.product,
		sku:         spec.size,
		exactSKU:    true,
		meter:       spec.size + " Cache",
		unit:        appServiceUnitHour,
		notFoundFor: fmt.Sprintf("Azure Cache for Redis %s in %s", spec.fullSKU, region),
	})
	if err != nil {
		return monthlyQuote{}, loadBalancerStatus(err)
	}

	computeHourly := float64(spec.shards) * pairItem.RetailPrice
	computeMonthly := computeHourly * pluginsdk.HoursPerMonth
	components := map[string]float64{breakdownCompute: computeMonthly}
	meters := []quoteMeter{{
		key:   breakdownCompute,
		price: pairItem.RetailPrice,
		unit:  pairItem.UnitOfMeasure,
		count: float64(spec.shards),
	}}
	unitPrice := computeHourly
	monthly := computeMonthly

	if spec.replicas > redisDefaultReplicas {
		instanceItem, instErr := selectExactMeter(page.Items, exactMeterSpec{
			service:     redisServiceName,
			product:     spec.product,
			sku:         spec.size,
			exactSKU:    true,
			meter:       spec.size + " Cache Instance",
			unit:        appServiceUnitHour,
			notFoundFor: fmt.Sprintf("Azure Cache for Redis %s additional replica in %s", spec.fullSKU, region),
		})
		if instErr != nil {
			return monthlyQuote{}, loadBalancerStatus(instErr)
		}
		if itemCurrency(instanceItem) != itemCurrency(pairItem) {
			return monthlyQuote{}, status.Errorf(
				codes.InvalidArgument,
				"Azure Cache for Redis meters use different currencies (%s vs %s)",
				itemCurrency(pairItem),
				itemCurrency(instanceItem),
			)
		}
		extraNodes := spec.shards * (spec.replicas - redisDefaultReplicas)
		extraHourly := float64(extraNodes) * instanceItem.RetailPrice
		extraMonthly := extraHourly * pluginsdk.HoursPerMonth
		components[redisComponentAdditional] = extraMonthly
		meters = append(meters, quoteMeter{
			key:   redisComponentAdditional,
			price: instanceItem.RetailPrice,
			unit:  instanceItem.UnitOfMeasure,
			count: float64(extraNodes),
		})
		unitPrice += extraHourly
		monthly += extraMonthly
	}

	quote := meterQuote(
		resource,
		spec.fullSKU,
		itemCurrency(pairItem),
		redisCacheBillingDetail(region, spec),
		monthly,
		page.ExpiresAt,
		components,
	)
	quote.unitPrice = unitPrice
	quote.meters = meters
	quote.specRateFromUnitPrice = true
	return quote, nil
}

func resolveRedisCacheSpec(resource *finfocusv1.ResourceDescriptor) (redisCacheSpec, error) {
	tags := resource.GetTags()

	explicitFamily, err := parseRedisExplicitFamily(tags)
	if err != nil {
		return redisCacheSpec{}, err
	}
	tagCap, hasTagCap, err := parseRedisExplicitCapacity(tags)
	if err != nil {
		return redisCacheSpec{}, err
	}
	rawShards, shardCountSet, err := parseRedisShardCount(tags)
	if err != nil {
		return redisCacheSpec{}, err
	}
	replicas, replicasSet, err := parseRedisReplicas(tags)
	if err != nil {
		return redisCacheSpec{}, err
	}

	spec, err := parseRedisIdentity(redisRawSKU(resource), explicitFamily, tagCap, hasTagCap)
	if err != nil {
		return redisCacheSpec{}, err
	}

	if spec.tier != "" && spec.tier != redisTierPremium {
		if rawShards > 0 {
			return redisCacheSpec{}, status.Errorf(
				codes.InvalidArgument,
				"shardCount above 0 is only supported on Premium Azure Cache for Redis, not %s",
				spec.tier,
			)
		}
		if replicas > redisDefaultReplicas {
			return redisCacheSpec{}, status.Errorf(
				codes.InvalidArgument,
				"replicas above 1 are only supported on Premium Azure Cache for Redis, not %s",
				spec.tier,
			)
		}
	}

	shards := redisDefaultShards
	if rawShards > 0 {
		shards = rawShards
	}
	spec.shards = shards
	spec.shardCountSet = shardCountSet
	spec.replicas = replicas
	spec.replicasSet = replicasSet
	return spec, nil
}

func redisRawSKU(resource *finfocusv1.ResourceDescriptor) string {
	raw := declaredSKU(resource, redisTagSKUName, redisTagSKUDotName)
	if strings.HasPrefix(raw, "map[") {
		return ""
	}
	tags := resource.GetTags()
	if raw != "" && pulumiTag(tags, redisTagSKUName, redisTagSKUDotName) == "" && hasTagWithPrefix(tags, "sku.") {
		// Native attributes {"sku": {"capacity": 1}} or {"sku": {"family": "C"}} collapse
		// a single-field sku object into tags["sku"]; treat tier as unset.
		if strings.EqualFold(raw, pulumiTag(tags, tagSKU)) &&
			(strings.EqualFold(raw, pulumiTag(tags, redisTagSKUDotFamily)) ||
				strings.EqualFold(raw, pulumiTag(tags, skuCapacityTag))) {
			return ""
		}
	}
	return raw
}

func parseRedisExplicitFamily(tags map[string]string) (string, error) {
	classic := pulumiTag(tags, redisTagFamily)
	native := pulumiTag(tags, redisTagSKUDotFamily)
	if classic != "" && native != "" && !strings.EqualFold(classic, native) {
		return "", status.Errorf(
			codes.InvalidArgument,
			"Redis Cache family %q disagrees with sku.family %q",
			classic,
			native,
		)
	}
	raw := classic
	if raw == "" {
		raw = native
	}
	if raw == "" {
		return "", nil
	}
	family, ok := normalizeRedisFamily(raw)
	if !ok {
		return "", status.Errorf(
			codes.InvalidArgument,
			"unsupported Redis Cache family %q; accepted values are C, P",
			raw,
		)
	}
	return family, nil
}

func normalizeRedisFamily(raw string) (string, bool) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case redisFamilyC:
		return redisFamilyC, true
	case redisFamilyP:
		return redisFamilyP, true
	default:
		return "", false
	}
}

func parseRedisExplicitCapacity(tags map[string]string) (int, bool, error) {
	classic := pulumiTag(tags, redisTagCapacity)
	native := pulumiTag(tags, skuCapacityTag)
	if classic != "" && native != "" && classic != native {
		return 0, false, status.Errorf(
			codes.InvalidArgument,
			"Redis Cache capacity %q disagrees with sku.capacity %q",
			classic,
			native,
		)
	}
	raw := classic
	if raw == "" {
		raw = native
	}
	if raw == "" {
		return 0, false, nil
	}
	val, err := strconv.Atoi(raw)
	if err != nil || val < 0 {
		return 0, false, status.Errorf(
			codes.InvalidArgument,
			"invalid Redis Cache capacity %q; must be a non-negative integer",
			raw,
		)
	}
	return val, true, nil
}

func parseRedisShardCount(tags map[string]string) (int, bool, error) {
	raw := pulumiTag(tags, redisTagShardCount, redisTagShardCountSnake)
	if raw == "" {
		return 0, false, nil
	}
	val, err := parseBoundedInt(redisTagShardCount, raw, redisMaxShards)
	if err != nil {
		return 0, false, err
	}
	return val, true, nil
}

func parseRedisReplicas(tags map[string]string) (int, bool, error) {
	rawPrimary := pulumiTag(tags, redisTagReplicasPrimary)
	rawMaster := pulumiTag(tags, redisTagReplicasMaster)

	var primaryVal, masterVal int
	if rawPrimary != "" {
		val, err := parseBoundedInt(redisTagReplicasPrimary, rawPrimary, redisMaxReplicas)
		if err != nil {
			return 0, false, err
		}
		if val < 1 {
			return 0, false, status.Errorf(
				codes.InvalidArgument,
				"invalid %s %q; replicas must be between 1 and %d",
				redisTagReplicasPrimary,
				rawPrimary,
				redisMaxReplicas,
			)
		}
		primaryVal = val
	}
	if rawMaster != "" {
		val, err := parseBoundedInt(redisTagReplicasMaster, rawMaster, redisMaxReplicas)
		if err != nil {
			return 0, false, err
		}
		if val < 1 {
			return 0, false, status.Errorf(
				codes.InvalidArgument,
				"invalid %s %q; replicas must be between 1 and %d",
				redisTagReplicasMaster,
				rawMaster,
				redisMaxReplicas,
			)
		}
		masterVal = val
	}
	if rawPrimary != "" && rawMaster != "" && primaryVal != masterVal {
		return 0, false, status.Errorf(
			codes.InvalidArgument,
			"%s (%d) disagrees with %s (%d)",
			redisTagReplicasPrimary,
			primaryVal,
			redisTagReplicasMaster,
			masterVal,
		)
	}
	if rawPrimary != "" {
		return primaryVal, true, nil
	}
	if rawMaster != "" {
		return masterVal, true, nil
	}
	return redisDefaultReplicas, false, nil
}

func parseRedisIdentity(rawSKU, explicitFamily string, tagCap int, hasTagCap bool) (redisCacheSpec, error) {
	trimmed := strings.TrimSpace(rawSKU)
	if trimmed == "" {
		return parseRedisEmptySKU(explicitFamily, tagCap, hasTagCap)
	}

	if tier, ok := normalizeRedisTier(trimmed); ok {
		return buildRedisSpecFromTier(tier, explicitFamily, tagCap, hasTagCap)
	}

	if tierPart, sizePart, ok := splitRedisFullSize(trimmed); ok {
		return parseRedisFullSize(trimmed, tierPart, sizePart, explicitFamily, tagCap, hasTagCap)
	}

	if familyLetter, inlineCap, ok := parseRedisShortSize(trimmed); ok {
		if familyLetter == redisFamilyC {
			return redisCacheSpec{}, status.Errorf(
				codes.InvalidArgument,
				"Redis Cache sku %q is ambiguous between Basic and Standard; specify Basic_%s%d or Standard_%s%d",
				rawSKU,
				redisFamilyC,
				inlineCap,
				redisFamilyC,
				inlineCap,
			)
		}
		return buildRedisSpecFromInline(
			redisTierPremium,
			familyLetter,
			inlineCap,
			explicitFamily,
			tagCap,
			hasTagCap,
		)
	}

	return redisCacheSpec{}, status.Errorf(
		codes.InvalidArgument,
		"unsupported Azure Cache for Redis sku %q",
		rawSKU,
	)
}

func parseRedisEmptySKU(explicitFamily string, tagCap int, hasTagCap bool) (redisCacheSpec, error) {
	if hasTagCap {
		family := explicitFamily
		if family == "" {
			family = redisFamilyC
		}
		if err := validateRedisCapacity(family, tagCap); err != nil {
			return redisCacheSpec{}, err
		}
	}
	return redisCacheSpec{family: explicitFamily, capacity: tagCap, hasCapacity: hasTagCap}, nil
}

func splitRedisFullSize(trimmed string) (string, string, bool) {
	if parts := strings.Split(trimmed, "_"); len(parts) == redisSplitParts {
		return parts[0], parts[1], true
	}
	if parts := strings.Fields(trimmed); len(parts) == redisSplitParts {
		return parts[0], parts[1], true
	}
	return "", "", false
}

func parseRedisFullSize(
	rawSKU, tierPart, sizePart, explicitFamily string,
	tagCap int,
	hasTagCap bool,
) (redisCacheSpec, error) {
	tier, ok := normalizeRedisTier(tierPart)
	if !ok {
		return redisCacheSpec{}, status.Errorf(
			codes.InvalidArgument,
			"unsupported Azure Cache for Redis sku %q",
			rawSKU,
		)
	}
	familyLetter, inlineCap, ok := parseRedisShortSize(sizePart)
	if !ok {
		return redisCacheSpec{}, status.Errorf(
			codes.InvalidArgument,
			"unsupported Azure Cache for Redis sku %q",
			rawSKU,
		)
	}
	return buildRedisSpecFromInline(tier, familyLetter, inlineCap, explicitFamily, tagCap, hasTagCap)
}

func buildRedisSpecFromTier(tier, explicitFamily string, tagCap int, hasTagCap bool) (redisCacheSpec, error) {
	expectedFamily := redisExpectedFamily(tier)
	if explicitFamily != "" && explicitFamily != expectedFamily {
		return redisCacheSpec{}, status.Errorf(
			codes.InvalidArgument,
			"Redis Cache family %q disagrees with tier %s (expected %s)",
			explicitFamily,
			tier,
			expectedFamily,
		)
	}
	if !hasTagCap {
		return redisCacheSpec{
			tier:        tier,
			family:      expectedFamily,
			hasCapacity: false,
			product:     redisProductForTier(tier),
		}, nil
	}
	if err := validateRedisCapacity(expectedFamily, tagCap); err != nil {
		return redisCacheSpec{}, err
	}
	size := expectedFamily + strconv.Itoa(tagCap)
	return redisCacheSpec{
		tier:        tier,
		family:      expectedFamily,
		capacity:    tagCap,
		hasCapacity: true,
		size:        size,
		fullSKU:     tier + "_" + size,
		product:     redisProductForTier(tier),
	}, nil
}

func buildRedisSpecFromInline(
	tier, inlineFamily string,
	inlineCap int,
	explicitFamily string,
	tagCap int,
	hasTagCap bool,
) (redisCacheSpec, error) {
	expectedFamily := redisExpectedFamily(tier)
	if inlineFamily != expectedFamily {
		return redisCacheSpec{}, status.Errorf(
			codes.InvalidArgument,
			"Redis Cache family %q disagrees with tier %s (expected %s)",
			inlineFamily,
			tier,
			expectedFamily,
		)
	}
	if explicitFamily != "" && explicitFamily != expectedFamily {
		return redisCacheSpec{}, status.Errorf(
			codes.InvalidArgument,
			"Redis Cache family %q disagrees with tier %s (expected %s)",
			explicitFamily,
			tier,
			expectedFamily,
		)
	}
	if err := validateRedisCapacity(expectedFamily, inlineCap); err != nil {
		return redisCacheSpec{}, err
	}
	if hasTagCap && tagCap != inlineCap {
		return redisCacheSpec{}, status.Errorf(
			codes.InvalidArgument,
			"Redis Cache capacity %d disagrees with sku size %s%d",
			tagCap,
			inlineFamily,
			inlineCap,
		)
	}
	size := expectedFamily + strconv.Itoa(inlineCap)
	return redisCacheSpec{
		tier:        tier,
		family:      expectedFamily,
		capacity:    inlineCap,
		hasCapacity: true,
		size:        size,
		fullSKU:     tier + "_" + size,
		product:     redisProductForTier(tier),
	}, nil
}

func parseRedisShortSize(raw string) (string, int, bool) {
	if len(raw) < redisSplitParts || !isASCIILetter(raw[0]) {
		return "", 0, false
	}
	family, ok := normalizeRedisFamily(raw[:1])
	if !ok {
		return "", 0, false
	}
	digits := raw[1:]
	if len(digits) > 1 && digits[0] == '0' {
		return "", 0, false
	}
	for i := range len(digits) {
		if !isASCIIDigit(digits[i]) {
			return "", 0, false
		}
	}
	val, err := strconv.Atoi(digits)
	if err != nil {
		return "", 0, false
	}
	return family, val, true
}

func validateRedisCapacity(family string, capacity int) error {
	if family == redisFamilyP {
		if capacity < redisMinPCapacity || capacity > redisMaxPCapacity {
			return status.Errorf(
				codes.InvalidArgument,
				"invalid Redis Cache capacity %d for family P; must be %d to %d",
				capacity,
				redisMinPCapacity,
				redisMaxPCapacity,
			)
		}
		return nil
	}
	if capacity < redisMinCCapacity || capacity > redisMaxCCapacity {
		return status.Errorf(
			codes.InvalidArgument,
			"invalid Redis Cache capacity %d for family C; must be %d to %d",
			capacity,
			redisMinCCapacity,
			redisMaxCCapacity,
		)
	}
	return nil
}

func normalizeRedisTier(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case strings.ToLower(redisTierBasic):
		return redisTierBasic, true
	case strings.ToLower(redisTierStandard):
		return redisTierStandard, true
	case strings.ToLower(redisTierPremium):
		return redisTierPremium, true
	default:
		return "", false
	}
}

func redisExpectedFamily(tier string) string {
	if tier == redisTierPremium {
		return redisFamilyP
	}
	return redisFamilyC
}

func redisProductForTier(tier string) string {
	switch tier {
	case redisTierBasic:
		return redisProductBasic
	case redisTierStandard:
		return redisProductStandard
	case redisTierPremium:
		return redisProductPremium
	default:
		return ""
	}
}

func redisProductForSKU(sku string) string {
	tier, _, ok := strings.Cut(sku, "_")
	if !ok {
		return ""
	}
	return redisProductForTier(tier)
}

func missingRedisCacheFields(region string, spec redisCacheSpec) []string {
	var missing []string
	if region == "" {
		missing = append(missing, missingFieldRegion)
	}
	if spec.tier == "" {
		missing = append(missing, tagSKU)
	}
	if !spec.hasCapacity {
		missing = append(missing, skuCapacityTag)
	}
	return missing
}

func redisCacheBillingDetail(region string, spec redisCacheSpec) string {
	shardLabel := "1 shard"
	if spec.shards > 1 {
		shardLabel = fmt.Sprintf("%d shards", spec.shards)
	}
	nodesPerShard := 1 + spec.replicas
	if spec.tier == redisTierBasic {
		nodesPerShard = 1
	}
	nodeLabel := "1 node per shard"
	if nodesPerShard > 1 {
		nodeLabel = fmt.Sprintf("%d nodes per shard", nodesPerShard)
	}
	note := redisCacheDefaultNote(spec)
	if note != "" {
		return fmt.Sprintf(
			"Azure Cache for Redis %s %s in %s: %s, %s (%s).",
			spec.tier,
			spec.size,
			region,
			shardLabel,
			nodeLabel,
			note,
		)
	}
	return fmt.Sprintf(
		"Azure Cache for Redis %s %s in %s: %s, %s.",
		spec.tier,
		spec.size,
		region,
		shardLabel,
		nodeLabel,
	)
}

func redisCacheDefaultNote(spec redisCacheSpec) string {
	switch {
	case !spec.shardCountSet && !spec.replicasSet:
		if spec.tier == redisTierBasic {
			return "shardCount and replicas not set; default single-node cache priced"
		}
		if spec.tier == redisTierStandard {
			return "shardCount and replicas not set; default two-node pair priced"
		}
		return "shardCount and replicas not set; default 1 shard and 1 replica priced"
	case !spec.shardCountSet:
		return "shardCount not set; default 1 shard priced"
	case !spec.replicasSet:
		if spec.tier == redisTierBasic {
			return "replicas not set; default single-node cache priced"
		}
		return "replicas not set; default 1 replica priced"
	default:
		return ""
	}
}

func isRedisCacheResourceType(lower string) bool {
	switch lower {
	case redisCacheSegment, classicRedisCacheLower, nativeRedisCacheLower, nativeRedisAltLower:
		return true
	default:
		return false
	}
}
