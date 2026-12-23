package pricing

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const (
	sqlTestLicenseProduct = "SQL Database Single/Elastic Pool General Purpose - SQL License"
	sqlTestLicenseFile    = "testdata/retail/sqldb/gp_license.json"
	sqlTestLicenseKey     = "sql_license"
)

func loadSQLLicenseFixture(t *testing.T) azureclient.PriceResponse {
	t.Helper()

	return loadRetailFixture(t, sqlTestLicenseFile)
}

func requireSQLLicenseItem(t *testing.T, items []azureclient.PriceItem, region string) azureclient.PriceItem {
	t.Helper()

	for _, item := range items {
		if item.ProductName == sqlTestLicenseProduct &&
			item.SkuName == sqlTestMeterVCore &&
			item.MeterName == sqlTestMeterVCore &&
			item.UnitOfMeasure == sqlTestUnitHour &&
			item.Type == "Consumption" &&
			item.ArmRegionName == region {
			return item
		}
	}
	t.Fatalf("fixture missing SQL license row for region %q", region)
	return azureclient.PriceItem{}
}

func newCapturingSQLCalc(
	t *testing.T,
	compute, storage, license []azureclient.PriceItem,
) (*Calculator, func() []string) {
	t.Helper()

	var (
		mu      sync.Mutex
		filters []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filter := r.URL.Query().Get("$filter")
		mu.Lock()
		filters = append(filters, filter)
		mu.Unlock()
		items := sqlItemsForFilterWithLicense(filter, compute, storage, license)
		if items == nil {
			items = []azureclient.PriceItem{}
		}
		resp := azureclient.PriceResponse{Items: items, Count: len(items)}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	cached := newCalculatorTestCachedClient(t, server.URL)
	t.Cleanup(func() { cached.Close() })
	seen := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), filters...)
	}
	return NewCalculator(zerolog.Nop(), cached), seen
}

func sqlItemsForFilterWithLicense(
	filter string,
	compute, storage, license []azureclient.PriceItem,
) []azureclient.PriceItem {
	switch {
	case strings.Contains(filter, sqlTestComputeProduct):
		return compute
	case strings.Contains(filter, sqlTestStorageProduct):
		return storage
	case strings.Contains(filter, sqlTestLicenseProduct):
		return filterSQLLicenseRegion(filter, license)
	default:
		return nil
	}
}

func filterSQLLicenseRegion(filter string, items []azureclient.PriceItem) []azureclient.PriceItem {
	var matched []azureclient.PriceItem
	for _, item := range items {
		if item.ArmRegionName != "" && !strings.Contains(filter, "armRegionName eq '"+item.ArmRegionName+"'") {
			continue
		}
		matched = append(matched, item)
	}
	return matched
}

