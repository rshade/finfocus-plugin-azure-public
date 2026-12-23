package pricing

import (
	"context"
	"math"
	"strconv"
	"testing"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const (
	testVMRegion           = "eastus"
	testVMSKU              = "Standard_D2s_v5"
	testVMBaseHourly       = 0.096
	testVMWindowsHourly    = 0.188
	testVMSpotBaseHourly   = 0.020266
	testVMSpotWinHourly    = 0.039687
	testVMLowPriBaseHourly = 0.019
	testVMLowPriWinHourly  = 0.075
)

func d2sv5EastUSRows() []azureclient.PriceItem {
	return []azureclient.PriceItem{
		d2sv5Row("Virtual Machines Dsv5 Series", "D2s v5 Low Priority", testVMLowPriBaseHourly, "USD"),
		d2sv5Row("Virtual Machines Dsv5 Series Windows", "D2s v5 Low Priority", testVMLowPriWinHourly, "USD"),
		d2sv5Row("Virtual Machines Dsv5 Series", "D2s v5", testVMBaseHourly, "USD"),
		d2sv5Row("Virtual Machines Dsv5 Series Windows", "D2s v5", testVMWindowsHourly, "USD"),
		d2sv5Row("Virtual Machines Dsv5 Series", "D2s v5 Spot", testVMSpotBaseHourly, "USD"),
		d2sv5Row("Virtual Machines Dsv5 Series Windows", "D2s v5 Spot", testVMSpotWinHourly, "USD"),
	}
}

func d2sv5Row(product, meter string, price float64, currency string) azureclient.PriceItem {
	return azureclient.PriceItem{
		ArmRegionName: testVMRegion,
		ArmSkuName:    testVMSKU,
		ProductName:   product,
		SkuName:       meter,
		MeterName:     meter,
		CurrencyCode:  currency,
		RetailPrice:   price,
		UnitOfMeasure: "1 Hour",
		ServiceName:   "Virtual Machines",
	}
}

func assertFloatPtr(t *testing.T, name string, got *float64, want *float64) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Fatalf("%s = %v, want nil (unset)", name, *got)
		}
		return
	}
	if got == nil {
		t.Fatalf("%s = nil, want %v", name, *want)
	}
	if math.Abs(*got-*want) > 1e-9 {
		t.Fatalf("%s = %v, want %v", name, *got, *want)
	}
}

func floatPtr(v float64) *float64 {
	return &v
}

func assertProjectedLicense(
	t *testing.T,
	resp *finfocusv1.GetProjectedCostResponse,
	wantModel finfocusv1.LicenseModel,
	wantIncluded, wantBYOL *float64,
) {
	t.Helper()
	if err := pluginsdk.ValidateGetProjectedCostResponse(resp); err != nil {
		t.Fatalf("ValidateGetProjectedCostResponse() = %v", err)
	}
	if err := plugintesting.ValidateProjectedLicense(resp); err != nil {
		t.Fatalf("ValidateProjectedLicense() = %v", err)
	}
	if resp.GetLicenseModel() != wantModel {
		t.Fatalf("license_model = %s, want %s", resp.GetLicenseModel(), wantModel)
	}
	assertFloatPtr(t, "license_included_monthly_cost", resp.LicenseIncludedMonthlyCost, wantIncluded)
	assertFloatPtr(t, "bring_your_own_monthly_cost", resp.BringYourOwnMonthlyCost, wantBYOL)
	if resp.GetLicensePublisher() != "" || resp.GetLicenseProduct() != "" || resp.GetLicenseEdition() != "" {
		t.Fatalf("license hints = (%q, %q, %q), want all empty",
			resp.GetLicensePublisher(), resp.GetLicenseProduct(), resp.GetLicenseEdition())
	}
	if wantModel == finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED &&
		resp.LicenseIncludedMonthlyCost != nil &&
		resp.GetLicenseIncludedMonthlyCost() != resp.GetCostPerMonth() {
		t.Fatalf("license_included_monthly_cost = %v, cost_per_month = %v; want exact match",
			resp.GetLicenseIncludedMonthlyCost(), resp.GetCostPerMonth())
	}
	if wantModel == finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN &&
		resp.BringYourOwnMonthlyCost != nil &&
		resp.GetBringYourOwnMonthlyCost() != resp.GetCostPerMonth() {
		t.Fatalf("bring_your_own_monthly_cost = %v, cost_per_month = %v; want exact match",
			resp.GetBringYourOwnMonthlyCost(), resp.GetCostPerMonth())
	}
}

