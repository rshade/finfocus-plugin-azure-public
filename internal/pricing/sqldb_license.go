package pricing

import (
	"context"
	"strings"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const (
	sqlLicenseProduct      = "SQL Database Single/Elastic Pool General Purpose - SQL License"
	sqlLicenseSKU          = "vCore"
	sqlLicenseMeter        = "vCore"
	sqlLicenseRegionGlobal = "Global"
	sqlLicenseRegionUSGov  = "US Gov"
	sqlLicenseUSGovPrefix  = "usgov"
	sqlTagLicenseType      = "licenseType"
	sqlLicenseIncluded     = "LicenseIncluded"
	sqlLicenseBasePrice    = "BasePrice"
	sqlComponentLicense    = "sql_license"
)

func sqlLicenseIncludedValue(tags map[string]string) (bool, error) {
	raw := pulumiTag(tags, sqlTagLicenseType)
	switch {
	case raw == "", strings.EqualFold(raw, sqlLicenseIncluded):
		return true, nil
	case strings.EqualFold(raw, sqlLicenseBasePrice):
		return false, nil
	default:
		return false, status.Errorf(
			codes.InvalidArgument,
			"unsupported %s %q: want %s or %s",
			sqlTagLicenseType,
			raw,
			sqlLicenseIncluded,
			sqlLicenseBasePrice,
		)
	}
}

func sqlLicenseRegion(region string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(region)), sqlLicenseUSGovPrefix) {
		return sqlLicenseRegionUSGov
	}
	return sqlLicenseRegionGlobal
}

func sqlLicensePriceQuery(resource *finfocusv1.ResourceDescriptor, region string) azureclient.PriceQuery {
	return sqlPriceQuery(resource, sqlLicenseRegion(region), sqlLicenseProduct)
}

func (c *Calculator) fetchSQLLicense(
	ctx context.Context,
	resource *finfocusv1.ResourceDescriptor,
	region, taskID string,
) (azureclient.CachedResult, error) {
	licenseRegion := sqlLicenseRegion(region)
	result, err := c.fetchPrices(ctx, sqlLicensePriceQuery(resource, region), taskID)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return azureclient.CachedResult{}, sqlLicenseNotFoundError(licenseRegion)
		}
		return azureclient.CachedResult{}, err
	}
	return result, nil
}

func selectSQLLicensePrice(items []azureclient.PriceItem, licenseRegion string) (azureclient.PriceItem, error) {
	var matched []azureclient.PriceItem
	for i := range items {
		item := items[i]
		if item.ProductName != sqlLicenseProduct || item.SkuName != sqlLicenseSKU || item.MeterName != sqlLicenseMeter {
			continue
		}
		if item.Type != storagePriceTypeConsumption || item.UnitOfMeasure != sqlUnitHour {
			continue
		}
		if item.ArmRegionName != "" && item.ArmRegionName != licenseRegion {
			continue
		}
		matched = append(matched, item)
	}
	if len(matched) == 0 {
		return azureclient.PriceItem{}, sqlLicenseNotFoundError(licenseRegion)
	}
	return sameSQLPrice(matched, sqlLicenseSKU, sqlLicenseMeter)
}

func addSQLLicense(
	components map[string]float64,
	items []azureclient.PriceItem,
	spec sqlRequest,
	currency string,
) (azureclient.PriceItem, error) {
	licenseItem, err := selectSQLLicensePrice(items, sqlLicenseRegion(spec.region))
	if err != nil {
		return azureclient.PriceItem{}, sqlStatus(err)
	}
	if currencyErr := sqlSameCurrency(currency, licenseItem); currencyErr != nil {
		return azureclient.PriceItem{}, currencyErr
	}
	components[sqlComponentLicense] = licenseItem.RetailPrice * float64(spec.vcores) * pluginsdk.HoursPerMonth
	return licenseItem, nil
}

func sqlLicenseNotFoundError(licenseRegion string) error {
	return status.Errorf(
		codes.NotFound,
		"no SQL license price for product %q in %s",
		sqlLicenseProduct,
		licenseRegion,
	)
}

func sqlHybridBenefitNote() string {
	return azureHybridBenefitNote(sqlLicenseBasePrice, "so the SQL licence is not included")
}