func TestGetProjectedCost_SQLLicenseIncludedAndBasePrice_MatchesExactEastUS(t *testing.T) {
	t.Parallel()

	compute, storage := loadSQLFixtures(t)
	license := loadSQLLicenseFixture(t)
	computeItem := requireSQLItem(
		t, compute.Items, sqlTestComputeProduct, "2 vCore", sqlTestMeterVCore, sqlTestUnitHour,
	)
	storageItem := requireSQLItem(
		t, storage.Items, sqlTestStorageProduct, sqlTestStorageSKU, sqlTestMeterStored, sqlTestUnitGBMonth,
	)
	licenseItem := requireSQLLicenseItem(t, license.Items, "Global")

	computeMonthly := computeItem.RetailPrice * pluginsdk.HoursPerMonth
	storageMonthly := storageItem.RetailPrice * sqlTestSizeGB
	licenseMonthly := licenseItem.RetailPrice * float64(sqlTestVCores) * pluginsdk.HoursPerMonth
	includedMonthly := computeMonthly + storageMonthly + licenseMonthly
	baseMonthly := computeMonthly + storageMonthly
	includedUnit := computeItem.RetailPrice + licenseItem.RetailPrice*float64(sqlTestVCores)
	baseUnit := computeItem.RetailPrice

	if math.Abs(includedMonthly-379.69) >= 0.005 {
		t.Fatalf("expected eastus included monthly %v to round to 379.69", includedMonthly)
	}
	if math.Abs(baseMonthly-233.74) >= 0.005 {
		t.Fatalf("expected eastus BasePrice monthly %v to round to 233.74", baseMonthly)
	}

	tests := []struct {
		name           string
		licenseType    string
		wantIncluded   bool
		wantDetailSubs []string
	}{
		{
			name:           "empty defaults to license included",
			wantIncluded:   true,
			wantDetailSubs: []string{"licence included"},
		},
		{
			name:           "LicenseIncluded exact case",
			licenseType:    "LicenseIncluded",
			wantIncluded:   true,
			wantDetailSubs: []string{"licence included"},
		},
		{
			name:           "licenseincluded lower case",
			licenseType:    "licenseincluded",
			wantIncluded:   true,
			wantDetailSubs: []string{"licence included"},
		},
		{
			name:           "LICENSEINCLUDED upper case",
			licenseType:    "LICENSEINCLUDED",
			wantIncluded:   true,
			wantDetailSubs: []string{"licence included"},
		},
		{
			name:           "unknown placeholder reads as not set",
			licenseType:    pulumiUnknownValue,
			wantIncluded:   true,
			wantDetailSubs: []string{"licence included"},
		},
		{
			name:           "BasePrice exact case",
			licenseType:    "BasePrice",
			wantIncluded:   false,
			wantDetailSubs: []string{"Azure Hybrid Benefit", "licence is already paid", "not included"},
		},
		{
			name:           "baseprice lower case",
			licenseType:    "baseprice",
			wantIncluded:   false,
			wantDetailSubs: []string{"Azure Hybrid Benefit", "licence is already paid"},
		},
		{
			name:           "BASEPRICE upper case",
			licenseType:    "BASEPRICE",
			wantIncluded:   false,
			wantDetailSubs: []string{"Azure Hybrid Benefit", "licence is already paid"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, filters := newCapturingSQLCalc(t, compute.Items, storage.Items, license.Items)
			tags := map[string]string{"size_gb": "100"}
			if tt.licenseType != "" {
				tags["licenseType"] = tt.licenseType
			}
			resp, err := calc.GetProjectedCost(context.Background(), sqlProjectedRequest(
				sqlTestCanonicalType, "eastus", "GP_Gen5_2", tags,
			))
			if err != nil {
				t.Fatalf("GetProjectedCost() failed: %v", err)
			}

			wantBreakdown := map[string]float64{
				"compute": computeMonthly,
				"storage": storageMonthly,
			}
			wantUnit := baseUnit
			wantMonthly := baseMonthly
			if tt.wantIncluded {
				wantBreakdown[sqlTestLicenseKey] = licenseMonthly
				wantUnit = includedUnit
				wantMonthly = includedMonthly
			}
			assertSQLBreakdown(t, resp, wantBreakdown, wantUnit)
			if math.Abs(resp.GetCostPerMonth()-wantMonthly) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), wantMonthly)
			}
			for _, sub := range tt.wantDetailSubs {
				if !strings.Contains(resp.GetBillingDetail(), sub) {
					t.Fatalf("billing_detail = %q, want %q", resp.GetBillingDetail(), sub)
				}
			}

			sawLicenseQuery := false
			for _, filter := range filters() {
				if strings.Contains(filter, sqlTestLicenseProduct) {
					sawLicenseQuery = true
				}
			}
			if sawLicenseQuery != tt.wantIncluded {
				t.Fatalf("queried license = %v, want %v (filters=%v)", sawLicenseQuery, tt.wantIncluded, filters())
			}
		})
	}
}

