package pricing

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const (
	kindPostgreSQLFlex = "postgresqlflex"
	kindMySQLFlex      = "mysqlflex"

	postgresFlexSegment     = "database/postgresqlflexibleserver"
	canonicalPostgreSQLFlex = "database/PostgreSQLFlexibleServer"
	classicPostgreSQLFlex   = "azure:postgresql/flexibleserver:flexibleserver"
	nativePostgreSQLFlex    = "azure-native:dbforpostgresql:server"

	mysqlFlexSegment   = "database/mysqlflexibleserver"
	canonicalMySQLFlex = "database/MySQLFlexibleServer"
	classicMySQLFlex   = "azure:mysql/flexibleserver:flexibleserver"
	nativeMySQLFlex    = "azure-native:dbformysql:server"

	postgresServiceName        = "Azure Database for PostgreSQL"
	postgresProductPrefix      = "Azure Database for PostgreSQL Flex"
	postgresBurstableBSProduct = "Azure Database for PostgreSQL Flexible Server Burstable BS Series Compute"
	postgresStorageProduct     = "Azure Database for PostgreSQL Flex Server Storage"

	mysqlServiceName        = "Azure Database for MySQL"
	mysqlProductPrefix      = "Azure Database for MySQL Flex"
	mysqlBurstableBSProduct = "Azure Database for MySQL Flexible Server Burstable BS Series Compute"
	mysqlStorageProduct     = "Azure Database for MySQL Flexible Server Storage"
	mysqlDdsv4Product       = "Azure Database for MySQL Flexible Server General Purpose Series Compute"
	mysqlEdsv4Product       = "Azure Database for MySQL Flexible Server Memory Optimized Series Compute"

	flexStorageSKU        = "Storage"
	flexStorageMeter      = "Storage Data Stored"
	flexStorageTypeLRS    = "Premium_LRS"
	flexComponentHA       = "high_availability"
	flexOneVCoreSKU       = "1 vCore"
	flexStandardPrefix    = "Standard_"
	flexStandardPrefixLow = "standard_"

	flexTierBurstable       = "Burstable"
	flexTierGeneralPurpose  = "GeneralPurpose"
	flexTierMemoryOptimized = "MemoryOptimized"

	flexHAModeSameZone      = "SameZone"
	flexHAModeZoneRedundant = "ZoneRedundant"

	flexShapeWholeSize   = "whole-size"
	flexShapePerVCore    = "per-vCore"
	flexShapeBurstableBS = "Burstable BS"

	flexFamilyB  = "B"
	flexFamilyD  = "D"
	flexFamilyDC = "DC"
	flexFamilyE  = "E"
	flexFamilyEC = "EC"
	flexFamilyM  = "M"

	flexTagSKUName       = "skuName"
	flexTagSKUDotName    = "sku.name"
	flexTagSKUDotTier    = "sku.tier"
	flexTagStoragePrefix = "storage."
	flexTagHAPrefix      = "highAvailability."
	flexTagHAMode        = "highAvailability.mode"

	flexSeriesPartsCount = 2
	flexMiBPerGB         = 1024.0
	flexMaxVCores        = 1024
	flexMaxVersion       = 99
	flexMaxStorageGB     = 1048576.0
)

type flexEngine struct {
	kind               string
	label              string
	serviceName        string
	productPrefix      string
	burstableBSProduct string
	storageProduct     string
}

func postgresFlexEngine() flexEngine {
	return flexEngine{
		kind:               kindPostgreSQLFlex,
		label:              "PostgreSQL Flexible Server",
		serviceName:        postgresServiceName,
		productPrefix:      postgresProductPrefix,
		burstableBSProduct: postgresBurstableBSProduct,
		storageProduct:     postgresStorageProduct,
	}
}

func mysqlFlexEngine() flexEngine {
	return flexEngine{
		kind:               kindMySQLFlex,
		label:              "MySQL Flexible Server",
		serviceName:        mysqlServiceName,
		productPrefix:      mysqlProductPrefix,
		burstableBSProduct: mysqlBurstableBSProduct,
		storageProduct:     mysqlStorageProduct,
	}
}

type flexServerSpec struct {
	size             string
	shortSize        string
	series           string
	tier             string
	vcores           int
	burstableBS      bool
	confidential     bool
	sizeGB           float64
	sizeSet          bool
	haEnabled        bool
	haMode           string
	excludedFeatures []string
}

