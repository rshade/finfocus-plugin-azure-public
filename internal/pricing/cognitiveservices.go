package pricing

import (
	"context"
	"errors"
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
	kindAIDeployment = "aideployment"

	aiDeploymentServiceName  = "Foundry Models"
	aiDeploymentSegment      = "cognitiveservices/deployment"
	canonicalAIDeployment    = "cognitiveservices/Deployment"
	classicAIDeploymentLower = "azure:cognitive/deployment:deployment"
	nativeAIDeploymentLower  = "azure-native:cognitiveservices:deployment"

	aiDeploymentTypeGlobal   = "GlobalProvisionedManaged"
	aiDeploymentTypeDataZone = "DataZoneProvisionedManaged"
	aiDeploymentTypeRegional = "ProvisionedManaged"

	aiDeploymentRetailGlobal   = "Provisioned Managed Global"
	aiDeploymentRetailDataZone = "Provisioned Managed Data Zone"
	aiDeploymentRetailRegional = "Provisioned Managed Regional"

	aiDeploymentMeterGlobal   = "Provisioned Managed Global Unit"
	aiDeploymentMeterDataZone = "Provisioned Managed Data Zone Unit"
	aiDeploymentMeterRegional = "Provisioned Managed Regional Unit"

	aiDeploymentProductOpenAI   = "Azure OpenAI"
	aiDeploymentProductDeepSeek = "Azure Deepseek Models"
	aiDeploymentProductMeta     = "Azure Llama Models"
	aiDeploymentProductMistral  = "Azure Mistral Models"
	aiDeploymentProductXAI      = "Azure Grok Models"
	aiDeploymentProductMAI      = "MAI Models"

	aiDeploymentProviderOpenAI    = "OpenAI"
	aiDeploymentProviderDeepSeek  = "DeepSeek"
	aiDeploymentProviderMeta      = "Meta"
	aiDeploymentProviderMistral   = "Mistral AI"
	aiDeploymentProviderXAI       = "xAI"
	aiDeploymentProviderMicrosoft = "Microsoft"

	aiDeploymentMAIPrefix = "MAI-"

	aiDeploymentComponentUnits           = "provisioned_units"
	aiDeploymentTagCapacity              = "capacity"
	aiDeploymentTagModel                 = "model"
	aiDeploymentTagModelFormat           = "model.format"
	aiDeploymentTagModelName             = "model.name"
	aiDeploymentTagProperties            = "properties"
	aiDeploymentTagPropertiesModel       = "properties.model"
	aiDeploymentTagPropertiesModelFormat = "properties.model.format"
	aiDeploymentTagPropertiesModelName   = "properties.model.name"

	aiDeploymentMaxUnits = 1_000_000
)

type aiDeploymentSpec struct {
	deploymentType string
	retailSKU      string
	meter          string
	requiresRegion bool
	units          int
	provider       string
	product        string
}

func (c *Calculator) quoteAIDeployment(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID string,
) (monthlyQuote, error) {
	spec, region, err := resolveAIDeploymentRequest(resource)
	if err != nil {
		return monthlyQuote{}, status.Error(codes.InvalidArgument, err.Error())
	}

	page, err := c.fetchPrices(ctx, azureclient.PriceQuery{
		ArmRegionName: region,
		ServiceName:   aiDeploymentServiceName,
		ProductName:   spec.product,
		SkuName:       spec.retailSKU,
		CurrencyCode:  descriptorCurrency(resource),
	}, taskID)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return monthlyQuote{}, aiDeploymentNotFoundError(spec, region)
		}
		return monthlyQuote{}, err
	}

	return buildAIDeploymentQuote(resource, region, spec, page)
}

func buildAIDeploymentQuote(
	resource *finfocusv1.ResourceDescriptor,
	region string,
	spec aiDeploymentSpec,
	page azureclient.CachedResult,
) (monthlyQuote, error) {
	item, err := selectExactMeter(page.Items, exactMeterSpec{
		service:     aiDeploymentServiceName,
		product:     spec.product,
		sku:         spec.retailSKU,
		exactSKU:    true,
		meter:       spec.meter,
		unit:        cosmosUnitPerHour,
		notFoundFor: aiDeploymentNotFoundLabel(spec, region),
	})
	if err != nil {
		if errors.Is(err, azureclient.ErrNotFound) {
			return monthlyQuote{}, aiDeploymentNotFoundError(spec, region)
		}
		if region == "" && status.Code(err) == codes.InvalidArgument {
			return monthlyQuote{}, status.Errorf(
				codes.InvalidArgument,
				"Azure AI deployment %s %s prices differ across regions; specify a region",
				spec.provider,
				spec.deploymentType,
			)
		}
		return monthlyQuote{}, loadBalancerStatus(err)
	}

	units := float64(spec.units)
	monthly := units * item.RetailPrice * pluginsdk.HoursPerMonth
	components := map[string]float64{aiDeploymentComponentUnits: monthly}

	quote := meterQuote(
		resource,
		spec.deploymentType,
		itemCurrency(item),
		aiDeploymentBillingDetail(region, spec),
		monthly,
		page.ExpiresAt,
		components,
	)
	quote.region = region
	quote.unitPrice = units * item.RetailPrice
	quote.meters = []quoteMeter{{
		key:   aiDeploymentComponentUnits,
		price: item.RetailPrice,
		unit:  item.UnitOfMeasure,
		count: units,
	}}
	quote.specRateFromUnitPrice = true
	return quote, nil
}

