package pricing

import (
	"context"
	"fmt"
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
	kindAKS = "aks"

	aksServiceName             = "Azure Kubernetes Service"
	aksResourceSegment         = "containerservice/kubernetescluster"
	canonicalKubernetesCluster = "containerservice/KubernetesCluster"

	aksMeterStandard = "Standard Uptime SLA"
	aksMeterLTS      = "Standard Long Term Support"
	aksMeterFree     = "FreeTierInfrastructureCost Uptime SLA"

	// aksFreeTierNote explains the zero control plane. The Retail Prices API
	// lists the Free meter at 0.05 USD per hour from 2026-10-01, while the
	// published AKS pricing page and the Pricing Calculator still show the Free
	// tier as having no control-plane charge.
	aksFreeTierNote = "Free control plane priced at 0: the published AKS pricing page lists no " +
		"Free-tier charge, so the retail meter " + aksMeterFree + " is not billed"

	aksDefaultTierNote = "tier not set; priced as Azure's default, Free"

	aksStandalonePoolNote = "standalone AgentPool and KubernetesClusterNodePool resources are not included"

	aksTierFree     = "free"
	aksTierStandard = "standard"
	aksTierPremium  = "premium"
	aksTierTag      = "tier"
	aksSupportTag   = "support"
	aksSupportLTS   = "lts"

	aksLabelFree     = "Free"
	aksLabelStandard = "Standard"
	aksLabelLTS      = "Standard Long Term Support"
	aksLabelPremium  = "Premium"

	aksComponentControlPlane = "control_plane"
	aksNodePoolKeyPrefix     = "node_pool_"
	aksBreakdownKeyMaxLen    = 64

	aksWindowsNodeType = "azure:compute/windowsVirtualMachine:WindowsVirtualMachine"
)

// quoteAKS prices the control plane from the AKS retail page and each node
// pool as one on-demand VM times the pool count. unitPrice stays the control
// plane hourly retailPrice.
func (c *Calculator) quoteAKS(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID string,
	includeLifecycle bool,
) (monthlyQuote, error) {
	region := descriptorRegion(resource)
	if region == "" {
		return monthlyQuote{}, missingFieldsError([]string{missingFieldRegion})
	}
	meter, tierLabel, tierDefaulted, err := aksControlPlane(resource)
	if err != nil {
		return monthlyQuote{}, err
	}
	pools, countInput, err := aksNodePools(resource.GetTags())
	if err != nil {
		return monthlyQuote{}, err
	}

	if tierLabel == aksLabelFree {
		return c.aksQuote(ctx, resource, taskID, aksQuoteInput{
			region:           region,
			tierLabel:        tierLabel,
			tierDefaulted:    tierDefaulted,
			poolCountInput:   countInput,
			includeLifecycle: includeLifecycle,
			item: azureclient.PriceItem{
				CurrencyCode:  descriptorCurrency(resource),
				UnitOfMeasure: appServiceUnitHour,
			},
			pools: pools,
		})
	}

	result, err := c.fetchServicePrices(ctx, resource, aksServiceName, taskID)
	if err != nil {
		return monthlyQuote{}, err
	}
	item, err := selectAKSControlPlane(result.Items, meter)
	if err != nil {
		return monthlyQuote{}, aksStatus(err)
	}
	return c.aksQuote(ctx, resource, taskID, aksQuoteInput{
		region:           region,
		tierLabel:        tierLabel,
		tierDefaulted:    tierDefaulted,
		poolCountInput:   countInput,
		includeLifecycle: includeLifecycle,
		item:             item,
		aksItems:         result.Items,
		expiresAt:        result.ExpiresAt,
		pools:            pools,
	})
}

type aksQuoteInput struct {
	region           string
	tierLabel        string
	tierDefaulted    bool
	poolCountInput   string
	includeLifecycle bool
	item             azureclient.PriceItem
	aksItems         []azureclient.PriceItem
	expiresAt        time.Time
	pools            []aksPool
}