type flexComputeSelection struct {
	item     azureclient.PriceItem
	hourly   float64
	rowShape string
}

func (c *Calculator) quoteFlexServer(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	engine flexEngine,
	taskID string,
) (monthlyQuote, error) {
	spec, err := resolveFlexServerSpec(resource)
	if err != nil {
		return monthlyQuote{}, err
	}
	region := descriptorRegion(resource)
	if reqErr := requireFlexFields(region, spec); reqErr != nil {
		return monthlyQuote{}, reqErr
	}

	page, err := c.fetchPrices(ctx, azureclient.PriceQuery{
		ArmRegionName: region,
		ServiceName:   engine.serviceName,
		CurrencyCode:  descriptorCurrency(resource),
	}, taskID)
	if err != nil {
		return monthlyQuote{}, err
	}

	computeSel, err := selectFlexCompute(page.Items, engine, spec, region)
	if err != nil {
		return monthlyQuote{}, err
	}
	storageItem, err := selectFlexStorage(page.Items, engine)
	if err != nil {
		return monthlyQuote{}, sqlStatus(err)
	}
	currency := itemCurrency(computeSel.item)
	if itemCurrency(storageItem) != currency {
		return monthlyQuote{}, status.Errorf(
			codes.InvalidArgument,
			"%s meters use different currencies (%s vs %s)",
			engine.label,
			currency,
			itemCurrency(storageItem),
		)
	}

	return buildFlexQuote(resource, engine, region, spec, computeSel, storageItem, page.ExpiresAt), nil
}

func buildFlexQuote(
	resource *finfocusv1.ResourceDescriptor,
	engine flexEngine,
	region string,
	spec flexServerSpec,
	computeSel flexComputeSelection,
	storageItem azureclient.PriceItem,
	expiresAt time.Time,
) monthlyQuote {
	computeMonthly := computeSel.hourly * pluginsdk.HoursPerMonth
	storageMonthly := storageItem.RetailPrice * spec.sizeGB
	components := map[string]float64{
		breakdownCompute: computeMonthly,
		breakdownStorage: storageMonthly,
	}
	monthly := computeMonthly + storageMonthly
	if spec.haEnabled {
		haMonthly := computeMonthly + storageMonthly
		components[flexComponentHA] = haMonthly
		monthly += haMonthly
	}

	quote := meterQuote(
		resource,
		spec.size,
		itemCurrency(computeSel.item),
		flexBillingDetail(engine, region, spec, computeSel.rowShape),
		monthly,
		expiresAt,
		components,
	)
	quote.unitPrice = computeSel.hourly
	quote.meters = []quoteMeter{
		{key: breakdownCompute, price: computeSel.hourly, unit: computeSel.item.UnitOfMeasure},
		{key: breakdownStorage, price: storageItem.RetailPrice, unit: storageItem.UnitOfMeasure},
	}
	return quote
}

func requireFlexFields(region string, spec flexServerSpec) error {
	var missing []string
	if region == "" {
		missing = append(missing, missingFieldRegion)
	}
	if spec.size == "" {
		missing = append(missing, tagSKU)
	}
	if !spec.sizeSet {
		missing = append(missing, tagSizeGB)
	}
	if len(missing) > 0 {
		return missingFieldsError(missing)
	}
	return nil
}

func resolveFlexServerSpec(resource *finfocusv1.ResourceDescriptor) (flexServerSpec, error) {
	tags := resource.GetTags()
	if err := validateFlexStorageType(tags); err != nil {
		return flexServerSpec{}, err
	}
	sizeGB, sizeSet, err := parseFlexStorageGB(tags)
	if err != nil {
		return flexServerSpec{}, err
	}
	haEnabled, haMode, err := parseFlexHA(tags)
	if err != nil {
		return flexServerSpec{}, err
	}
	explicitTier, rawExplicitTier, err := parseFlexExplicitTier(tags)
	if err != nil {
		return flexServerSpec{}, err
	}
	rawSKU := flexRawSKU(resource)
	if rawSKU == "" {
		return flexServerSpec{
			sizeGB:           sizeGB,
			sizeSet:          sizeSet,
			haEnabled:        haEnabled,
			haMode:           haMode,
			excludedFeatures: flexExcludedStorageFeatures(tags),
		}, nil
	}

	parsed, err := parseFlexSKU(rawSKU, explicitTier, rawExplicitTier)
	if err != nil {
		return flexServerSpec{}, err
	}
	if haEnabled && parsed.tier == flexTierBurstable {
		return flexServerSpec{}, status.Errorf(
			codes.InvalidArgument,
			"Burstable Flexible Server (%s) does not support high availability (%s)",
			parsed.size,
			haMode,
		)
	}
	parsed.sizeGB = sizeGB
	parsed.sizeSet = sizeSet
	parsed.haEnabled = haEnabled
	parsed.haMode = haMode
	parsed.excludedFeatures = flexExcludedStorageFeatures(tags)
	return parsed, nil
}

