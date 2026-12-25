package pricing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"math"
	"strings"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/currency"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
	"github.com/rshade/finfocus-plugin-azure-public/internal/estimation"
	"github.com/rshade/finfocus-plugin-azure-public/internal/logging"
)

const (
	taskRecommendations = "AZ-121"

	maxRecommendationTargetResources = 100

	minGenerationUpgradeSavingsFraction = 0.03
	// savingsFractionTolerance keeps an exact 3 percent saving, such as 0.12 to
	// 0.1164, from failing the comparison through float rounding.
	savingsFractionTolerance = 1e-9
	percentageMultiplier     = 100

	recommendationConfidenceUpgrade    = 0.7
	recommendationConfidenceRetirement = 0.9

	retirementHighDays   = 365
	retirementMediumDays = 730

	// recommendationPriceBudget caps all price lookups of one request, so slow
	// lookups cannot use up the two minutes FinFocus core allows per page and
	// lose the retirement warnings, which need no price.
	recommendationPriceBudget = time.Minute

	recommendationIDHashBytes = 16 // 32 lowercase hex characters.

	projectionPeriodDaily   = "daily"
	projectionPeriodMonthly = "monthly"
	projectionPeriodAnnual  = "annual"

	modTypeGenerationUpgrade = "generation_upgrade"
	modTypeSeriesRetirement  = "series_retirement"

	configKeyVMSize   = "vm_size"
	configKeyVMSeries = "vm_series"
)

var _ pluginsdk.RecommendationsProvider = (*Calculator)(nil)

// upgradePricer looks up prices for the generation upgrades of one request. It
// stops after the first failed lookup: the client has already retried, and a
// retry for each remaining VM would delay the whole answer.
type upgradePricer struct {
	calc    *Calculator
	log     zerolog.Logger
	stopped bool
}

type recommendationPeriod struct {
	name  string
	hours float64
}

// GetRecommendations returns generation-upgrade and series-retirement
// recommendations for Azure virtual machines and VM scale sets in
// req.target_resources.
func (c *Calculator) GetRecommendations(
	ctx context.Context,
	req *finfocusv1.GetRecommendationsRequest,
) (*finfocusv1.GetRecommendationsResponse, error) {
	log := logging.RequestLogger(ctx, c.logger)
	log.Info().Msg("handling GetRecommendations request")

	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if len(req.GetTargetResources()) > maxRecommendationTargetResources {
		return nil, status.Errorf(
			codes.InvalidArgument,
			"target_resources count %d exceeds maximum of %d",
			len(req.GetTargetResources()),
			maxRecommendationTargetResources,
		)
	}

	period, err := resolveProjectionPeriod(req.GetProjectionPeriod())
	if err != nil {
		return nil, err
	}
	if err = pluginsdk.ValidateRecommendationFilter(req.GetFilter()); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if token := req.GetPageToken(); token != "" {
		if _, err = pluginsdk.DecodePageToken(token); err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid page_token: %v", err)
		}
	}

	candidates, err := c.collectRecommendations(ctx, log, req.GetTargetResources(), period)
	if err != nil {
		return nil, err
	}

	filtered := pluginsdk.ApplyRecommendationFilter(candidates, req.GetFilter())
	visible := pluginsdk.ApplyRecommendationVisibility(filtered, pluginsdk.RecommendationVisibility{
		IncludeDismissed: req.GetIncludeDismissed(),
		ExcludedIDs:      req.GetExcludedRecommendationIds(),
	})

	ordered := visible
	sortBy := req.GetFilter().GetSortBy()
	if sortBy != finfocusv1.RecommendationSortBy_RECOMMENDATION_SORT_BY_UNSPECIFIED {
		ordered = pluginsdk.SortRecommendations(visible, sortBy, req.GetFilter().GetSortOrder())
	}

	page, nextToken, err := pluginsdk.PaginateRecommendations(ordered, req.GetPageSize(), req.GetPageToken())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	summary := pluginsdk.CalculateRecommendationSummary(page, period.name)

	log.Info().
		Int("target_count", len(req.GetTargetResources())).
		Int("recommendation_count", len(page)).
		Str("projection_period", period.name).
		Msg("GetRecommendations completed")

	return &finfocusv1.GetRecommendationsResponse{
		Recommendations: page,
		Summary:         summary,
		NextPageToken:   nextToken,
	}, nil
}