func mapAIDeploymentQuery(desc *finfocusv1.ResourceDescriptor) (*azureclient.PriceQuery, error) {
	spec, region, err := resolveAIDeploymentRequest(desc)
	if err != nil {
		return nil, err
	}
	return &azureclient.PriceQuery{
		ArmRegionName: region,
		ServiceName:   aiDeploymentServiceName,
		ProductName:   spec.product,
		SkuName:       spec.retailSKU,
		CurrencyCode:  defaultCurrency,
	}, nil
}

func resolveAIDeploymentRequest(resource *finfocusv1.ResourceDescriptor) (aiDeploymentSpec, string, error) {
	tags := resource.GetTags()
	region := aiDeploymentRegion(resource)
	rawSKU := aiDeploymentRawSKU(resource)
	rawCapacity := pulumiTag(tags, skuCapacityTag, aiDeploymentTagCapacity)
	rawFormat := pulumiTag(tags, aiDeploymentTagModelFormat, aiDeploymentTagPropertiesModelFormat)
	rawModelName := pulumiTag(tags, aiDeploymentTagModelName, aiDeploymentTagPropertiesModelName)

	var spec aiDeploymentSpec
	if rawSKU != "" {
		parsed, err := parseAIDeploymentType(rawSKU)
		if err != nil {
			return aiDeploymentSpec{}, "", err
		}
		spec = parsed
	}
	if rawCapacity != "" {
		units, err := parseAIDeploymentUnits(rawCapacity)
		if err != nil {
			return aiDeploymentSpec{}, "", err
		}
		spec.units = units
	}
	if rawFormat != "" {
		provider, product, err := parseAIDeploymentProvider(rawFormat, rawModelName)
		if err != nil {
			return aiDeploymentSpec{}, "", err
		}
		spec.provider = provider
		spec.product = product
	}

	if err := aiDeploymentMissingFieldsError(region, rawSKU, rawCapacity, rawFormat, spec.requiresRegion); err != nil {
		return aiDeploymentSpec{}, "", err
	}
	return spec, region, nil
}

func aiDeploymentMissingFieldsError(region, rawSKU, rawCapacity, rawFormat string, requiresRegion bool) error {
	needsRegion := region == "" && requiresRegion
	var missing []string
	if needsRegion {
		missing = append(missing, missingFieldRegion)
	}
	if rawSKU == "" {
		missing = append(missing, tagSKU)
	}
	if rawCapacity == "" {
		missing = append(missing, skuCapacityTag)
	}
	if rawFormat == "" {
		missing = append(missing, aiDeploymentTagModelFormat)
	}
	if len(missing) == 0 {
		return nil
	}
	if needsRegion {
		return fmt.Errorf(
			"%w: %s; the price depends on the region, a deployment does not carry its account's location, "+
				"so set region to the account's location",
			ErrMissingRequiredFields,
			strings.Join(missing, ", "),
		)
	}
	return fmt.Errorf("%w: %s", ErrMissingRequiredFields, strings.Join(missing, ", "))
}

func aiDeploymentRegion(resource *finfocusv1.ResourceDescriptor) string {
	if region := strings.TrimSpace(resource.GetRegion()); region != "" && region != pulumiUnknownValue {
		return region
	}
	return pulumiTag(resource.GetTags(), missingFieldRegion, tagLocation)
}

func aiDeploymentRawSKU(resource *finfocusv1.ResourceDescriptor) string {
	raw := declaredSKU(resource, redisTagSKUDotName)
	if strings.HasPrefix(raw, "map[") {
		return ""
	}
	tags := resource.GetTags()
	if raw != "" && pulumiTag(tags, redisTagSKUDotName) == "" && hasTagWithPrefix(tags, "sku.") {
		// Native attributes {"sku": {"capacity": N}} with no name collapse into tags["sku"].
		if strings.EqualFold(raw, pulumiTag(tags, tagSKU)) &&
			strings.EqualFold(raw, pulumiTag(tags, skuCapacityTag)) {
			return ""
		}
	}
	return raw
}