func (c *Calculator) aksQuote(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID string,
	in aksQuoteInput,
) (monthlyQuote, error) {
	controlMonthly := in.item.RetailPrice * pluginsdk.HoursPerMonth
	components := map[string]float64{aksComponentControlPlane: controlMonthly}
	meters := []quoteMeter{{
		key:   aksComponentControlPlane,
		price: in.item.RetailPrice,
		unit:  in.item.UnitOfMeasure,
	}}
	total := controlMonthly
	var nodePoolsTotal float64
	expires := in.expiresAt
	currency := itemCurrency(in.item)

	for _, pool := range in.pools {
		cost, poolExpires, meter, err := c.aksPoolCost(ctx, resource, taskID, in.region, currency, pool)
		if err != nil {
			return monthlyQuote{}, err
		}
		key, err := aksComponentKey(pool.name)
		if err != nil {
			return monthlyQuote{}, err
		}
		if _, exists := components[key]; exists {
			return monthlyQuote{}, status.Errorf(codes.InvalidArgument, "duplicate node pool %q", key)
		}
		components[key] = cost
		meter.key = key
		meters = append(meters, meter)
		nodePoolsTotal += cost
		total += cost
		expires = earlierTime(expires, poolExpires)
	}

	var lifecycle *finfocusv1.SupportLifecycle
	if in.includeLifecycle {
		lifecycle = c.aksSupportLifecycle(ctx, resource, aksLifecycleInput{
			tierLabel:      in.tierLabel,
			region:         in.region,
			currency:       currency,
			standardTotal:  total,
			nodePoolsTotal: nodePoolsTotal,
			aksItems:       in.aksItems,
			taskID:         taskID,
		})
	}

	return monthlyQuote{
		unitPrice:         in.item.RetailPrice,
		monthly:           total,
		currency:          currency,
		billingDetail:     aksBillingDetail(in.tierLabel, in.region, in.tierDefaulted, in.pools),
		components:        components,
		expiresAt:         expires,
		region:            in.region,
		sku:               in.tierLabel,
		resourceType:      resource.GetResourceType(),
		meters:            meters,
		supportLifecycle:  lifecycle,
		aksPoolCountInput: in.poolCountInput,
	}, nil
}

func (c *Calculator) aksPoolCost(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID, region, currency string,
	pool aksPool,
) (float64, time.Time, quoteMeter, error) {
	quote, err := c.quoteVM(ctx, aksNodeResource(resource, region, pool), taskID)
	if err != nil {
		return 0, time.Time{}, quoteMeter{}, err
	}
	if quote.currency != currency {
		return 0, time.Time{}, quoteMeter{}, status.Error(
			codes.InvalidArgument,
			"aks node currency does not match the control plane",
		)
	}
	meter := quoteMeter{price: quote.unitPrice, unit: appServiceUnitHour}
	if len(quote.meters) > 0 {
		meter = quote.meters[0]
		meter.key = ""
	}
	return quote.monthly * float64(pool.count), quote.expiresAt, meter, nil
}

// aksControlPlane reads the tier with aksTier. Premium always bills the
// Standard Long Term Support meter, because long term support needs Premium.
// Tag support=lts on Standard also selects it. Pulumi
// supportPlan=AKSLongTermSupport on Standard is InvalidArgument, as Azure
// refuses it, and either support value on Free is InvalidArgument. Any other
// tier, including Automatic and Base, is rejected. Free returns its meter name
// for the note only; quoteAKS prices it at 0. With no tier set the cluster is
// Free, Azure's default, and the third result is true.
func aksControlPlane(resource *finfocusv1.ResourceDescriptor) (string, string, bool, error) {
	raw := aksTier(resource)
	defaulted := false
	if raw == "" {
		if aksTierUnknown(resource) {
			return "", "", false, missingFieldsError([]string{aksTierTag})
		}
		raw = aksLabelFree
		defaulted = true
	}

	support, fromSupportPlan := aksSupport(resource.GetTags())
	lts := support != ""
	switch strings.ToLower(raw) {
	case aksTierPremium:
		return aksMeterLTS, aksLabelPremium, false, nil
	case aksTierFree:
		if lts {
			return "", "", false, status.Errorf(
				codes.InvalidArgument,
				"support %q is invalid for tier %q",
				support,
				raw,
			)
		}
		return aksMeterFree, aksLabelFree, defaulted, nil
	case aksTierStandard:
		if fromSupportPlan {
			return "", "", false, status.Errorf(
				codes.InvalidArgument,
				"%s %q needs tier Premium, not %q",
				aksSupportPlanTag,
				support,
				raw,
			)
		}
		if lts {
			return aksMeterLTS, aksLabelLTS, false, nil
		}
		return aksMeterStandard, aksLabelStandard, false, nil
	default:
		return "", "", false, status.Errorf(codes.InvalidArgument, "unsupported tier %q", raw)
	}
}