func resolveProjectionPeriod(raw string) (recommendationPeriod, error) {
	switch raw {
	case "", projectionPeriodMonthly:
		return recommendationPeriod{name: projectionPeriodMonthly, hours: pluginsdk.HoursPerMonth}, nil
	case projectionPeriodDaily:
		return recommendationPeriod{name: projectionPeriodDaily, hours: hoursPerDay}, nil
	case projectionPeriodAnnual:
		return recommendationPeriod{name: projectionPeriodAnnual, hours: estimation.HoursPerYear}, nil
	default:
		return recommendationPeriod{}, status.Errorf(
			codes.InvalidArgument,
			"unsupported projection_period %q: expected daily, monthly, or annual",
			raw,
		)
	}
}

// recommendationTarget is one VM to evaluate. tags are the tags as sent, before
// the merge with attributes, and are what a tag filter matches.
type recommendationTarget struct {
	resource *finfocusv1.ResourceDescriptor
	tags     map[string]string
}

// collectRecommendations lists every retirement warning before any upgrade.
// Price lookups can stop early, so the upgrades may be cut short. Being last,
// a shorter list keeps the position of every other item, and page offsets stay
// valid when the next page's call prices more VMs.
func (c *Calculator) collectRecommendations(
	ctx context.Context,
	log zerolog.Logger,
	resources []*finfocusv1.ResourceDescriptor,
	period recommendationPeriod,
) ([]*finfocusv1.Recommendation, error) {
	if err := ctx.Err(); err != nil {
		return nil, MapToGRPCStatus(err).Err()
	}
	nowUTC := c.currentTimeUTC()
	targets := recommendationTargets(log, resources)
	seen := make(map[string]struct{}, len(targets))
	recs := make([]*finfocusv1.Recommendation, 0, len(targets))

	for _, target := range targets {
		recs = appendUniqueRecommendation(recs, seen, c.recommendSeriesRetirement(target, period, nowUTC))
	}

	pricer := &upgradePricer{calc: c, log: log}
	priceCtx, cancel := context.WithTimeout(ctx, c.priceBudget())
	defer cancel()
	for _, target := range targets {
		upgrade := pricer.recommendGenerationUpgrade(priceCtx, target, period)
		if err := ctx.Err(); err != nil {
			return nil, MapToGRPCStatus(err).Err()
		}
		recs = appendUniqueRecommendation(recs, seen, upgrade)
	}
	return recs, nil
}

func recommendationTargets(
	log zerolog.Logger,
	resources []*finfocusv1.ResourceDescriptor,
) []recommendationTarget {
	targets := make([]recommendationTarget, 0, len(resources))
	for _, raw := range resources {
		if raw == nil {
			log.Debug().Msg("skipping nil target resource")
			continue
		}
		resource, err := withAttributeTags(raw)
		if err != nil {
			log.Warn().Err(err).Msg("skipping target resource over descriptor limits")
			continue
		}
		kind, err := classifyResource(resource)
		if err != nil || kind != kindVM {
			log.Debug().
				Str("provider", resource.GetProvider()).
				Str("resource_type", resource.GetResourceType()).
				Err(err).
				Msg("skipping non-VM target resource")
			continue
		}
		targets = append(targets, recommendationTarget{resource: resource, tags: raw.GetTags()})
	}
	return targets
}

func appendUniqueRecommendation(
	recs []*finfocusv1.Recommendation,
	seen map[string]struct{},
	rec *finfocusv1.Recommendation,
) []*finfocusv1.Recommendation {
	if rec == nil {
		return recs
	}
	id := rec.GetId()
	if _, dup := seen[id]; dup {
		return recs
	}
	seen[id] = struct{}{}
	return append(recs, rec)
}