func parseAIDeploymentType(rawSKU string) (aiDeploymentSpec, error) {
	trimmed := strings.TrimSpace(rawSKU)
	switch strings.ToLower(trimmed) {
	case strings.ToLower(aiDeploymentTypeGlobal):
		return aiDeploymentSpec{
			deploymentType: aiDeploymentTypeGlobal,
			retailSKU:      aiDeploymentRetailGlobal,
			meter:          aiDeploymentMeterGlobal,
		}, nil
	case strings.ToLower(aiDeploymentTypeDataZone):
		return aiDeploymentSpec{
			deploymentType: aiDeploymentTypeDataZone,
			retailSKU:      aiDeploymentRetailDataZone,
			meter:          aiDeploymentMeterDataZone,
			requiresRegion: true,
		}, nil
	case strings.ToLower(aiDeploymentTypeRegional):
		return aiDeploymentSpec{
			deploymentType: aiDeploymentTypeRegional,
			retailSKU:      aiDeploymentRetailRegional,
			meter:          aiDeploymentMeterRegional,
			requiresRegion: true,
		}, nil
	case "standard", "globalstandard", "datazonestandard",
		"globalbatch", "datazonebatch", "developertier":
		return aiDeploymentSpec{}, fmt.Errorf(
			"deployment sku %q is billed by tokens used; the plan does not hold token usage, "+
				"and only provisioned deployments (%s, %s, %s) are priced",
			rawSKU,
			aiDeploymentTypeGlobal,
			aiDeploymentTypeDataZone,
			aiDeploymentTypeRegional,
		)
	default:
		return aiDeploymentSpec{}, fmt.Errorf(
			"unsupported Azure AI deployment sku %q; accepted provisioned deployment types are %s, %s, %s",
			rawSKU,
			aiDeploymentTypeGlobal,
			aiDeploymentTypeDataZone,
			aiDeploymentTypeRegional,
		)
	}
}

func parseAIDeploymentUnits(raw string) (int, error) {
	units, err := strconv.Atoi(raw)
	if err != nil || units < 1 || units > aiDeploymentMaxUnits {
		return 0, fmt.Errorf(
			"invalid %s %q; must be a positive integer up to %d",
			skuCapacityTag,
			raw,
			aiDeploymentMaxUnits,
		)
	}
	return units, nil
}

func parseAIDeploymentProvider(rawFormat, rawModelName string) (string, string, error) {
	trimmed := strings.TrimSpace(rawFormat)
	switch strings.ToLower(trimmed) {
	case strings.ToLower(aiDeploymentProviderOpenAI):
		return aiDeploymentProviderOpenAI, aiDeploymentProductOpenAI, nil
	case strings.ToLower(aiDeploymentProviderDeepSeek):
		return aiDeploymentProviderDeepSeek, aiDeploymentProductDeepSeek, nil
	case strings.ToLower(aiDeploymentProviderMeta):
		return aiDeploymentProviderMeta, aiDeploymentProductMeta, nil
	case strings.ToLower(aiDeploymentProviderMistral):
		return aiDeploymentProviderMistral, aiDeploymentProductMistral, nil
	case strings.ToLower(aiDeploymentProviderXAI):
		return aiDeploymentProviderXAI, aiDeploymentProductXAI, nil
	case strings.ToLower(aiDeploymentProviderMicrosoft):
		if hasFoldPrefix(strings.TrimSpace(rawModelName), aiDeploymentMAIPrefix) {
			return aiDeploymentProviderMicrosoft, aiDeploymentProductMAI, nil
		}
		if rawModelName != "" {
			return "", "", fmt.Errorf(
				"model provider %q model %q is not priced; only %s* models are priced",
				aiDeploymentProviderMicrosoft,
				rawModelName,
				aiDeploymentMAIPrefix,
			)
		}
		return "", "", fmt.Errorf(
			"model provider %q is not priced without a %s* model.name",
			aiDeploymentProviderMicrosoft,
			aiDeploymentMAIPrefix,
		)
	default:
		return "", "", fmt.Errorf("model provider %q is not priced", rawFormat)
	}
}

func hasFoldPrefix(value, asciiPrefix string) bool {
	return len(value) >= len(asciiPrefix) && strings.EqualFold(value[:len(asciiPrefix)], asciiPrefix)
}

func aiDeploymentNotFoundLabel(spec aiDeploymentSpec, region string) string {
	if region == "" {
		return fmt.Sprintf("Azure AI deployment %s %s", spec.provider, spec.deploymentType)
	}
	return fmt.Sprintf("Azure AI deployment %s %s in %s", spec.provider, spec.deploymentType, region)
}

func aiDeploymentNotFoundError(spec aiDeploymentSpec, region string) error {
	return status.Errorf(codes.NotFound, "no %s price", aiDeploymentNotFoundLabel(spec, region))
}

func aiDeploymentBillingDetail(region string, spec aiDeploymentSpec) string {
	place := "in " + region
	if region == "" {
		place = "(no region given; Azure publishes the same price in every region)"
	}
	return fmt.Sprintf(
		"Azure AI deployment %s (%s): %d provisioned units %s. "+
			"Billed for every hour the deployment exists, even when idle; reservations are not applied.",
		spec.deploymentType,
		spec.provider,
		spec.units,
		place,
	)
}

func isAIDeploymentResourceType(lower string) bool {
	switch lower {
	case aiDeploymentSegment, classicAIDeploymentLower, nativeAIDeploymentLower:
		return true
	default:
		return false
	}
}