func TestGetProjectedCost_SQLZoneRedundantLicense_BilledOnceOrOmitted(t *testing.T) {
	t.Parallel()

	compute, storage := loadSQLFixtures(t)
	license := loadSQLLicenseFixture(t)
	computeItem := requireSQLItem(
		t, compute.Items, sqlTestComputeProduct, "2 vCore", sqlTestMeterVCore, sqlTestUnitHour,
	)
	zoneCompute := requireSQLItem(
		t, compute.Items, sqlTestComputeProduct, "2 vCore Zone Redundancy", sqlTestMeterZone, sqlTestUnitHour,
	)
	zoneStorage := requireSQLItem(
		t, storage.Items, sqlTestStorageProduct, sqlTestZoneStorageSKU, sqlTestMeterZoneStored, sqlTestUnitGBMonth,
	)
	licenseItem := requireSQLLicenseItem(t, license.Items, "Global")

	computeMonthly := computeItem.RetailPrice * pluginsdk.HoursPerMonth
	zoneComputeMonthly := zoneCompute.RetailPrice * pluginsdk.HoursPerMonth
	zoneStorageMonthly := zoneStorage.RetailPrice * sqlTestSizeGB
	licenseMonthly := licenseItem.RetailPrice * float64(sqlTestVCores) * pluginsdk.HoursPerMonth
	includedMonthly := computeMonthly + zoneComputeMonthly + zoneStorageMonthly + licenseMonthly
	baseMonthly := computeMonthly + zoneComputeMonthly + zoneStorageMonthly

	if math.Abs(includedMonthly-524.53) >= 0.005 {
		t.Fatalf("expected zone included monthly %v to round to 524.53", includedMonthly)
	}
	if math.Abs(baseMonthly-378.58) >= 0.005 {
		t.Fatalf("expected zone BasePrice monthly %v to round to 378.58", baseMonthly)
	}

	t.Run("included bills license once", func(t *testing.T) {
		t.Parallel()

		calc, _ := newCapturingSQLCalc(t, compute.Items, storage.Items, license.Items)
		resp, err := calc.GetProjectedCost(context.Background(), sqlProjectedRequest(
			sqlTestCanonicalType,
			"eastus",
			"GP_Gen5_2",
			map[string]string{"size_gb": "100", "zone_redundant": "true"},
		))
		if err != nil {
			t.Fatalf("GetProjectedCost() failed: %v", err)
		}
		assertSQLBreakdown(t, resp, map[string]float64{
			"compute":                 computeMonthly,
			"storage":                 zoneStorageMonthly,
			"zone_redundancy_compute": zoneComputeMonthly,
			sqlTestLicenseKey:         licenseMonthly,
		}, computeItem.RetailPrice+licenseItem.RetailPrice*float64(sqlTestVCores))
		if math.Abs(resp.GetCostPerMonth()-includedMonthly) > 1e-9 {
			t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), includedMonthly)
		}
	})

	t.Run("BasePrice omits license and skips query", func(t *testing.T) {
		t.Parallel()

		calc, filters := newCapturingSQLCalc(t, compute.Items, storage.Items, license.Items)
		resp, err := calc.GetProjectedCost(context.Background(), sqlProjectedRequest(
			sqlTestCanonicalType,
			"eastus",
			"GP_Gen5_2",
			map[string]string{"size_gb": "100", "zone_redundant": "true", "licenseType": "BasePrice"},
		))
		if err != nil {
			t.Fatalf("GetProjectedCost() failed: %v", err)
		}
		assertSQLBreakdown(t, resp, map[string]float64{
			"compute":                 computeMonthly,
			"storage":                 zoneStorageMonthly,
			"zone_redundancy_compute": zoneComputeMonthly,
		}, computeItem.RetailPrice)
		if math.Abs(resp.GetCostPerMonth()-baseMonthly) > 1e-9 {
			t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), baseMonthly)
		}
		for _, filter := range filters() {
			if strings.Contains(filter, sqlTestLicenseProduct) {
				t.Fatalf("BasePrice queried license: %v", filters())
			}
		}
	})
}