// selectAKSControlPlane keeps the Consumption row in force now for meter.
// Product is Azure Kubernetes Service, unit 1 Hour. Differing prices in force
// are an error that names the meter. Prices are not averaged.
func selectAKSControlPlane(items []azureclient.PriceItem, meter string) (azureclient.PriceItem, error) {
	matched := aksMeterRows(items, meter)
	if len(matched) == 0 {
		return azureclient.PriceItem{}, fmt.Errorf(
			"no aks price for meter %s: %w",
			meter,
			azureclient.ErrNotFound,
		)
	}
	open := aksOpenRows(matched)
	if len(open) == 0 {
		return azureclient.PriceItem{}, status.Errorf(
			codes.InvalidArgument,
			"no open price for meter %s",
			meter,
		)
	}
	return aksSameOpenPrice(open, meter)
}

func aksMeterRows(items []azureclient.PriceItem, meter string) []azureclient.PriceItem {
	matched := make([]azureclient.PriceItem, 0, len(items))
	for i := range items {
		item := items[i]
		if item.ProductName != aksServiceName || item.MeterName != meter {
			continue
		}
		if item.UnitOfMeasure != appServiceUnitHour || item.Type != storagePriceTypeConsumption {
			continue
		}
		matched = append(matched, item)
	}
	return matched
}

func aksOpenRows(items []azureclient.PriceItem) []azureclient.PriceItem {
	now := time.Now()
	open := make([]azureclient.PriceItem, 0, len(items))
	for _, item := range items {
		if item.InForce(now) {
			open = append(open, item)
		}
	}
	return open
}

func aksSameOpenPrice(items []azureclient.PriceItem, meter string) (azureclient.PriceItem, error) {
	chosen := items[0]
	currency := itemCurrency(chosen)
	for _, item := range items[1:] {
		if item.RetailPrice != chosen.RetailPrice || itemCurrency(item) != currency {
			return azureclient.PriceItem{}, status.Errorf(
				codes.InvalidArgument,
				"ambiguous price for meter %s",
				meter,
			)
		}
	}
	return chosen, nil
}

type aksPool struct {
	name     string
	sku      string
	count    int
	windows  bool
	priority string
	note     string
}

// aksNodePools reads the pools from the first source present: node_pool_N_*
// tags, agentPoolProfiles, then defaultNodePool. The second result names the
// usage input that sets their node count.
func aksNodePools(tags map[string]string) ([]aksPool, string, error) {
	maxIndex := 0
	for key, value := range tags {
		if strings.TrimSpace(value) == "" {
			continue
		}
		index, ok := aksPoolIndex(key)
		if ok && index > maxIndex {
			maxIndex = index
		}
	}

	if maxIndex == 0 {
		pools, err := aksAgentPoolProfiles(tags)
		if err != nil || len(pools) > 0 {
			return pools, aksAgentPoolCountInput, err
		}
		pools, err = aksDefaultNodePool(tags)
		if err != nil || len(pools) > 0 {
			return pools, aksDefaultPoolCountInput, err
		}
		return nil, aksAgentPoolCountInput, nil
	}

	pools := make([]aksPool, 0, maxIndex)
	for index := 1; index <= maxIndex; index++ {
		pool, present, err := aksPoolAt(tags, index)
		if err != nil {
			return nil, aksTagPoolCountInput, err
		}
		if !present {
			return nil, aksTagPoolCountInput, status.Errorf(
				codes.InvalidArgument,
				"node pool gap: node_pool_%d without node_pool_%d",
				maxIndex,
				index,
			)
		}
		pools = append(pools, pool)
	}
	return pools, aksTagPoolCountInput, nil
}

func aksPoolAt(tags map[string]string, index int) (aksPool, bool, error) {
	skuKey := aksPoolTag(index, "sku")
	countKey := aksPoolTag(index, "count")
	nameKey := aksPoolTag(index, "name")
	sku := strings.TrimSpace(tags[skuKey])
	countRaw := strings.TrimSpace(tags[countKey])
	name := strings.TrimSpace(tags[nameKey])
	if sku == "" && countRaw == "" && name == "" {
		return aksPool{}, false, nil
	}
	if sku == "" {
		return aksPool{}, true, status.Errorf(codes.InvalidArgument, "missing %s", skuKey)
	}
	count, err := aksPoolCount(countKey, countRaw)
	if err != nil {
		return aksPool{}, true, err
	}
	if name == "" {
		name = fmt.Sprintf("pool_%d", index)
	}
	return aksPool{name: name, sku: sku, count: count}, true, nil
}