func assertEstimateLicense(
	t *testing.T,
	resp *finfocusv1.EstimateCostResponse,
	wantModel finfocusv1.LicenseModel,
	wantIncluded, wantBYOL *float64,
) {
	t.Helper()
	if err := pluginsdk.ValidateEstimateCostResponse(resp); err != nil {
		t.Fatalf("ValidateEstimateCostResponse() = %v", err)
	}
	if err := plugintesting.ValidateEstimateLicense(resp); err != nil {
		t.Fatalf("ValidateEstimateLicense() = %v", err)
	}
	if resp.GetLicenseModel() != wantModel {
		t.Fatalf("license_model = %s, want %s", resp.GetLicenseModel(), wantModel)
	}
	assertFloatPtr(t, "license_included_monthly_cost", resp.LicenseIncludedMonthlyCost, wantIncluded)
	assertFloatPtr(t, "bring_your_own_monthly_cost", resp.BringYourOwnMonthlyCost, wantBYOL)
	if resp.GetLicensePublisher() != "" || resp.GetLicenseProduct() != "" || resp.GetLicenseEdition() != "" {
		t.Fatalf("license hints = (%q, %q, %q), want all empty",
			resp.GetLicensePublisher(), resp.GetLicenseProduct(), resp.GetLicenseEdition())
	}
	if wantModel == finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED &&
		resp.LicenseIncludedMonthlyCost != nil &&
		resp.GetLicenseIncludedMonthlyCost() != resp.GetCostMonthly() {
		t.Fatalf("license_included_monthly_cost = %v, cost_monthly = %v; want exact match",
			resp.GetLicenseIncludedMonthlyCost(), resp.GetCostMonthly())
	}
	if wantModel == finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN &&
		resp.BringYourOwnMonthlyCost != nil &&
		resp.GetBringYourOwnMonthlyCost() != resp.GetCostMonthly() {
		t.Fatalf("bring_your_own_monthly_cost = %v, cost_monthly = %v; want exact match",
			resp.GetBringYourOwnMonthlyCost(), resp.GetCostMonthly())
	}
}

func TestVMLicenseCosts_WindowsWithAndWithoutLicenseType_ReportsBothCosts(t *testing.T) {
	t.Parallel()

	wantIncluded := testVMWindowsHourly * pluginsdk.HoursPerMonth
	wantBYOL := testVMBaseHourly * pluginsdk.HoursPerMonth

	tests := []struct {
		name        string
		licenseType string
		wantModel   finfocusv1.LicenseModel
		wantCost    float64
	}{
		{
			name:      "no licenseType",
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantCost:  wantIncluded,
		},
		{
			name:        "Windows_Server",
			licenseType: "Windows_Server",
			wantModel:   finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantCost:    wantBYOL,
		},
		{
			name:        "Windows_Client",
			licenseType: "Windows_Client",
			wantModel:   finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantCost:    wantBYOL,
		},
		{
			name:        "windows_server lowercase",
			licenseType: "windows_server",
			wantModel:   finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantCost:    wantBYOL,
		},
		{
			name:        "WINDOWS_CLIENT uppercase",
			licenseType: "WINDOWS_CLIENT",
			wantModel:   finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantCost:    wantBYOL,
		},
		{
			name:        "None keeps included",
			licenseType: "None",
			wantModel:   finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantCost:    wantIncluded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc, filters := newCapturingPricingCalc(t, d2sv5EastUSRows())
			tags := map[string]string{}
			attrs := map[string]any{
				"location": testVMRegion,
				"vmSize":   testVMSKU,
			}
			if tt.licenseType != "" {
				tags["licenseType"] = tt.licenseType
				attrs["licenseType"] = tt.licenseType
			}

			projResp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: "azure:compute/windowsVirtualMachine:WindowsVirtualMachine",
					Region:       testVMRegion,
					Sku:          testVMSKU,
					Tags:         tags,
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if math.Abs(projResp.GetCostPerMonth()-tt.wantCost) > 1e-9 {
				t.Fatalf("GetProjectedCost() cost = %v, want %v", projResp.GetCostPerMonth(), tt.wantCost)
			}
			assertProjectedLicense(t, projResp, tt.wantModel, floatPtr(wantIncluded), floatPtr(wantBYOL))
			// Selected page, preview, reservation, and regionless page: no extra license query.
			if got := len(filters()); got != 4 {
				t.Fatalf("upstream queries = %d, want 4 (no extra license query)", got)
			}

			estCalc, estFilters := newCapturingPricingCalc(t, d2sv5EastUSRows())
			estResp, err := estCalc.EstimateCost(context.Background(), newEstimateCostRequest(
				t,
				"azure:compute/windowsVirtualMachine:WindowsVirtualMachine",
				attrs,
			))
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if math.Abs(estResp.GetCostMonthly()-tt.wantCost) > 1e-9 {
				t.Fatalf("EstimateCost() cost = %v, want %v", estResp.GetCostMonthly(), tt.wantCost)
			}
			assertEstimateLicense(t, estResp, tt.wantModel, floatPtr(wantIncluded), floatPtr(wantBYOL))
			if got := len(estFilters()); got != 4 {
				t.Fatalf("estimate upstream queries = %d, want 4 (no extra license query)", got)
			}
		})
	}
}