func TestGetProjectedCost_SQLLicenseTypeInvalid_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	calc, filters := newCapturingSQLCalc(t, nil, nil, nil)
	for _, value := range []string{"BYOL", "Windows_Server", "Enterprise", "License"} {
		t.Run(value, func(t *testing.T) {
			t.Parallel()

			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: sqlTestCanonicalType,
				Region:       "eastus",
				Sku:          "GP_Gen5_2",
				Tags:         map[string]string{"size_gb": "100", "licenseType": value},
			}
			_, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{Resource: desc})
			if status.Code(err) != codes.InvalidArgument ||
				!strings.Contains(status.Convert(err).Message(), "licenseType") {
				t.Fatalf("GetProjectedCost() err = %v, want InvalidArgument naming licenseType", err)
			}
			_, specErr := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{Resource: desc})
			if status.Code(specErr) != codes.InvalidArgument ||
				!strings.Contains(status.Convert(specErr).Message(), "licenseType") {
				t.Fatalf("GetPricingSpec() err = %v, want InvalidArgument naming licenseType", specErr)
			}
			sup, supErr := calc.Supports(context.Background(), &finfocusv1.SupportsRequest{Resource: desc})
			if supErr != nil || sup.GetSupported() || !strings.Contains(sup.GetReason(), "licenseType") {
				t.Fatalf("Supports() = %v, %v; want unsupported naming licenseType", sup, supErr)
			}
			dry, dryErr := calc.DryRun(context.Background(), &finfocusv1.DryRunRequest{Resource: desc})
			if dryErr != nil || dry.GetConfigurationValid() ||
				!strings.Contains(strings.Join(dry.GetConfigurationErrors(), " "), "licenseType") {
				t.Fatalf("DryRun() = %v, %v; want invalid naming licenseType", dry, dryErr)
			}
		})
	}
	if len(filters()) != 0 {
		t.Fatalf("invalid licenseType queried Azure: %v", filters())
	}

	t.Run("other models with BasePrice stay Unimplemented", func(t *testing.T) {
		t.Parallel()

		for _, sku := range []string{"S0", "GP_S_Gen5_2", "BC_Gen5_2", "HS_Gen5_2"} {
			_, err := calc.GetProjectedCost(context.Background(), sqlProjectedRequest(
				sqlTestCanonicalType,
				"eastus",
				sku,
				map[string]string{"size_gb": "100", "licenseType": "BasePrice"},
			))
			if status.Code(err) != codes.Unimplemented ||
				!strings.Contains(status.Convert(err).Message(), sqlTestTask) {
				t.Fatalf("sku %s: err = %v, want Unimplemented naming %s", sku, err, sqlTestTask)
			}
		}
	})
}

func TestGetProjectedCost_SQLLicenseRegion_SelectsGlobalOrUSGov(t *testing.T) {
	t.Parallel()

	compute, storage := loadSQLFixtures(t)
	license := loadSQLLicenseFixture(t)
	globalLicense := requireSQLLicenseItem(t, license.Items, "Global")
	usGovLicense := requireSQLLicenseItem(t, license.Items, "US Gov")
	if globalLicense.RetailPrice == usGovLicense.RetailPrice {
		t.Fatal("Global and US Gov license prices match")
	}

	tests := []struct {
		name              string
		region            string
		wantLicenseRegion string
		wantLicensePrice  float64
	}{
		{
			name:              "public region queries Global",
			region:            "eastus",
			wantLicenseRegion: "Global",
			wantLicensePrice:  globalLicense.RetailPrice,
		},
		{
			name:              "usgovvirginia queries US Gov",
			region:            "usgovvirginia",
			wantLicenseRegion: "US Gov",
			wantLicensePrice:  usGovLicense.RetailPrice,
		},
		{
			name:              "mixed-case USGovArizona queries US Gov",
			region:            "USGovArizona",
			wantLicenseRegion: "US Gov",
			wantLicensePrice:  usGovLicense.RetailPrice,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, filters := newCapturingSQLCalc(t, compute.Items, storage.Items, license.Items)
			resp, err := calc.GetProjectedCost(context.Background(), sqlProjectedRequest(
				sqlTestCanonicalType,
				tt.region,
				"GP_Gen5_2",
				map[string]string{"size_gb": "100"},
			))
			if err != nil {
				t.Fatalf("GetProjectedCost() failed: %v", err)
			}
			wantLicenseMonthly := tt.wantLicensePrice * float64(sqlTestVCores) * pluginsdk.HoursPerMonth
			if got := resp.GetCostBreakdown()[sqlTestLicenseKey]; math.Abs(got-wantLicenseMonthly) > 1e-9 {
				t.Fatalf("sql_license = %v, want %v", got, wantLicenseMonthly)
			}

			var licenseFilter string
			for _, filter := range filters() {
				if strings.Contains(filter, sqlTestLicenseProduct) {
					licenseFilter = filter
				}
			}
			wantRegionCond := "armRegionName eq '" + tt.wantLicenseRegion + "'"
			if !strings.Contains(licenseFilter, wantRegionCond) {
				t.Fatalf("license filter = %q, want %q", licenseFilter, wantRegionCond)
			}
		})
	}
}

