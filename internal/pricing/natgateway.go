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
	kindNATGateway = "natgateway"

	natGatewayServiceName  = "NAT Gateway"
	natGatewayProductName  = "NAT Gateway"
	natGatewaySegment      = "network/natgateway"
	canonicalNATGateway    = "network/NatGateway"
	classicNATGatewayLower = "azure:network/natgateway:natgateway"
	nativeNATGatewayLower  = "azure-native:network:natgateway"

	natGatewaySKUStandard   = "Standard"
	natGatewaySKUStandardV2 = "StandardV2"

	natGatewayMeterGateway = "Standard Gateway"
	natGatewayMeterData    = "Standard Data Processed"

	natGatewayComponentGateway = "gateway"
	natGatewayComponentData    = "data_processed"
)

func (c *Calculator) quoteNATGateway(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	taskID string,
) (monthlyQuote, error) {
	region := descriptorRegion(resource)
	if region == "" {
		return monthlyQuote{}, missingFieldsError([]string{missingFieldRegion})
	}
	sku, err := natGatewaySKU(resource)
	if err != nil {
		return monthlyQuote{}, err
	}
	dataGB, dataSet, err := parseDataProcessedGB(resource.GetTags())
	if err != nil {
		return monthlyQuote{}, err
	}
	page, priceRegion, err := c.natGatewayPage(ctx, region, descriptorCurrency(resource), taskID)
	if err != nil {
		return monthlyQuote{}, err
	}
	return natGatewayQuote(resource, sku, region, priceRegion, page, dataGB, dataSet)
}

func natGatewaySKU(resource *finfocusv1.ResourceDescriptor) (string, error) {
	raw := declaredSKU(resource, "skuName", "sku.name")
	if raw == "" || strings.EqualFold(raw, natGatewaySKUStandard) {
		return natGatewaySKUStandard, nil
	}
	if strings.EqualFold(raw, natGatewaySKUStandardV2) {
		return "", status.Errorf(
			codes.InvalidArgument,
			"NAT Gateway sku %q has no published hourly rate",
			raw,
		)
	}
	return "", status.Errorf(
		codes.InvalidArgument,
		"unsupported NAT Gateway sku %q; Standard is the priced sku",
		raw,
	)
}

func validateNATGatewayInput(resource *finfocusv1.ResourceDescriptor) (string, error) {
	sku, err := natGatewaySKU(resource)
	if err != nil {
		return "", err
	}
	if _, _, dataErr := parseDataProcessedGB(resource.GetTags()); dataErr != nil {
		return "", dataErr
	}
	return sku, nil
}

func (c *Calculator) natGatewayPage(
	ctx context.Context,
	region, currency, taskID string,
) (azureclient.CachedResult, string, error) {
	return c.fetchRegionalOrGlobal(
		ctx,
		region,
		func(priceRegion string) azureclient.PriceQuery {
			return azureclient.PriceQuery{
				ArmRegionName: priceRegion,
				ServiceName:   natGatewayServiceName,
				ProductName:   natGatewayProductName,
				CurrencyCode:  currency,
			}
		},
		natGatewayHasMeter,
		taskID,
	)
}

func natGatewayHasMeter(items []azureclient.PriceItem) bool {
	_, err := selectNATGatewayMeter(items, natGatewayMeterGateway, appServiceUnitHour)
	return pageHasMeterOrConflict(err)
}

func selectNATGatewayMeter(items []azureclient.PriceItem, meter, unit string) (azureclient.PriceItem, error) {
	return selectExactMeter(items, exactMeterSpec{
		service:     natGatewayServiceName,
		product:     natGatewayProductName,
		sku:         natGatewaySKUStandard,
		exactSKU:    true,
		meter:       meter,
		unit:        unit,
		notFoundFor: "NAT Gateway",
	})
}

func natGatewayQuote(
	resource *finfocusv1.ResourceDescriptor,
	sku, region, priceRegion string,
	page azureclient.CachedResult,
	dataGB float64,
	dataSet bool,
) (monthlyQuote, error) {
	gateway, err := selectNATGatewayMeter(page.Items, natGatewayMeterGateway, appServiceUnitHour)
	if err != nil {
		return monthlyQuote{}, loadBalancerStatus(err)
	}
	gatewayMonthly := gateway.RetailPrice * pluginsdk.HoursPerMonth
	components := map[string]float64{natGatewayComponentGateway: gatewayMonthly}
	meters := []quoteMeter{{
		key:   natGatewayComponentGateway,
		price: gateway.RetailPrice,
		unit:  gateway.UnitOfMeasure,
	}}
	monthly := gatewayMonthly

	if dataSet && dataGB > 0 {
		dataItem, dataErr := selectNATGatewayMeter(page.Items, natGatewayMeterData, loadBalancerUnitData)
		if dataErr != nil {
			return monthlyQuote{}, loadBalancerStatus(dataErr)
		}
		if itemCurrency(dataItem) != itemCurrency(gateway) {
			return monthlyQuote{}, status.Error(codes.InvalidArgument, "NAT Gateway meters use different currencies")
		}
		dataMonthly := dataGB * dataItem.RetailPrice
		components[natGatewayComponentData] = dataMonthly
		meters = append(meters, quoteMeter{
			key:   natGatewayComponentData,
			price: dataItem.RetailPrice,
			unit:  dataItem.UnitOfMeasure,
		})
		monthly += dataMonthly
	}

	quote := meterQuote(
		resource,
		sku,
		itemCurrency(gateway),
		natGatewayDetail(region, priceRegion, sku, dataGB, dataSet),
		monthly,
		page.ExpiresAt,
		components,
	)
	quote.unitPrice = gateway.RetailPrice
	quote.meters = meters
	return quote, nil
}

func natGatewayDetail(region, priceRegion, sku string, dataGB float64, dataSet bool) string {
	dataNote := "data processed omitted"
	if dataSet {
		dataNote = fmt.Sprintf("%g GB data processed", dataGB)
	}
	return fmt.Sprintf(
		"NAT Gateway %s in %s. %s.",
		sku,
		formatPriceLocation(region, priceRegion),
		dataNote,
	)
}

func isNATGatewayResourceType(lower string) bool {
	switch lower {
	case natGatewaySegment, classicNATGatewayLower, nativeNATGatewayLower:
		return true
	default:
		return false
	}
}