func TestVMLicenseCosts_LinuxGuest_LeavesLicenseFieldsUnset(t *testing.T) {
	t.Parallel()

	wantLinux := testVMBaseHourly * pluginsdk.HoursPerMonth
	tests := []struct {
		name         string
		resourceType string
		tags         map[string]string
		attrs        map[string]any
	}{
		{
			name:         "classic linux vm",
			resourceType: "azure:compute/linuxVirtualMachine:LinuxVirtualMachine",
			attrs:        map[string]any{"location": testVMRegion, "vmSize": testVMSKU},
		},
		{
			name:         "native linux vm",
			resourceType: "azure-native:compute:VirtualMachine",
			attrs:        map[string]any{"location": testVMRegion, "vmSize": testVMSKU},
		},
		{
			name:         "linux vm with Windows_Server licenseType ignored",
			resourceType: "azure:compute/linuxVirtualMachine:LinuxVirtualMachine",
			tags:         map[string]string{"licenseType": "Windows_Server"},
			attrs: map[string]any{
				"location":    testVMRegion,
				"vmSize":      testVMSKU,
				"licenseType": "Windows_Server",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calc := newPricingCalc(t, d2sv5EastUSRows())

			projResp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: tt.resourceType,
					Region:       testVMRegion,
					Sku:          testVMSKU,
					Tags:         tt.tags,
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if math.Abs(projResp.GetCostPerMonth()-wantLinux) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", projResp.GetCostPerMonth(), wantLinux)
			}
			assertProjectedLicense(t, projResp, finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED, nil, nil)

			estResp, err := calc.EstimateCost(
				context.Background(),
				newEstimateCostRequest(t, tt.resourceType, tt.attrs),
			)
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if math.Abs(estResp.GetCostMonthly()-wantLinux) > 1e-9 {
				t.Fatalf("cost_monthly = %v, want %v", estResp.GetCostMonthly(), wantLinux)
			}
			assertEstimateLicense(t, estResp, finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED, nil, nil)
		})
	}
}