func TestGetProjectedCost_SQLMissingLicenseRow_ReturnsNotFound(t *testing.T) {
	t.Parallel()

	compute, storage := loadSQLFixtures(t)
	license := loadSQLLicenseFixture(t)

	tests := []struct {
		name         string
		region       string
		licenseItems []azureclient.PriceItem
	}{
		{
			name:         "empty license page",
			region:       "eastus",
			licenseItems: nil,
		},
		{
			name:   "page has Global only for US Gov request",
			region: "usgovvirginia",
			licenseItems: []azureclient.PriceItem{
				requireSQLLicenseItem(t, license.Items, "Global"),
			},
		},
		{
			name:   "page has wrong meter name",
			region: "eastus",
			licenseItems: []azureclient.PriceItem{{
				ProductName:   sqlTestLicenseProduct,
				ArmRegionName: "Global",
				SkuName:       "vCore",
				MeterName:     "Other Meter",
				UnitOfMeasure: sqlTestUnitHour,
				Type:          "Consumption",
				CurrencyCode:  "USD",
				RetailPrice:   0.099966,
			}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, _ := newCapturingSQLCalc(t, compute.Items, storage.Items, tt.licenseItems)
			_, err := calc.GetProjectedCost(context.Background(), sqlProjectedRequest(
				sqlTestCanonicalType,
				tt.region,
				"GP_Gen5_2",
				map[string]string{"size_gb": "100"},
			))
			if status.Code(err) != codes.NotFound {
				t.Fatalf("code = %s, want NotFound (err=%v)", status.Code(err), err)
			}
			msg := strings.ToLower(status.Convert(err).Message())
			if !strings.Contains(msg, "license") && !strings.Contains(msg, "licence") {
				t.Fatalf("error message %q does not name the license", status.Convert(err).Message())
			}
		})
	}
}

func TestGetProjectedCost_SQLLicenseCurrency_PropagatesAndRejectsMismatch(t *testing.T) {
	t.Parallel()

	compute, storage := loadSQLFixtures(t)
	license := loadSQLLicenseFixture(t)

	toEUR := func(items []azureclient.PriceItem) []azureclient.PriceItem {
		out := make([]azureclient.PriceItem, len(items))
		copy(out, items)
		for i := range out {
			out[i].CurrencyCode = "EUR"
		}
		return out
	}

	t.Run("EUR propagates to license query", func(t *testing.T) {
		t.Parallel()

		calc, filters := newCapturingSQLCalc(t, toEUR(compute.Items), toEUR(storage.Items), toEUR(license.Items))
		resp, err := calc.GetProjectedCost(context.Background(), sqlProjectedRequest(
			sqlTestCanonicalType,
			"eastus",
			"GP_Gen5_2",
			map[string]string{"size_gb": "100", "currency": "EUR"},
		))
		if err != nil {
			t.Fatalf("GetProjectedCost() failed: %v", err)
		}
		if resp.GetCurrency() != "EUR" {
			t.Fatalf("currency = %q, want EUR", resp.GetCurrency())
		}
		sawLicenseEUR := false
		for _, filter := range filters() {
			if strings.Contains(filter, sqlTestLicenseProduct) && strings.Contains(filter, "currencyCode eq 'EUR'") {
				sawLicenseEUR = true
			}
		}
		if !sawLicenseEUR {
			t.Fatalf("filters = %v, want license query with currencyCode eq 'EUR'", filters())
		}
	})

	t.Run("mismatched license currency is InvalidArgument", func(t *testing.T) {
		t.Parallel()

		calc, _ := newCapturingSQLCalc(t, compute.Items, storage.Items, toEUR(license.Items))
		_, err := calc.GetProjectedCost(context.Background(), sqlProjectedRequest(
			sqlTestCanonicalType,
			"eastus",
			"GP_Gen5_2",
			map[string]string{"size_gb": "100"},
		))
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("code = %s, want InvalidArgument (err=%v)", status.Code(err), err)
		}
	})
}