func flexRawSKU(resource *finfocusv1.ResourceDescriptor) string {
	tags := resource.GetTags()
	raw := declaredSKU(resource, flexTagSKUName, flexTagSKUDotName)
	tier := pulumiTag(tags, flexTagSKUDotTier)
	// Native attributes {"sku": {"tier": ...}} with no name collapse the one-field
	// object to tags["sku"] == tags["sku.tier"], so treat SKU as unset.
	if raw != "" &&
		tier != "" &&
		pulumiTag(tags, flexTagSKUName, flexTagSKUDotName) == "" &&
		strings.EqualFold(raw, tier) &&
		strings.EqualFold(pulumiTag(tags, tagSKU), tier) {
		return ""
	}
	return raw
}

func parseFlexExplicitTier(tags map[string]string) (string, string, error) {
	raw := pulumiTag(tags, flexTagSKUDotTier)
	if raw == "" {
		return "", "", nil
	}
	tier, ok := normalizeFlexTierName(raw)
	if !ok {
		return "", "", status.Errorf(
			codes.InvalidArgument,
			"unsupported Flexible Server sku.tier %q; accepted tiers are Burstable, GeneralPurpose, MemoryOptimized",
			raw,
		)
	}
	return tier, raw, nil
}

func normalizeFlexTierName(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case strings.ToLower(flexTierBurstable):
		return flexTierBurstable, true
	case strings.ToLower(flexTierGeneralPurpose):
		return flexTierGeneralPurpose, true
	case strings.ToLower(flexTierMemoryOptimized):
		return flexTierMemoryOptimized, true
	default:
		return "", false
	}
}

func parseFlexSKU(rawSKU, explicitTier, rawExplicitTier string) (flexServerSpec, error) {
	prefixTier, rawPrefix, remainder, err := splitFlexSKUPrefix(rawSKU)
	if err != nil {
		return flexServerSpec{}, err
	}
	if prefixTier != "" && explicitTier != "" && prefixTier != explicitTier {
		return flexServerSpec{}, status.Errorf(
			codes.InvalidArgument,
			"Flexible Server tier prefix %q disagrees with sku.tier %q",
			rawPrefix,
			rawExplicitTier,
		)
	}

	declaredTier := prefixTier
	rawDeclaredTier := rawPrefix
	if declaredTier == "" {
		declaredTier = explicitTier
		rawDeclaredTier = rawExplicitTier
	}

	if !strings.HasPrefix(strings.ToLower(remainder), flexStandardPrefixLow) {
		return flexServerSpec{}, status.Errorf(codes.InvalidArgument, "unsupported Flexible Server sku %q", rawSKU)
	}
	body := remainder[len(flexStandardPrefix):]
	spec, err := parseFlexSizeBody(body, rawSKU)
	if err != nil {
		return flexServerSpec{}, err
	}
	if declaredTier != "" && declaredTier != spec.tier {
		return flexServerSpec{}, status.Errorf(
			codes.InvalidArgument,
			"Flexible Server tier %q disagrees with size %q (%s family)",
			rawDeclaredTier,
			spec.size,
			spec.tier,
		)
	}
	return spec, nil
}

func splitFlexSKUPrefix(rawSKU string) (string, string, string, error) {
	trimmed := strings.TrimSpace(rawSKU)
	lower := strings.ToLower(trimmed)
	switch {
	case strings.HasPrefix(lower, "b_"):
		return flexTierBurstable, trimmed[:1], trimmed[2:], nil
	case strings.HasPrefix(lower, "gp_"):
		return flexTierGeneralPurpose, trimmed[:2], trimmed[3:], nil
	case strings.HasPrefix(lower, "mo_"):
		return flexTierMemoryOptimized, trimmed[:2], trimmed[3:], nil
	}
	if idx := strings.Index(lower, "_"+flexStandardPrefixLow); idx > 0 {
		prefix := lower[:idx]
		return "", "", "", status.Errorf(
			codes.InvalidArgument,
			"unsupported Flexible Server tier prefix %q in sku %q",
			prefix,
			rawSKU,
		)
	}
	return "", "", trimmed, nil
}