func TestVMLicenseCosts_SpotWindows_UsesSpotRowsForBothModels(t *testing.T) {
	t.Parallel()

	wantSpotIncluded := testVMSpotWinHourly * pluginsdk.HoursPerMonth
	wantSpotBYOL := testVMSpotBaseHourly * pluginsdk.HoursPerMonth

	tests := []struct {
		name        string
		licenseType string
		wantModel   finfocusv1.LicenseModel
		wantCost    float64
	}{
		{
			name:      "spot included",
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantCost:  wantSpotIncluded,
		},
		{
			name:        "spot hybrid benefit",
			licenseType: "Windows_Server",
			wantModel:   finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantCost:    wantSpotBYOL,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calc := newPricingCalc(t, d2sv5EastUSRows())

			tags := map[string]string{
				"priority": "Spot",
				"osProfile.windowsConfiguration.provisionVMAgent": "true",
			}
			attrs := map[string]any{
				"location": testVMRegion,
				"vmSize":   testVMSKU,
				"priority": "Spot",
				"osProfile": map[string]any{
					"windowsConfiguration": map[string]any{"provisionVMAgent": true},
				},
			}
			if tt.licenseType != "" {
				tags["licenseType"] = tt.licenseType
				attrs["licenseType"] = tt.licenseType
			}

			projResp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: "azure-native:compute:VirtualMachine",
					Region:       testVMRegion,
					Sku:          testVMSKU,
					Tags:         tags,
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if projResp.GetPricingCategory() != finfocusv1.FocusPricingCategory_FOCUS_PRICING_CATEGORY_DYNAMIC {
				t.Fatalf("pricing_category = %s, want DYNAMIC", projResp.GetPricingCategory())
			}
			if math.Abs(projResp.GetCostPerMonth()-tt.wantCost) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", projResp.GetCostPerMonth(), tt.wantCost)
			}
			assertProjectedLicense(t, projResp, tt.wantModel, floatPtr(wantSpotIncluded), floatPtr(wantSpotBYOL))

			estResp, err := calc.EstimateCost(context.Background(), newEstimateCostRequest(
				t,
				"azure-native:compute:VirtualMachine",
				attrs,
			))
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if estResp.GetPricingCategory() != finfocusv1.FocusPricingCategory_FOCUS_PRICING_CATEGORY_DYNAMIC {
				t.Fatalf("pricing_category = %s, want DYNAMIC", estResp.GetPricingCategory())
			}
			if math.Abs(estResp.GetCostMonthly()-tt.wantCost) > 1e-9 {
				t.Fatalf("cost_monthly = %v, want %v", estResp.GetCostMonthly(), tt.wantCost)
			}
			assertEstimateLicense(t, estResp, tt.wantModel, floatPtr(wantSpotIncluded), floatPtr(wantSpotBYOL))
		})
	}
}

func TestVMLicenseCosts_ScaleSetInstances_ScalesBothCostsIncludingZero(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		resourceType string
		count        int
		countKey     string
		licenseType  string
		extraTags    map[string]string
		extraAttrs   map[string]any
		rows         []azureclient.PriceItem
		wantModel    finfocusv1.LicenseModel
		wantIncluded *float64
		wantBYOL     *float64
		wantCost     float64
	}{
		{
			name:         "classic windows vmss 3 instances included",
			resourceType: "azure:compute/windowsVirtualMachineScaleSet:WindowsVirtualMachineScaleSet",
			count:        3,
			countKey:     "instances",
			rows:         d2sv5EastUSRows(),
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(testVMWindowsHourly * pluginsdk.HoursPerMonth * 3),
			wantBYOL:     floatPtr(testVMBaseHourly * pluginsdk.HoursPerMonth * 3),
			wantCost:     testVMWindowsHourly * pluginsdk.HoursPerMonth * 3,
		},
		{
			name:         "classic windows vmss 3 instances BYOL",
			resourceType: "azure:compute/windowsVirtualMachineScaleSet:WindowsVirtualMachineScaleSet",
			count:        3,
			countKey:     "instances",
			licenseType:  "Windows_Server",
			rows:         d2sv5EastUSRows(),
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantIncluded: floatPtr(testVMWindowsHourly * pluginsdk.HoursPerMonth * 3),
			wantBYOL:     floatPtr(testVMBaseHourly * pluginsdk.HoursPerMonth * 3),
			wantCost:     testVMBaseHourly * pluginsdk.HoursPerMonth * 3,
		},
		{
			name:         "classic windows vmss 0 instances is real zero for existing rows",
			resourceType: "azure:compute/windowsVirtualMachineScaleSet:WindowsVirtualMachineScaleSet",
			count:        0,
			countKey:     "instances",
			rows:         d2sv5EastUSRows(),
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(0),
			wantBYOL:     floatPtr(0),
			wantCost:     0,
		},
		{
			name:         "classic windows vmss 0 instances with missing base row leaves BYOL nil",
			resourceType: "azure:compute/windowsVirtualMachineScaleSet:WindowsVirtualMachineScaleSet",
			count:        0,
			countKey:     "instances",
			rows: []azureclient.PriceItem{
				d2sv5Row("Virtual Machines Dsv5 Series Windows", "D2s v5", testVMWindowsHourly, "USD"),
			},
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(0),
			wantBYOL:     nil,
			wantCost:     0,
		},
		{
			name:         "native vmss 2 instances with sku.capacity",
			resourceType: "azure-native:compute:VirtualMachineScaleSet",
			count:        2,
			countKey:     "sku.capacity",
			extraTags:    map[string]string{"osProfile.windowsConfiguration.provisionVMAgent": "true"},
			extraAttrs: map[string]any{
				"osProfile": map[string]any{"windowsConfiguration": map[string]any{"provisionVMAgent": true}},
			},
			rows:         d2sv5EastUSRows(),
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(testVMWindowsHourly * pluginsdk.HoursPerMonth * 2),
			wantBYOL:     floatPtr(testVMBaseHourly * pluginsdk.HoursPerMonth * 2),
			wantCost:     testVMWindowsHourly * pluginsdk.HoursPerMonth * 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calc := newPricingCalc(t, tt.rows)

			tags := map[string]string{tt.countKey: strconv.Itoa(tt.count)}
			attrs := map[string]any{
				"location":  testVMRegion,
				"sku":       testVMSKU,
				tt.countKey: tt.count,
			}
			for k, v := range tt.extraTags {
				tags[k] = v
			}
			for k, v := range tt.extraAttrs {
				attrs[k] = v
			}
			if tt.licenseType != "" {
				tags["licenseType"] = tt.licenseType
				attrs["licenseType"] = tt.licenseType
			}

			projResp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: tt.resourceType,
					Region:       testVMRegion,
					Sku:          testVMSKU,
					Tags:         tags,
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if math.Abs(projResp.GetCostPerMonth()-tt.wantCost) > 1e-9 {
				t.Fatalf("GetProjectedCost() cost = %v, want %v", projResp.GetCostPerMonth(), tt.wantCost)
			}
			assertProjectedLicense(t, projResp, tt.wantModel, tt.wantIncluded, tt.wantBYOL)

			estResp, err := calc.EstimateCost(context.Background(), newEstimateCostRequest(t, tt.resourceType, attrs))
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if math.Abs(estResp.GetCostMonthly()-tt.wantCost) > 1e-9 {
				t.Fatalf("EstimateCost() cost = %v, want %v", estResp.GetCostMonthly(), tt.wantCost)
			}
			assertEstimateLicense(t, estResp, tt.wantModel, tt.wantIncluded, tt.wantBYOL)
		})
	}
}