func TestGetPricingSpec_SQLLicenseIncludedAndBasePrice_MatchesAzureHourlyRate(t *testing.T) {
	t.Parallel()

	compute, storage := loadSQLFixtures(t)
	license := loadSQLLicenseFixture(t)
	computeItem := requireSQLItem(
		t, compute.Items, sqlTestComputeProduct, "2 vCore", sqlTestMeterVCore, sqlTestUnitHour,
	)
	licenseItem := requireSQLLicenseItem(t, license.Items, "Global")

	tests := []struct {
		name      string
		tags      map[string]string
		wantRate  float64
		wantHints map[string]string
		wantQuery bool
	}{
		{
			name:     "included default",
			tags:     map[string]string{"size_gb": "100"},
			wantRate: computeItem.RetailPrice + licenseItem.RetailPrice*float64(sqlTestVCores),
			wantHints: map[string]string{
				"compute":         sqlTestUnitHour,
				"storage":         sqlTestUnitGBMonth,
				sqlTestLicenseKey: sqlTestUnitHour,
				"size_gb":         "GB",
			},
			wantQuery: true,
		},
		{
			name:     "zone redundant included",
			tags:     map[string]string{"size_gb": "100", "zone_redundant": "true"},
			wantRate: computeItem.RetailPrice + licenseItem.RetailPrice*float64(sqlTestVCores),
			wantHints: map[string]string{
				"compute":                 sqlTestUnitHour,
				"storage":                 sqlTestUnitGBMonth,
				"zone_redundancy_compute": sqlTestUnitHour,
				sqlTestLicenseKey:         sqlTestUnitHour,
				"size_gb":                 "GB",
			},
			wantQuery: true,
		},
		{
			name:     "BasePrice keeps compute rate only",
			tags:     map[string]string{"size_gb": "100", "licenseType": "BasePrice"},
			wantRate: computeItem.RetailPrice,
			wantHints: map[string]string{
				"compute": sqlTestUnitHour,
				"storage": sqlTestUnitGBMonth,
				"size_gb": "GB",
			},
			wantQuery: false,
		},
		{
			name:     "zone redundant BasePrice",
			tags:     map[string]string{"size_gb": "100", "zone_redundant": "true", "licenseType": "BasePrice"},
			wantRate: computeItem.RetailPrice,
			wantHints: map[string]string{
				"compute":                 sqlTestUnitHour,
				"storage":                 sqlTestUnitGBMonth,
				"zone_redundancy_compute": sqlTestUnitHour,
				"size_gb":                 "GB",
			},
			wantQuery: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, filters := newCapturingSQLCalc(t, compute.Items, storage.Items, license.Items)
			resp, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
				Resource: sqlProjectedRequest(sqlTestCanonicalType, "eastus", "GP_Gen5_2", tt.tags).GetResource(),
			})
			if err != nil {
				t.Fatalf("GetPricingSpec() failed: %v", err)
			}
			wantAssumption := "without the SQL licence (Azure Hybrid Benefit)"
			if tt.wantQuery {
				wantAssumption = "includes the SQL licence"
			}
			if got := strings.Join(resp.GetSpec().GetAssumptions(), "; "); !strings.Contains(got, wantAssumption) {
				t.Fatalf("assumptions = %q, want %q", got, wantAssumption)
			}
			spec := resp.GetSpec()
			if spec.GetBillingMode() != specBillingPerHour || spec.GetUnit() != specUnitHour {
				t.Fatalf("mode/unit = %s/%s, want %s/%s",
					spec.GetBillingMode(), spec.GetUnit(), specBillingPerHour, specUnitHour)
			}
			if math.Abs(spec.GetRatePerUnit()-tt.wantRate) > 1e-9 {
				t.Fatalf("rate_per_unit = %v, want %v", spec.GetRatePerUnit(), tt.wantRate)
			}
			assertMetricHints(t, spec.GetMetricHints(), tt.wantHints)
			sawLicense := false
			for _, filter := range filters() {
				if strings.Contains(filter, sqlTestLicenseProduct) {
					sawLicense = true
				}
			}
			if sawLicense != tt.wantQuery {
				t.Fatalf("queried license = %v, want %v", sawLicense, tt.wantQuery)
			}
		})
	}
}