func (p *upgradePricer) recommendGenerationUpgrade(
	ctx context.Context,
	target recommendationTarget,
	period recommendationPeriod,
) *finfocusv1.Recommendation {
	if p.stopped || p.calc.cachedClient == nil {
		return nil
	}
	pair, ok := lookupVMGenerationUpgrade(vmSKU(target.resource))
	if !ok {
		return nil
	}
	region := vmRecommendationRegion(target.resource)
	if region == "" {
		return nil
	}
	count, eligible := vmUpgradeEligibility(target.resource)
	if !eligible {
		return nil
	}

	windows := vmOSWindows(target.resource)
	_, hybrid := vmHybridLicense(target.resource)
	windowsMeter := windows && !hybrid

	service := firstNonEmptyTag(target.resource.GetTags(), "service", "serviceName")
	if service == "" {
		service = defaultServiceName
	}
	reqCurrency := descriptorCurrency(target.resource)

	currentPrice, ok := p.lookup(ctx, azureclient.PriceQuery{
		ArmRegionName: region,
		ArmSkuName:    pair.source,
		ServiceName:   service,
		CurrencyCode:  reqCurrency,
	}, windowsMeter)
	if !ok {
		return nil
	}

	targetPrice, ok := p.lookup(ctx, azureclient.PriceQuery{
		ArmRegionName: region,
		ArmSkuName:    pair.target,
		ServiceName:   service,
		CurrencyCode:  reqCurrency,
	}, windowsMeter)
	if !ok {
		return nil
	}

	if currentPrice.currency != targetPrice.currency {
		p.log.Warn().
			Str("region", region).
			Str("source_sku", pair.source).
			Str("target_sku", pair.target).
			Str("source_currency", currentPrice.currency).
			Str("target_currency", targetPrice.currency).
			Msg("skipping generation upgrade: currency mismatch")
		return nil
	}

	return buildGenerationUpgradeRecommendation(target, region, pair, currentPrice, targetPrice, count, period)
}

func vmUpgradeEligibility(target *finfocusv1.ResourceDescriptor) (int, bool) {
	spot, err := descriptorSpot(target)
	if err != nil || spot {
		return 0, false
	}
	count, err := vmInstanceCount(target.GetTags())
	if err != nil || count == 0 {
		return 0, false
	}
	return count, true
}

func (p *upgradePricer) lookup(
	ctx context.Context,
	query azureclient.PriceQuery,
	windowsMeter bool,
) (vmPriceQuote, bool) {
	quoted, err := p.calc.fetchVMPrice(ctx, query, false, windowsMeter, taskRecommendations)
	if err == nil {
		return quoted, true
	}
	if status.Code(err) == codes.NotFound {
		p.log.Debug().
			Str("region", query.ArmRegionName).
			Str("sku", query.ArmSkuName).
			Msg("skipping generation upgrade: VM price not found")
		return vmPriceQuote{}, false
	}
	p.stopped = true
	p.log.Warn().
		Str("region", query.ArmRegionName).
		Str("sku", query.ArmSkuName).
		Err(err).
		Msg("VM price lookup failed: no more generation upgrades in this request")
	return vmPriceQuote{}, false
}

func (c *Calculator) priceBudget() time.Duration {
	if c.recommendationBudget > 0 {
		return c.recommendationBudget
	}
	return recommendationPriceBudget
}

func buildGenerationUpgradeRecommendation(
	target recommendationTarget,
	region string,
	pair vmGenerationPair,
	currentPrice, targetPrice vmPriceQuote,
	count int,
	period recommendationPeriod,
) *finfocusv1.Recommendation {
	if !validUpgradePrices(currentPrice.unitPrice, targetPrice.unitPrice) {
		return nil
	}

	savingsFraction := (currentPrice.unitPrice - targetPrice.unitPrice) / currentPrice.unitPrice
	if savingsFraction < minGenerationUpgradeSavingsFraction-savingsFractionTolerance {
		return nil
	}

	multiplier := period.hours * float64(count)
	currentCost := currentPrice.unitPrice * multiplier
	projectedCost := targetPrice.unitPrice * multiplier
	estimatedSavings := currentCost - projectedCost
	savingsPercentage := savingsFraction * percentageMultiplier

	resInfo := buildResourceRecommendationInfo(target, region, pair.source)
	confidence := recommendationConfidenceUpgrade
	primaryReason := finfocusv1.RecommendationReason_RECOMMENDATION_REASON_UNSPECIFIED
	if pair.retiring {
		primaryReason = finfocusv1.RecommendationReason_RECOMMENDATION_REASON_OBSOLETE_GENERATION
	}

	return &finfocusv1.Recommendation{
		Id:         recommendationID(modTypeGenerationUpgrade, resInfo.GetId(), region, pair.source, pair.target),
		Category:   finfocusv1.RecommendationCategory_RECOMMENDATION_CATEGORY_COST,
		ActionType: finfocusv1.RecommendationActionType_RECOMMENDATION_ACTION_TYPE_MODIFY,
		Resource:   resInfo,
		ActionDetail: &finfocusv1.Recommendation_Modify{
			Modify: &finfocusv1.ModifyAction{
				ModificationType:  modTypeGenerationUpgrade,
				CurrentConfig:     map[string]string{configKeyVMSize: pair.source},
				RecommendedConfig: map[string]string{configKeyVMSize: pair.target},
			},
		},
		Impact: &finfocusv1.RecommendationImpact{
			CurrentCost:       currentCost,
			ProjectedCost:     projectedCost,
			EstimatedSavings:  estimatedSavings,
			SavingsPercentage: savingsPercentage,
			Currency:          validRecommendationCurrency(currentPrice.currency),
			ProjectionPeriod:  period.name,
		},
		Priority:        finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_MEDIUM,
		ConfidenceScore: &confidence,
		PrimaryReason:   primaryReason,
		Source:          PluginInfo().Name,
		Description: fmt.Sprintf(
			"Move from %s to %s to lower the VM's list price",
			pair.source,
			pair.target,
		),
		Reasoning: generationUpgradeReasoning(pair),
	}
}