func TestVMLicenseCosts_MissingOrZeroRow_LeavesFieldUnset(t *testing.T) {
	t.Parallel()

	wantIncluded := testVMWindowsHourly * pluginsdk.HoursPerMonth
	wantBYOL := testVMBaseHourly * pluginsdk.HoursPerMonth

	unitPriceFallbackBase := d2sv5Row("Virtual Machines Dsv5 Series", "D2s v5", 0, "USD")
	unitPriceFallbackBase.UnitPrice = testVMBaseHourly

	tests := []struct {
		name         string
		rows         []azureclient.PriceItem
		licenseType  string
		wantModel    finfocusv1.LicenseModel
		wantIncluded *float64
		wantBYOL     *float64
		wantCost     float64
	}{
		{
			name: "only Windows row present",
			rows: []azureclient.PriceItem{
				d2sv5Row("Virtual Machines Dsv5 Series Windows", "D2s v5", testVMWindowsHourly, "USD"),
			},
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantIncluded),
			wantBYOL:     nil,
			wantCost:     wantIncluded,
		},
		{
			name: "only base row present with Hybrid Benefit",
			rows: []azureclient.PriceItem{
				d2sv5Row("Virtual Machines Dsv5 Series", "D2s v5", testVMBaseHourly, "USD"),
			},
			licenseType:  "Windows_Server",
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantIncluded: nil,
			wantBYOL:     floatPtr(wantBYOL),
			wantCost:     wantBYOL,
		},
		{
			name: "zero-priced base row leaves BYOL unset",
			rows: []azureclient.PriceItem{
				d2sv5Row("Virtual Machines Dsv5 Series", "D2s v5", 0, "USD"),
				d2sv5Row("Virtual Machines Dsv5 Series Windows", "D2s v5", testVMWindowsHourly, "USD"),
			},
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantIncluded),
			wantBYOL:     nil,
			wantCost:     wantIncluded,
		},
		{
			name: "zero-priced Windows row with Hybrid Benefit leaves included unset",
			rows: []azureclient.PriceItem{
				d2sv5Row("Virtual Machines Dsv5 Series", "D2s v5", testVMBaseHourly, "USD"),
				d2sv5Row("Virtual Machines Dsv5 Series Windows", "D2s v5", 0, "USD"),
			},
			licenseType:  "Windows_Server",
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantIncluded: nil,
			wantBYOL:     floatPtr(wantBYOL),
			wantCost:     wantBYOL,
		},
		{
			name: "zero-priced Windows row selected leaves included unset",
			rows: []azureclient.PriceItem{
				d2sv5Row("Virtual Machines Dsv5 Series", "D2s v5", testVMBaseHourly, "USD"),
				d2sv5Row("Virtual Machines Dsv5 Series Windows", "D2s v5", 0, "USD"),
			},
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: nil,
			wantBYOL:     floatPtr(wantBYOL),
			wantCost:     0,
		},
		{
			name: "zero RetailPrice with positive UnitPrice still prices BYOL",
			rows: []azureclient.PriceItem{
				unitPriceFallbackBase,
				d2sv5Row("Virtual Machines Dsv5 Series Windows", "D2s v5", testVMWindowsHourly, "USD"),
			},
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantIncluded),
			wantBYOL:     floatPtr(wantBYOL),
			wantCost:     wantIncluded,
		},
		{
			name: "different currency base row leaves BYOL unset",
			rows: []azureclient.PriceItem{
				d2sv5Row("Virtual Machines Dsv5 Series", "D2s v5", testVMBaseHourly, "EUR"),
				d2sv5Row("Virtual Machines Dsv5 Series Windows", "D2s v5", testVMWindowsHourly, "USD"),
			},
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantIncluded),
			wantBYOL:     nil,
			wantCost:     wantIncluded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calc := newPricingCalc(t, tt.rows)

			tags := map[string]string{}
			attrs := map[string]any{
				"location": testVMRegion,
				"vmSize":   testVMSKU,
			}
			if tt.licenseType != "" {
				tags["licenseType"] = tt.licenseType
				attrs["licenseType"] = tt.licenseType
			}

			projResp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider:     "azure",
					ResourceType: "azure:compute/windowsVirtualMachine:WindowsVirtualMachine",
					Region:       testVMRegion,
					Sku:          testVMSKU,
					Tags:         tags,
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if math.Abs(projResp.GetCostPerMonth()-tt.wantCost) > 1e-9 {
				t.Fatalf("GetProjectedCost() cost = %v, want %v", projResp.GetCostPerMonth(), tt.wantCost)
			}
			assertProjectedLicense(t, projResp, tt.wantModel, tt.wantIncluded, tt.wantBYOL)

			estResp, err := calc.EstimateCost(context.Background(), newEstimateCostRequest(
				t,
				"azure:compute/windowsVirtualMachine:WindowsVirtualMachine",
				attrs,
			))
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if math.Abs(estResp.GetCostMonthly()-tt.wantCost) > 1e-9 {
				t.Fatalf("EstimateCost() cost = %v, want %v", estResp.GetCostMonthly(), tt.wantCost)
			}
			assertEstimateLicense(t, estResp, tt.wantModel, tt.wantIncluded, tt.wantBYOL)
		})
	}
}