func TestGetProjectedCost_SQLPulumiNativeAndClassicLicense_ReadsTagsAndAttributes(t *testing.T) {
	t.Parallel()

	compute, storage := loadSQLFixtures(t)
	license := loadSQLLicenseFixture(t)
	compute4 := requireSQLItem(
		t, compute.Items, sqlTestComputeProduct, "4 vCore", sqlTestMeterVCore, sqlTestUnitHour,
	)
	zoneCompute4 := requireSQLItem(
		t, compute.Items, sqlTestComputeProduct, "4 vCore Zone Redundancy", sqlTestMeterZone, sqlTestUnitHour,
	)
	zoneStorage := requireSQLItem(
		t, storage.Items, sqlTestStorageProduct, sqlTestZoneStorageSKU, sqlTestMeterZoneStored, sqlTestUnitGBMonth,
	)
	licenseItem := requireSQLLicenseItem(t, license.Items, "Global")

	const sizeGB = 64.0
	const vcores = 4
	baseBreakdown := map[string]float64{
		"compute":                 compute4.RetailPrice * pluginsdk.HoursPerMonth,
		"storage":                 zoneStorage.RetailPrice * sizeGB,
		"zone_redundancy_compute": zoneCompute4.RetailPrice * pluginsdk.HoursPerMonth,
	}
	includedBreakdown := map[string]float64{
		"compute":                 compute4.RetailPrice * pluginsdk.HoursPerMonth,
		"storage":                 zoneStorage.RetailPrice * sizeGB,
		"zone_redundancy_compute": zoneCompute4.RetailPrice * pluginsdk.HoursPerMonth,
		sqlTestLicenseKey:         licenseItem.RetailPrice * float64(vcores) * pluginsdk.HoursPerMonth,
	}

	tests := []struct {
		name         string
		resource     *finfocusv1.ResourceDescriptor
		wantIncluded bool
	}{
		{
			name: "native dotted tags BasePrice",
			resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "azure-native:sql:Database",
				Region:       "eastus",
				Sku:          "GP_Gen5",
				Tags: map[string]string{
					"sku.name":      "GP_Gen5",
					"sku.capacity":  "4",
					"zoneRedundant": "true",
					"licenseType":   "BasePrice",
					"size_gb":       "64",
				},
			},
			wantIncluded: false,
		},
		{
			name: "native dotted tags LicenseIncluded",
			resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "azure-native:sql:Database",
				Region:       "eastus",
				Sku:          "GP_Gen5",
				Tags: map[string]string{
					"sku.name":      "GP_Gen5",
					"sku.capacity":  "4",
					"zoneRedundant": "true",
					"licenseType":   "LicenseIncluded",
					"size_gb":       "64",
				},
			},
			wantIncluded: true,
		},
		{
			name: "native attributes BasePrice",
			resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "azure-native:sql:Database",
				Region:       "eastus",
				Tags:         map[string]string{"size_gb": "64"},
				Attributes: mustAttributes(t, map[string]any{
					"sku":           map[string]any{"name": "GP_Gen5", "capacity": 4},
					"zoneRedundant": true,
					"licenseType":   "BasePrice",
				}),
			},
			wantIncluded: false,
		},
		{
			name: "native attributes unknown licenseType reads as included",
			resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "azure-native:sql:Database",
				Region:       "eastus",
				Tags:         map[string]string{"size_gb": "64"},
				Attributes: mustAttributes(t, map[string]any{
					"sku":           map[string]any{"name": "GP_Gen5", "capacity": 4},
					"zoneRedundant": true,
					"licenseType":   pulumiUnknownValue,
				}),
			},
			wantIncluded: true,
		},
		{
			name: "classic dotted tags BasePrice",
			resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "azure:mssql/database:Database",
				Region:       "eastus",
				Tags: map[string]string{
					"skuName":       "GP_Gen5_4",
					"zoneRedundant": "true",
					"licenseType":   "BasePrice",
					"size_gb":       "64",
				},
			},
			wantIncluded: false,
		},
		{
			name: "classic dotted tags LicenseIncluded",
			resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "azure:mssql/database:Database",
				Region:       "eastus",
				Tags: map[string]string{
					"skuName":       "GP_Gen5_4",
					"zoneRedundant": "true",
					"licenseType":   "LicenseIncluded",
					"size_gb":       "64",
				},
			},
			wantIncluded: true,
		},
		{
			name: "classic attributes BasePrice",
			resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "azure:mssql/database:Database",
				Region:       "eastus",
				Tags:         map[string]string{"size_gb": "64"},
				Attributes: mustAttributes(t, map[string]any{
					"skuName":       "GP_Gen5_4",
					"zoneRedundant": true,
					"licenseType":   "BasePrice",
				}),
			},
			wantIncluded: false,
		},
		{
			name: "classic attributes LicenseIncluded",
			resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "azure:mssql/database:Database",
				Region:       "eastus",
				Tags:         map[string]string{"size_gb": "64"},
				Attributes: mustAttributes(t, map[string]any{
					"skuName":       "GP_Gen5_4",
					"zoneRedundant": true,
					"licenseType":   "LicenseIncluded",
				}),
			},
			wantIncluded: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, _ := newCapturingSQLCalc(t, compute.Items, storage.Items, license.Items)
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: tt.resource,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() failed: %v", err)
			}
			wantBreakdown := baseBreakdown
			wantUnit := compute4.RetailPrice
			if tt.wantIncluded {
				wantBreakdown = includedBreakdown
				wantUnit = compute4.RetailPrice + licenseItem.RetailPrice*float64(vcores)
			}
			assertSQLBreakdown(t, resp, wantBreakdown, wantUnit)
		})
	}
}