func validUpgradePrices(currentUnit, targetUnit float64) bool {
	if math.IsNaN(currentUnit) || math.IsInf(currentUnit, 0) || currentUnit <= 0 {
		return false
	}
	if math.IsNaN(targetUnit) || math.IsInf(targetUnit, 0) || targetUnit <= 0 {
		return false
	}
	return true
}

func generationUpgradeReasoning(pair vmGenerationPair) []string {
	sourceSpec := vmSizeSpecs[pair.source]
	targetSpec := vmSizeSpecs[pair.target]

	reasons := []string{
		"Compares public on-demand list prices only; reservations, savings plans, and negotiated discounts are not included",
		"The CPU changes from Intel to AMD, so test the workload before resizing",
	}
	if targetSpec.maxDataDisks < sourceSpec.maxDataDisks {
		reasons = append(reasons, fmt.Sprintf(
			"Attached disk limit: the maximum number of data disks drops from %d to %d",
			sourceSpec.maxDataDisks,
			targetSpec.maxDataDisks,
		))
	}
	if targetSpec.maxNICs < sourceSpec.maxNICs {
		reasons = append(reasons, fmt.Sprintf(
			"Network interface limit: the maximum number of network interfaces drops from %d to %d",
			sourceSpec.maxNICs,
			targetSpec.maxNICs,
		))
	}
	if targetSpec.tempDiskGiB < sourceSpec.tempDiskGiB {
		reasons = append(reasons, fmt.Sprintf(
			"Temporary disk limit: the temp disk size drops from %d GiB to %d GiB",
			sourceSpec.tempDiskGiB,
			targetSpec.tempDiskGiB,
		))
	}
	if pair.dv2Source {
		reasons = append(reasons, "CPU performance per vCPU may differ, so test CPU-heavy work before resizing")
	}
	return reasons
}

func (c *Calculator) recommendSeriesRetirement(
	target recommendationTarget,
	period recommendationPeriod,
	nowUTC time.Time,
) *finfocusv1.Recommendation {
	rawSKU := vmSKU(target.resource)
	ret, ok := lookupVMRetirement(rawSKU)
	if !ok {
		return nil
	}

	region := vmRecommendationRegion(target.resource)
	if ret.commercialOnly && !isCommercialRegion(region) {
		return nil
	}
	canonicalSize := canonicalVMSize(rawSKU)
	resInfo := buildResourceRecommendationInfo(target, region, canonicalSize)

	retired := !nowUTC.Before(ret.date)
	priority := retirementPriority(ret.date, nowUTC)
	dateStr := ret.date.Format(time.DateOnly)

	description := fmt.Sprintf(
		"Azure retires the %s series on %s; plan a move to a newer series",
		ret.series,
		dateStr,
	)
	if retired {
		description = fmt.Sprintf(
			"Azure retired the %s series on %s; move to a supported series",
			ret.series,
			dateStr,
		)
	}

	var recommendedCfg map[string]string
	if ret.replacements != "" {
		recommendedCfg = map[string]string{configKeyVMSeries: ret.replacements}
	}

	confidence := recommendationConfidenceRetirement
	return &finfocusv1.Recommendation{
		Id:         recommendationID(modTypeSeriesRetirement, resInfo.GetId(), region, canonicalSize, ret.series),
		Category:   finfocusv1.RecommendationCategory_RECOMMENDATION_CATEGORY_RELIABILITY,
		ActionType: finfocusv1.RecommendationActionType_RECOMMENDATION_ACTION_TYPE_MIGRATE,
		Resource:   resInfo,
		ActionDetail: &finfocusv1.Recommendation_Modify{
			Modify: &finfocusv1.ModifyAction{
				ModificationType: modTypeSeriesRetirement,
				CurrentConfig: map[string]string{
					configKeyVMSize:   canonicalSize,
					configKeyVMSeries: ret.series,
				},
				RecommendedConfig: recommendedCfg,
			},
		},
		Impact: &finfocusv1.RecommendationImpact{
			EstimatedSavings: 0,
			Currency:         validRecommendationCurrency(descriptorCurrency(target.resource)),
			ProjectionPeriod: period.name,
		},
		Priority:        priority,
		ConfidenceScore: &confidence,
		PrimaryReason:   finfocusv1.RecommendationReason_RECOMMENDATION_REASON_OBSOLETE_GENERATION,
		Source:          PluginInfo().Name,
		Description:     description,
		Reasoning:       seriesRetirementReasoning(ret, retired),
	}
}

