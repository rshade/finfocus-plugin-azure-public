package pricing

import (
	"context"
	"fmt"
	"strings"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
	"github.com/rshade/finfocus-plugin-azure-public/internal/estimation"
)

const (
	kindContainerRegistry = "containerregistry"

	acrServiceName             = "Container Registry"
	acrProductName             = "Container Registry"
	acrSegment                 = "containerregistry/registry"
	canonicalContainerRegistry = "containerregistry/Registry"
	classicACRLower            = "azure:containerservice/registry:registry"
	nativeACRLower             = "azure-native:containerregistry:registry"

	acrTierBasic    = "Basic"
	acrTierStandard = "Standard"
	acrTierPremium  = "Premium"

	acrIncludedBasicGB    = 10.0
	acrIncludedStandardGB = 100.0
	acrIncludedPremiumGB  = 500.0

	acrUnitPerDay         = "1/Day"
	acrMeterDataStored    = "Data Stored"
	acrComponentRegistry  = "registry"
	acrTagGeoreplications = "georeplications"
)

type containerRegistrySpec struct {
	tier              string
	includedGB        float64
	sizeGB            float64
	sizeSet           bool
	hasGeoreplication bool
}

func (c *Calculator) quoteContainerRegistry(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID string,
) (monthlyQuote, error) {
	spec, err := resolveContainerRegistrySpec(resource)
	if err != nil {
		return monthlyQuote{}, err
	}
	region := descriptorRegion(resource)
	if reqErr := requireRegionAndField(region, spec.tier, tagSKU); reqErr != nil {
		return monthlyQuote{}, reqErr
	}

	page, err := c.fetchPrices(ctx, azureclient.PriceQuery{
		ArmRegionName: region,
		ServiceName:   acrServiceName,
		ProductName:   acrProductName,
		CurrencyCode:  descriptorCurrency(resource),
	}, taskID)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return monthlyQuote{}, status.Errorf(
				codes.NotFound,
				"no Azure Container Registry price for %s in %s",
				spec.tier,
				region,
			)
		}
		return monthlyQuote{}, err
	}

	return buildContainerRegistryQuote(resource, region, spec, page)
}

func buildContainerRegistryQuote(
	resource *finfocusv1.ResourceDescriptor,
	region string,
	spec containerRegistrySpec,
	page azureclient.CachedResult,
) (monthlyQuote, error) {
	regItem, err := selectExactMeter(page.Items, exactMeterSpec{
		service:     acrServiceName,
		product:     acrProductName,
		sku:         spec.tier,
		exactSKU:    true,
		meter:       spec.tier + " Registry Unit",
		unit:        acrUnitPerDay,
		notFoundFor: fmt.Sprintf("Azure Container Registry %s in %s", spec.tier, region),
	})
	if err != nil {
		return monthlyQuote{}, loadBalancerStatus(err)
	}

	registryMonthly := regItem.RetailPrice * estimation.DaysPerMonth
	components := map[string]float64{acrComponentRegistry: registryMonthly}
	meters := []quoteMeter{{
		key:   acrComponentRegistry,
		price: regItem.RetailPrice,
		unit:  regItem.UnitOfMeasure,
	}}
	monthly := registryMonthly

	overageGB := 0.0
	if spec.sizeSet && spec.sizeGB > spec.includedGB {
		overageGB = spec.sizeGB - spec.includedGB
	}
	if overageGB > 0 {
		storageItem, storageErr := selectExactMeter(page.Items, exactMeterSpec{
			service:     acrServiceName,
			product:     acrProductName,
			sku:         spec.tier,
			exactSKU:    true,
			meter:       acrMeterDataStored,
			unit:        storageUnitGBMonth,
			notFoundFor: fmt.Sprintf("Azure Container Registry %s storage in %s", spec.tier, region),
		})
		if storageErr != nil {
			return monthlyQuote{}, loadBalancerStatus(storageErr)
		}
		if itemCurrency(storageItem) != itemCurrency(regItem) {
			return monthlyQuote{}, status.Errorf(
				codes.InvalidArgument,
				"Azure Container Registry meters use different currencies (%s vs %s)",
				itemCurrency(regItem),
				itemCurrency(storageItem),
			)
		}
		storageMonthly := overageGB * storageItem.RetailPrice
		components[breakdownStorage] = storageMonthly
		meters = append(meters, quoteMeter{
			key:   breakdownStorage,
			price: storageItem.RetailPrice,
			unit:  storageItem.UnitOfMeasure,
		})
		monthly += storageMonthly
	}

	quote := meterQuote(
		resource,
		spec.tier,
		itemCurrency(regItem),
		containerRegistryBillingDetail(region, spec, overageGB),
		monthly,
		page.ExpiresAt,
		components,
	)
	quote.unitPrice = regItem.RetailPrice
	quote.meters = meters
	return quote, nil
}