func TestGetProjectedCost_SQLCacheExpiry_UsesEarliestOfAllPages(t *testing.T) {
	t.Parallel()

	compute, storage := loadSQLFixtures(t)
	license := loadSQLLicenseFixture(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		items := sqlItemsForFilterWithLicense(r.URL.Query().Get("$filter"), compute.Items, storage.Items, license.Items)
		resp := azureclient.PriceResponse{Items: items, Count: len(items)}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	cfg := azureclient.DefaultConfig()
	cfg.BaseURL = server.URL
	cfg.Logger = zerolog.Nop()
	client, err := azureclient.NewClient(cfg)
	if err != nil {
		t.Fatalf("NewClient() failed: %v", err)
	}
	cacheCfg := azureclient.DefaultCacheConfig()
	cacheCfg.Logger = zerolog.Nop()
	cacheCfg.TTL = time.Hour
	cached, err := azureclient.NewCachedClient(client, cacheCfg)
	if err != nil {
		t.Fatalf("NewCachedClient() failed: %v", err)
	}
	t.Cleanup(func() { cached.Close() })
	calc := NewCalculator(zerolog.Nop(), cached)

	// Warm the license page first so its cache expiry is earlier than compute and storage.
	licenseWarm, err := cached.GetPrices(context.Background(), azureclient.PriceQuery{
		ArmRegionName: "Global",
		ServiceName:   sqlTestService,
		ProductName:   sqlTestLicenseProduct,
		CurrencyCode:  "USD",
	})
	if err != nil {
		t.Fatalf("warm license page: %v", err)
	}
	time.Sleep(15 * time.Millisecond)

	resp, err := calc.GetProjectedCost(context.Background(), sqlProjectedRequest(
		sqlTestCanonicalType,
		"eastus",
		"GP_Gen5_2",
		map[string]string{"size_gb": "100"},
	))
	if err != nil {
		t.Fatalf("GetProjectedCost() failed: %v", err)
	}
	got := resp.GetExpiresAt().AsTime()
	if !got.Equal(licenseWarm.ExpiresAt) {
		t.Fatalf("expires_at = %v, want earliest license page expiry %v", got, licenseWarm.ExpiresAt)
	}
}