func TestVMLicenseCosts_NativeAndClassicInputs_DottedTagsAndAttributes(t *testing.T) {
	t.Parallel()

	wantIncluded := testVMWindowsHourly * pluginsdk.HoursPerMonth
	wantBYOL := testVMBaseHourly * pluginsdk.HoursPerMonth

	tests := []struct {
		name         string
		resourceType string
		tags         map[string]string
		attrs        map[string]any
		wantModel    finfocusv1.LicenseModel
		wantCost     float64
	}{
		{
			name:         "native dotted tags included",
			resourceType: "azure-native:compute:VirtualMachine",
			tags: map[string]string{
				"osProfile.windowsConfiguration.provisionVMAgent": "true",
			},
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantCost:  wantIncluded,
		},
		{
			name:         "native dotted tags hybrid benefit",
			resourceType: "azure-native:compute:VirtualMachine",
			tags: map[string]string{
				"osProfile.windowsConfiguration.provisionVMAgent": "true",
				"licenseType": "Windows_Server",
			},
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantCost:  wantBYOL,
		},
		{
			name:         "native attributes included",
			resourceType: "azure-native:compute:VirtualMachine",
			attrs: map[string]any{
				"osProfile": map[string]any{
					"computerName":         "win1",
					"windowsConfiguration": map[string]any{"provisionVMAgent": true},
				},
			},
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantCost:  wantIncluded,
		},
		{
			name:         "native attributes hybrid benefit",
			resourceType: "azure-native:compute:VirtualMachine",
			attrs: map[string]any{
				"licenseType": "Windows_Client",
				"osProfile": map[string]any{
					"computerName":         "win1",
					"windowsConfiguration": map[string]any{"provisionVMAgent": true},
				},
			},
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantCost:  wantBYOL,
		},
		{
			name:         "classic windows token attributes hybrid benefit",
			resourceType: "azure:compute/windowsVirtualMachine:WindowsVirtualMachine",
			attrs: map[string]any{
				"licenseType": "Windows_Server",
			},
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantCost:  wantBYOL,
		},
		{
			name:         "legacy classic vm osProfileWindowsConfig dotted tag",
			resourceType: "azure:compute/virtualMachine:VirtualMachine",
			tags: map[string]string{
				"osProfileWindowsConfig.provisionVmAgent": "true",
			},
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantCost:  wantIncluded,
		},
		{
			name:         "legacy classic vm osProfileWindowsConfig attributes",
			resourceType: "azure:compute/virtualMachine:VirtualMachine",
			attrs: map[string]any{
				"osProfileWindowsConfig": map[string]any{"provisionVmAgent": true},
			},
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantCost:  wantIncluded,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calc := newPricingCalc(t, d2sv5EastUSRows())

			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: tt.resourceType,
				Region:       testVMRegion,
				Sku:          testVMSKU,
				Tags:         tt.tags,
			}
			if tt.attrs != nil {
				desc.Attributes = mustAttributes(t, tt.attrs)
			}

			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: desc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if math.Abs(resp.GetCostPerMonth()-tt.wantCost) > 1e-9 {
				t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), tt.wantCost)
			}
			assertProjectedLicense(t, resp, tt.wantModel, floatPtr(wantIncluded), floatPtr(wantBYOL))
		})
	}
}