func resolveContainerRegistrySpec(resource *finfocusv1.ResourceDescriptor) (containerRegistrySpec, error) {
	tags := resource.GetTags()
	sizeGB, sizeSet, err := parseContainerRegistrySizeGB(tags)
	if err != nil {
		return containerRegistrySpec{}, err
	}
	hasGeorep := strings.TrimSpace(tags[acrTagGeoreplications]) != pulumiUnknownValue &&
		hasBlockTag(tags, acrTagGeoreplications)

	rawSKU := declaredSKU(resource, redisTagSKUDotName)
	if strings.HasPrefix(rawSKU, "map[") {
		rawSKU = ""
	}
	if rawSKU == "" {
		return containerRegistrySpec{
			sizeGB:            sizeGB,
			sizeSet:           sizeSet,
			hasGeoreplication: hasGeorep,
		}, nil
	}

	tier, includedGB, ok := containerRegistryTierMeta(rawSKU)
	if !ok {
		return containerRegistrySpec{}, status.Errorf(
			codes.InvalidArgument,
			"unsupported Azure Container Registry sku %q; accepted tiers are Basic, Standard, Premium",
			rawSKU,
		)
	}
	return containerRegistrySpec{
		tier:              tier,
		includedGB:        includedGB,
		sizeGB:            sizeGB,
		sizeSet:           sizeSet,
		hasGeoreplication: hasGeorep,
	}, nil
}

func containerRegistryTierMeta(raw string) (string, float64, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case strings.ToLower(acrTierBasic):
		return acrTierBasic, acrIncludedBasicGB, true
	case strings.ToLower(acrTierStandard):
		return acrTierStandard, acrIncludedStandardGB, true
	case strings.ToLower(acrTierPremium):
		return acrTierPremium, acrIncludedPremiumGB, true
	default:
		return "", 0, false
	}
}

func parseContainerRegistrySizeGB(tags map[string]string) (float64, bool, error) {
	raw := pulumiTag(tags, tagSizeGB, tagSizeGBCamel)
	if raw == "" {
		return 0, false, nil
	}
	gb, err := parseNonNegative(tagSizeGB, raw)
	if err != nil {
		return 0, false, err
	}
	return gb, true, nil
}

func containerRegistryBillingDetail(region string, spec containerRegistrySpec, overageGB float64) string {
	var storageNote string
	switch {
	case !spec.sizeSet:
		storageNote = fmt.Sprintf("storage omitted (size_gb not supplied; %g GB included)", spec.includedGB)
	case overageGB == 0:
		storageNote = fmt.Sprintf(
			"%g GB storage within %g GB included (no overage charge)",
			spec.sizeGB,
			spec.includedGB,
		)
	default:
		storageNote = fmt.Sprintf(
			"%g GB storage (%g GB included, %g GB billed)",
			spec.sizeGB,
			spec.includedGB,
			overageGB,
		)
	}
	detail := fmt.Sprintf(
		"Azure Container Registry %s in %s: %s. Build tasks and data transfer are not included.",
		spec.tier,
		region,
		storageNote,
	)
	if spec.hasGeoreplication {
		detail += " Replicated regions are not included."
	}
	return detail
}

func isContainerRegistryResourceType(lower string) bool {
	switch lower {
	case acrSegment, classicACRLower, nativeACRLower:
		return true
	default:
		return false
	}
}