func aksPoolCount(countKey, countRaw string) (int, error) {
	if countRaw == "" {
		return 0, status.Errorf(codes.InvalidArgument, "invalid %s", countKey)
	}
	count, err := strconv.Atoi(countRaw)
	if err != nil || count < 1 {
		return 0, status.Errorf(codes.InvalidArgument, "invalid %s %q", countKey, countRaw)
	}
	return count, nil
}

func aksPoolTag(index int, suffix string) string {
	return fmt.Sprintf("node_pool_%d_%s", index, suffix)
}

func aksPoolIndex(key string) (int, bool) {
	rest, ok := strings.CutPrefix(key, aksNodePoolKeyPrefix)
	if !ok {
		return 0, false
	}
	number, suffix, ok := strings.Cut(rest, "_")
	if !ok || !aksPoolSuffix(suffix) {
		return 0, false
	}
	index, err := strconv.Atoi(number)
	if err != nil || index < 1 {
		return 0, false
	}
	return index, true
}

func aksPoolSuffix(suffix string) bool {
	switch suffix {
	case tagSKU, "count", "name":
		return true
	default:
		return false
	}
}

func aksNodeResource(
	resource *finfocusv1.ResourceDescriptor,
	region string,
	pool aksPool,
) *finfocusv1.ResourceDescriptor {
	node := &finfocusv1.ResourceDescriptor{
		Region: region,
		Sku:    pool.sku,
	}
	tags := map[string]string{}
	if currency := firstNonEmptyTag(resource.GetTags(), "currency", "currencyCode"); currency != "" {
		tags["currency"] = currency
	}
	if pool.windows {
		node.ResourceType = aksWindowsNodeType
	}
	if pool.priority != "" {
		tags["priority"] = pool.priority
	}
	if len(tags) > 0 {
		node.Tags = tags
	}
	return node
}

func aksComponentKey(name string) (string, error) {
	snake := aksSnake(name)
	key := aksNodePoolKeyPrefix + snake
	if snake == "" || len(key) > aksBreakdownKeyMaxLen {
		return "", status.Errorf(codes.InvalidArgument, "invalid node pool name %q", name)
	}
	return key, nil
}

func aksSnake(name string) string {
	var b strings.Builder
	underscore := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			underscore = false
			continue
		}
		if b.Len() == 0 || underscore {
			continue
		}
		b.WriteByte('_')
		underscore = true
	}
	return strings.TrimSuffix(b.String(), "_")
}

func aksBillingDetail(tier, region string, tierDefaulted bool, pools []aksPool) string {
	var parts []string
	if len(pools) == 0 {
		parts = append(parts, fmt.Sprintf(
			"AKS %s control plane in %s, 730 hrs/month; node pools not included "+
				"(only inline agentPoolProfiles and defaultNodePool are priced; "+aksStandalonePoolNote+")",
			tier,
			region,
		))
	} else {
		parts = append(parts, fmt.Sprintf(
			"AKS %s control plane and node pools in %s, 730 hrs/month; "+
				aksStandalonePoolNote,
			tier,
			region,
		))
	}
	if tierDefaulted {
		parts = append(parts, aksDefaultTierNote)
	}
	if tier == aksLabelFree {
		parts = append(parts, aksFreeTierNote)
	}
	for _, pool := range pools {
		if pool.note != "" {
			parts = append(parts, pool.note)
		}
	}
	return strings.Join(parts, "; ")
}

func earlierTime(left, right time.Time) time.Time {
	if left.IsZero() || (!right.IsZero() && right.Before(left)) {
		return right
	}
	return left
}

func aksStatus(err error) error {
	if err == nil || status.Code(err) != codes.Unknown {
		return err
	}
	return MapToGRPCStatus(err).Err()
}

func isAKSResourceType(lower string) bool {
	return resourceSegment(lower, aksResourceSegment) ||
		tokenSuffix(lower, "containerservice", "managedcluster")
}