func parseFlexSizeBody(body, rawSKU string) (flexServerSpec, error) {
	parts := strings.Split(body, "_")
	switch len(parts) {
	case 1:
		return parseFlexBurstableBSBody(parts[0], rawSKU)
	case flexSeriesPartsCount:
		return parseFlexVersionedBody(parts[0], parts[1], rawSKU)
	default:
		return flexServerSpec{}, status.Errorf(codes.InvalidArgument, "unsupported Flexible Server sku %q", rawSKU)
	}
}

func parseFlexBurstableBSBody(base, rawSKU string) (flexServerSpec, error) {
	family, vcores, features, err := splitFlexBase(base, rawSKU)
	if err != nil {
		return flexServerSpec{}, err
	}
	if family != flexFamilyB || features == "" {
		return flexServerSpec{}, status.Errorf(codes.InvalidArgument, "unsupported Flexible Server sku %q", rawSKU)
	}
	short := flexFamilyB + strconv.Itoa(vcores) + features
	return flexServerSpec{
		size:        flexStandardPrefix + short,
		shortSize:   short,
		tier:        flexTierBurstable,
		vcores:      vcores,
		burstableBS: true,
	}, nil
}

func parseFlexVersionedBody(base, versionPart, rawSKU string) (flexServerSpec, error) {
	version, ok := parseFlexVersion(versionPart)
	if !ok {
		return flexServerSpec{}, status.Errorf(codes.InvalidArgument, "unsupported Flexible Server sku %q", rawSKU)
	}
	family, vcores, features, err := splitFlexBase(base, rawSKU)
	if err != nil {
		return flexServerSpec{}, err
	}
	tier, confidential, ok := flexFamilyMeta(family)
	if !ok {
		return flexServerSpec{}, status.Errorf(codes.InvalidArgument, "unsupported Flexible Server sku %q", rawSKU)
	}
	short := fmt.Sprintf("%s%d%s_v%d", family, vcores, features, version)
	series := fmt.Sprintf("%s%sv%d", family, flexSeriesFeatures(family, features), version)
	return flexServerSpec{
		size:         flexStandardPrefix + short,
		shortSize:    short,
		series:       series,
		tier:         tier,
		vcores:       vcores,
		confidential: confidential,
	}, nil
}

func splitFlexBase(base, rawSKU string) (string, int, string, error) {
	i := 0
	for i < len(base) && isASCIILetter(base[i]) {
		i++
	}
	family := strings.ToUpper(base[:i])
	j := i
	for j < len(base) && isASCIIDigit(base[j]) {
		j++
	}
	if family == "" || j == i {
		return "", 0, "", status.Errorf(codes.InvalidArgument, "unsupported Flexible Server sku %q", rawSKU)
	}
	vcores, err := strconv.Atoi(base[i:j])
	if err != nil || vcores < 1 || vcores > flexMaxVCores {
		return "", 0, "", status.Errorf(
			codes.InvalidArgument,
			"invalid Flexible Server vCore count in sku %q; must be between 1 and %d",
			rawSKU,
			flexMaxVCores,
		)
	}
	features := strings.ToLower(base[j:])
	for k := range len(features) {
		if !isASCIILetter(features[k]) {
			return "", 0, "", status.Errorf(codes.InvalidArgument, "unsupported Flexible Server sku %q", rawSKU)
		}
	}
	return family, vcores, features, nil
}

func parseFlexVersion(raw string) (int, bool) {
	if len(raw) < 2 || (raw[0] != 'v' && raw[0] != 'V') || !isASCIIDigit(raw[1]) {
		return 0, false
	}
	ver, err := strconv.Atoi(raw[1:])
	if err != nil || ver < 1 || ver > flexMaxVersion {
		return 0, false
	}
	return ver, true
}