func retirementPriority(retireDate, nowUTC time.Time) finfocusv1.RecommendationPriority {
	if !nowUTC.Before(retireDate) {
		return finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_CRITICAL
	}
	remaining := retireDate.Sub(nowUTC)
	if remaining <= retirementHighDays*hoursPerDay*time.Hour {
		return finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_HIGH
	}
	if remaining <= retirementMediumDays*hoursPerDay*time.Hour {
		return finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_MEDIUM
	}
	return finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_LOW
}

func seriesRetirementReasoning(ret vmSeriesRetirement, retired bool) []string {
	deallocLine := "Virtual machines still on this series at retirement will be deallocated"
	if retired {
		deallocLine = "Virtual machines remaining on this retired series are deallocated"
	}
	reasons := []string{deallocLine}

	if ret.restricted {
		reasons = append(
			reasons,
			"New subscriptions can't deploy this series, and Azure doesn't approve more quota for it",
		)
	}
	if ret.replacements == "" {
		reasons = append(
			reasons,
			fmt.Sprintf("See Microsoft's retirement page for replacement options: %s", vmRetirementsSourceURL),
		)
	}
	reasons = append(
		reasons,
		fmt.Sprintf(
			"Retirement date from Microsoft Azure VM lifecycle documentation (%s, read %s)",
			vmRetirementsSourceURL,
			vmRetirementsReadDate,
		),
		"This warning claims no saving",
	)
	return reasons
}

func buildResourceRecommendationInfo(
	target recommendationTarget,
	region, size string,
) *finfocusv1.ResourceRecommendationInfo {
	resourceType := strings.TrimSpace(target.resource.GetResourceType())
	id := strings.TrimSpace(target.resource.GetId())
	if id == "" {
		id = fmt.Sprintf("%s/%s/%s", resourceType, strings.ToLower(region), size)
	}
	return &finfocusv1.ResourceRecommendationInfo{
		Id:           id,
		Provider:     providerAzure,
		ResourceType: resourceType,
		Region:       region,
		Sku:          size,
		Tags:         maps.Clone(target.tags),
	}
}

func vmRecommendationRegion(target *finfocusv1.ResourceDescriptor) string {
	region := descriptorRegion(target)
	if region == pulumiUnknownValue {
		return ""
	}
	return region
}

func validRecommendationCurrency(raw string) string {
	code := strings.ToUpper(strings.TrimSpace(raw))
	if currency.IsValid(code) {
		return code
	}
	return defaultCurrency
}

func recommendationID(kind, resourceID, region, currentSize, target string) string {
	h := sha256.New()
	fields := []string{
		kind,
		resourceID,
		strings.ToLower(strings.TrimSpace(region)),
		currentSize,
		target,
	}
	for _, field := range fields {
		_, _ = fmt.Fprintf(h, "%d:%s\x00", len(field), field)
	}
	sum := h.Sum(nil)
	return PluginInfo().Name + "-" + hex.EncodeToString(sum[:recommendationIDHashBytes])
}