func TestEstimateCost_NativeWindowsVM_MatchesProjectedAndDetectsBlocks(t *testing.T) {
	t.Parallel()

	wantIncluded := testVMWindowsHourly * pluginsdk.HoursPerMonth
	wantBYOL := testVMBaseHourly * pluginsdk.HoursPerMonth

	tests := []struct {
		name         string
		resourceType string
		attrs        map[string]any
		wantCost     float64
		wantModel    finfocusv1.LicenseModel
		wantIncluded *float64
		wantBYOL     *float64
	}{
		{
			name:         "native nested windowsConfiguration",
			resourceType: "azure-native:compute:VirtualMachine",
			attrs: map[string]any{
				"location": testVMRegion,
				"vmSize":   testVMSKU,
				"osProfile": map[string]any{
					"windowsConfiguration": map[string]any{"provisionVMAgent": true},
				},
			},
			wantCost:     wantIncluded,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantIncluded),
			wantBYOL:     floatPtr(wantBYOL),
		},
		{
			name:         "native nested windowsConfiguration with Hybrid Benefit",
			resourceType: "azure-native:compute:VirtualMachine",
			attrs: map[string]any{
				"location":    testVMRegion,
				"vmSize":      testVMSKU,
				"licenseType": "Windows_Server",
				"osProfile": map[string]any{
					"windowsConfiguration": map[string]any{"provisionVMAgent": true},
				},
			},
			wantCost:     wantBYOL,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantIncluded: floatPtr(wantIncluded),
			wantBYOL:     floatPtr(wantBYOL),
		},
		{
			name:         "native empty windowsConfiguration object is Windows",
			resourceType: "azure-native:compute:VirtualMachine",
			attrs: map[string]any{
				"location": testVMRegion,
				"vmSize":   testVMSKU,
				"osProfile": map[string]any{
					"windowsConfiguration": map[string]any{},
				},
			},
			wantCost:     wantIncluded,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantIncluded),
			wantBYOL:     floatPtr(wantBYOL),
		},
		{
			name:         "native null windowsConfiguration is Linux",
			resourceType: "azure-native:compute:VirtualMachine",
			attrs: map[string]any{
				"location": testVMRegion,
				"vmSize":   testVMSKU,
				"osProfile": map[string]any{
					"windowsConfiguration": nil,
				},
			},
			wantCost:  wantBYOL,
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED,
		},
		{
			name:         "native empty list windowsConfiguration is Linux",
			resourceType: "azure-native:compute:VirtualMachine",
			attrs: map[string]any{
				"location": testVMRegion,
				"vmSize":   testVMSKU,
				"osProfile": map[string]any{
					"windowsConfiguration": []any{},
				},
			},
			wantCost:  wantBYOL,
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED,
		},
		{
			name:         "native dotted windowsConfiguration attribute",
			resourceType: "azure-native:compute:VirtualMachine",
			attrs: map[string]any{
				"location": testVMRegion,
				"vmSize":   testVMSKU,
				"osProfile.windowsConfiguration.provisionVMAgent": true,
			},
			wantCost:     wantIncluded,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantIncluded),
			wantBYOL:     floatPtr(wantBYOL),
		},
		{
			name:         "legacy osProfileWindowsConfig object is Windows",
			resourceType: "azure:compute/virtualMachine:VirtualMachine",
			attrs: map[string]any{
				"location":               testVMRegion,
				"vmSize":                 testVMSKU,
				"osProfileWindowsConfig": map[string]any{"provisionVmAgent": true},
			},
			wantCost:     wantIncluded,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantIncluded),
			wantBYOL:     floatPtr(wantBYOL),
		},
		{
			name:         "legacy empty osProfileWindowsConfig object is Windows",
			resourceType: "azure:compute/virtualMachine:VirtualMachine",
			attrs: map[string]any{
				"location":               testVMRegion,
				"vmSize":                 testVMSKU,
				"osProfileWindowsConfig": map[string]any{},
			},
			wantCost:     wantIncluded,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantIncluded),
			wantBYOL:     floatPtr(wantBYOL),
		},
		{
			name:         "legacy null osProfileWindowsConfig is Linux",
			resourceType: "azure:compute/virtualMachine:VirtualMachine",
			attrs: map[string]any{
				"location":               testVMRegion,
				"vmSize":                 testVMSKU,
				"osProfileWindowsConfig": nil,
			},
			wantCost:  wantBYOL,
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED,
		},
		{
			name:         "legacy empty list osProfileWindowsConfig is Linux",
			resourceType: "azure:compute/virtualMachine:VirtualMachine",
			attrs: map[string]any{
				"location":               testVMRegion,
				"vmSize":                 testVMSKU,
				"osProfileWindowsConfig": []any{},
			},
			wantCost:  wantBYOL,
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED,
		},
		{
			name:         "empty resource type Linux stays unchanged",
			resourceType: "",
			attrs: map[string]any{
				"location": testVMRegion,
				"vmSize":   testVMSKU,
			},
			wantCost:  wantBYOL,
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calc := newPricingCalc(t, d2sv5EastUSRows())

			resp, err := calc.EstimateCost(context.Background(), newEstimateCostRequest(t, tt.resourceType, tt.attrs))
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if math.Abs(resp.GetCostMonthly()-tt.wantCost) > 1e-9 {
				t.Fatalf("cost_monthly = %v, want %v", resp.GetCostMonthly(), tt.wantCost)
			}
			assertEstimateLicense(t, resp, tt.wantModel, tt.wantIncluded, tt.wantBYOL)
		})
	}

	t.Run("native Windows without Windows row returns NotFound and does not fall back to Linux", func(t *testing.T) {
		t.Parallel()
		calc := newPricingCalc(t, []azureclient.PriceItem{
			d2sv5Row("Virtual Machines Dsv5 Series", "D2s v5", testVMBaseHourly, "USD"),
		})
		_, err := calc.EstimateCost(context.Background(), newEstimateCostRequest(
			t,
			"azure-native:compute:VirtualMachine",
			map[string]any{
				"location": testVMRegion,
				"vmSize":   testVMSKU,
				"osProfile": map[string]any{
					"windowsConfiguration": map[string]any{"provisionVMAgent": true},
				},
			},
		))
		if status.Code(err) != codes.NotFound {
			t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
		}
	})
}

func TestGetProjectedCost_DryRunWindowsVM_LeavesLicenseFieldsUnset(t *testing.T) {
	t.Parallel()

	calc := newPricingCalc(t, d2sv5EastUSRows())
	resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
		Resource: &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: "azure:compute/windowsVirtualMachine:WindowsVirtualMachine",
			Region:       testVMRegion,
			Sku:          testVMSKU,
		},
		DryRun: true,
	})
	if err != nil {
		t.Fatalf("GetProjectedCost(DryRun=true) error = %v", err)
	}
	wantCost := testVMWindowsHourly * pluginsdk.HoursPerMonth
	if math.Abs(resp.GetCostPerMonth()-wantCost) > 1e-9 {
		t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), wantCost)
	}
	assertProjectedLicense(t, resp, finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED, nil, nil)
}