func flexFamilyMeta(family string) (string, bool, bool) {
	switch family {
	case flexFamilyB:
		return flexTierBurstable, false, true
	case flexFamilyD:
		return flexTierGeneralPurpose, false, true
	case flexFamilyDC:
		return flexTierGeneralPurpose, true, true
	case flexFamilyE, flexFamilyM:
		return flexTierMemoryOptimized, false, true
	case flexFamilyEC:
		return flexTierMemoryOptimized, true, true
	default:
		return "", false, false
	}
}

// flexSeriesFeatures strips size-only modifiers from the VM feature letters
// when mapping a size to its Azure retail product series: isolated sizes drop
// "i" (E104ids_v5 -> Edsv5, M192ids_v2 -> Mdsv2), and M-series high-memory
// sizes drop "m" (M32dms_v2 -> Mdsv2).
func flexSeriesFeatures(family, features string) string {
	var b strings.Builder
	for i := range len(features) {
		ch := features[i]
		if ch == 'i' {
			continue
		}
		if family == flexFamilyM && ch == 'm' {
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func validateFlexStorageType(tags map[string]string) error {
	raw := pulumiTag(tags, "storage.type")
	if raw == "" || strings.EqualFold(raw, flexStorageTypeLRS) {
		return nil
	}
	return status.Errorf(
		codes.InvalidArgument,
		"unsupported Flexible Server storage.type %q; only %s is priced",
		raw,
		flexStorageTypeLRS,
	)
}

func parseFlexStorageGB(tags map[string]string) (float64, bool, error) {
	for _, key := range []string{"storage.storageSizeGB", "storage.sizeGb"} {
		if raw := pulumiTag(tags, key); raw != "" {
			return parseFlexPositiveStorage(key, raw, 1)
		}
	}
	if raw := pulumiTag(tags, "storageMb"); raw != "" {
		return parseFlexPositiveStorage("storageMb", raw, flexMiBPerGB)
	}
	for _, key := range []string{tagSizeGB, "sizeGb"} {
		if raw := pulumiTag(tags, key); raw != "" {
			return parseFlexPositiveStorage(key, raw, 1)
		}
	}
	if !hasTagWithPrefix(tags, flexTagStoragePrefix) {
		if raw := pulumiTag(tags, "storage"); raw != "" && !strings.HasPrefix(raw, "map[") {
			return parseFlexPositiveStorage("storage", raw, 1)
		}
	}
	return 0, false, nil
}

func parseFlexPositiveStorage(field, raw string, divisor float64) (float64, bool, error) {
	val, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) || val <= 0 {
		return 0, true, status.Errorf(
			codes.InvalidArgument,
			"invalid %s %q: %s must be a positive number",
			field,
			raw,
			tagSizeGB,
		)
	}
	gb := val / divisor
	if math.IsNaN(gb) || math.IsInf(gb, 0) || gb <= 0 || gb > flexMaxStorageGB {
		return 0, true, status.Errorf(
			codes.InvalidArgument,
			"invalid %s %q: %s exceeds maximum %.0f GB",
			field,
			raw,
			tagSizeGB,
			flexMaxStorageGB,
		)
	}
	return gb, true, nil
}

func parseFlexHA(tags map[string]string) (bool, string, error) {
	raw := pulumiTag(tags, flexTagHAMode)
	if raw == "" && !hasTagWithPrefix(tags, flexTagHAPrefix) {
		if collapsed := pulumiTag(tags, "highAvailability"); !strings.HasPrefix(collapsed, "map[") {
			raw = collapsed
		}
	}
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "disabled", "notset":
		return false, "", nil
	case strings.ToLower(flexHAModeSameZone):
		return true, flexHAModeSameZone, nil
	case strings.ToLower(flexHAModeZoneRedundant):
		return true, flexHAModeZoneRedundant, nil
	default:
		return false, "", status.Errorf(
			codes.InvalidArgument,
			"unsupported Flexible Server %s %q; accepted values are Disabled, NotSet, SameZone, ZoneRedundant",
			flexTagHAMode,
			raw,
		)
	}
}

func flexExcludedStorageFeatures(tags map[string]string) []string {
	var features []string
	if pulumiTag(tags, "storageTier") != "" {
		features = append(features, "storageTier")
	}
	if pulumiTag(tags, "storage.iops") != "" {
		features = append(features, "storage.iops")
	}
	for _, key := range []string{"storage.ioScalingEnabled", "storage.autoIoScaling"} {
		if val := pulumiTag(tags, key); val != "" && !isFlexDisabledValue(val) {
			features = append(features, key)
		}
	}
	return features
}

func isFlexDisabledValue(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	return lower == "false" || lower == "disabled" || lower == "0"
}

func selectFlexCompute(
	items []azureclient.PriceItem,
	engine flexEngine,
	spec flexServerSpec,
	region string,
) (flexComputeSelection, error) {
	if spec.burstableBS {
		return selectFlexBurstableBS(items, engine, spec, region)
	}
	return selectFlexSeriesCompute(items, engine, spec, region)
}

func isFlexComputeCandidate(item azureclient.PriceItem, engine flexEngine, now time.Time) bool {
	if item.ServiceName != engine.serviceName ||
		!strings.HasPrefix(item.ProductName, engine.productPrefix) ||
		item.Type != storagePriceTypeConsumption ||
		item.UnitOfMeasure != appServiceUnitHour ||
		!item.InForce(now) {
		return false
	}
	if item.ProductName == engine.storageProduct {
		return false
	}
	lowerProduct := strings.ToLower(item.ProductName)
	if strings.Contains(lowerProduct, "backup storage") || strings.Contains(lowerProduct, "tuning service") ||
		strings.Contains(lowerProduct, "extended support") {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(item.SkuName), "Compute - Free") ||
		strings.Contains(strings.ToLower(item.MeterName), "compute - free") {
		return false
	}
	return true
}

func selectFlexBurstableBS(
	items []azureclient.PriceItem,
	engine flexEngine,
	spec flexServerSpec,
	region string,
) (flexComputeSelection, error) {
	var matched []azureclient.PriceItem
	now := time.Now()
	for i := range items {
		item := items[i]
		if !isFlexComputeCandidate(item, engine, now) || item.ProductName != engine.burstableBSProduct {
			continue
		}
		if flexBurstableRowMatches(item, spec.shortSize) {
			matched = append(matched, item)
		}
	}
	if len(matched) == 0 {
		return flexComputeSelection{}, status.Errorf(
			codes.NotFound,
			"no %s compute price for %s in %s",
			engine.label,
			spec.size,
			region,
		)
	}
	chosen, err := sameFlexPrice(matched, engine.label, spec.size)
	if err != nil {
		return flexComputeSelection{}, err
	}
	return flexComputeSelection{
		item:     chosen,
		hourly:   chosen.RetailPrice,
		rowShape: flexShapeBurstableBS,
	}, nil
}

func flexBurstableRowMatches(item azureclient.PriceItem, shortSize string) bool {
	for _, field := range []string{item.SkuName, item.MeterName, item.ArmSkuName} {
		trimmed := strings.TrimSpace(field)
		lower := strings.ToLower(trimmed)
		lower = strings.TrimPrefix(lower, flexStandardPrefixLow)
		if strings.EqualFold(lower, shortSize) {
			return true
		}
	}
	return false
}

func selectFlexSeriesCompute(
	items []azureclient.PriceItem,
	engine flexEngine,
	spec flexServerSpec,
	region string,
) (flexComputeSelection, error) {
	vcoreLabel := fmt.Sprintf("%d %s", spec.vcores, sqlMeterVCore)
	var wholeSize []azureclient.PriceItem
	var perVCore []azureclient.PriceItem

	now := time.Now()
	for i := range items {
		item := items[i]
		if !isFlexComputeCandidate(item, engine, now) || !flexProductMatchesSeries(item.ProductName, engine, spec) {
			continue
		}
		switch {
		case isFlexWholeSizeRow(item, spec, vcoreLabel):
			wholeSize = append(wholeSize, item)
		case isFlexPerVCoreRow(item):
			perVCore = append(perVCore, item)
		}
	}

	if len(wholeSize) > 0 {
		chosen, err := sameFlexPrice(wholeSize, engine.label, spec.size)
		if err != nil {
			return flexComputeSelection{}, err
		}
		return flexComputeSelection{
			item:     chosen,
			hourly:   chosen.RetailPrice,
			rowShape: flexShapeWholeSize,
		}, nil
	}
	if len(perVCore) > 0 {
		chosen, err := sameFlexPrice(perVCore, engine.label, spec.size)
		if err != nil {
			return flexComputeSelection{}, err
		}
		return flexComputeSelection{
			item:     chosen,
			hourly:   chosen.RetailPrice * float64(spec.vcores),
			rowShape: flexShapePerVCore,
		}, nil
	}
	return flexComputeSelection{}, status.Errorf(
		codes.NotFound,
		"no %s compute price for %s in %s",
		engine.label,
		spec.size,
		region,
	)
}

func flexProductMatchesSeries(productName string, engine flexEngine, spec flexServerSpec) bool {
	if isConfidentialFlexProduct(productName) != spec.confidential {
		return false
	}
	if engine.kind == kindMySQLFlex {
		if strings.EqualFold(spec.series, "Ddsv4") && productName == mysqlDdsv4Product {
			return true
		}
		if strings.EqualFold(spec.series, "Edsv4") && productName == mysqlEdsv4Product {
			return true
		}
	}
	return containsWholeWord(productName, spec.series)
}

func isConfidentialFlexProduct(productName string) bool {
	for _, word := range strings.Fields(productName) {
		if strings.EqualFold(word, "Confidential") || strings.EqualFold(word, "Confid") {
			return true
		}
	}
	return false
}

func containsWholeWord(text, target string) bool {
	for _, word := range strings.Fields(text) {
		if strings.EqualFold(word, target) {
			return true
		}
	}
	return false
}

func isFlexWholeSizeRow(item azureclient.PriceItem, spec flexServerSpec, vcoreLabel string) bool {
	sku := strings.TrimSpace(item.SkuName)
	meter := strings.TrimSpace(item.MeterName)
	armSKU := strings.TrimSpace(item.ArmSkuName)
	if strings.EqualFold(armSKU, spec.size) || strings.EqualFold(sku, spec.shortSize) {
		return true
	}
	return spec.vcores > 1 && (strings.EqualFold(sku, vcoreLabel) || strings.EqualFold(meter, vcoreLabel))
}

func isFlexPerVCoreRow(item azureclient.PriceItem) bool {
	sku := strings.TrimSpace(item.SkuName)
	return strings.EqualFold(sku, flexOneVCoreSKU) || strings.EqualFold(sku, sqlMeterVCore)
}

func selectFlexStorage(items []azureclient.PriceItem, engine flexEngine) (azureclient.PriceItem, error) {
	return selectExactMeter(items, exactMeterSpec{
		service:     engine.serviceName,
		product:     engine.storageProduct,
		sku:         flexStorageSKU,
		exactSKU:    true,
		meter:       flexStorageMeter,
		unit:        sqlUnitGBMonth,
		notFoundFor: engine.label + " storage",
	})
}

func sameFlexPrice(items []azureclient.PriceItem, label, size string) (azureclient.PriceItem, error) {
	chosen := items[0]
	currency := itemCurrency(chosen)
	for _, item := range items[1:] {
		if item.RetailPrice != chosen.RetailPrice || itemCurrency(item) != currency {
			return azureclient.PriceItem{}, status.Errorf(
				codes.InvalidArgument,
				"ambiguous %s compute price for %s",
				label,
				size,
			)
		}
	}
	return chosen, nil
}

func flexBillingDetail(engine flexEngine, region string, spec flexServerSpec, rowShape string) string {
	haNote := ", one server, high availability off or not known"
	if spec.haEnabled {
		haNote = ", " + spec.haMode + " HA"
	}
	detail := fmt.Sprintf(
		"%s %s (%s compute) %g GB%s in %s. "+
			"Extra IOPS, throughput, performance tiers, backup storage, read replicas, "+
			"and extended support are not included.",
		engine.label,
		spec.size,
		rowShape,
		spec.sizeGB,
		haNote,
		region,
	)
	if len(spec.excludedFeatures) > 0 {
		detail += fmt.Sprintf(" Charge for %s is not included.", strings.Join(spec.excludedFeatures, ", "))
	}
	return detail
}

func hasTagWithPrefix(tags map[string]string, prefix string) bool {
	for key := range tags {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isPostgreSQLFlexResourceType(lower string) bool {
	switch lower {
	case postgresFlexSegment, classicPostgreSQLFlex, nativePostgreSQLFlex:
		return true
	default:
		return false
	}
}

func isMySQLFlexResourceType(lower string) bool {
	switch lower {
	case mysqlFlexSegment, classicMySQLFlex, nativeMySQLFlex:
		return true
	default:
		return false
	}
}
