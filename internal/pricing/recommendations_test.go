package pricing

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
	"github.com/rshade/finfocus-plugin-azure-public/internal/estimation"
)

// realEastUSVMPrices returns the eastus USD/hour Linux and Windows price rows
// specified for issue #121 tests.
func realEastUSVMPrices() map[string][]azureclient.PriceItem {
	pairRows := func(armSKU, series string, linux, windows float64) []azureclient.PriceItem {
		meter := strings.TrimPrefix(armSKU, "Standard_")
		return []azureclient.PriceItem{
			{
				ArmRegionName: "eastus",
				ArmSkuName:    armSKU,
				ServiceName:   "Virtual Machines",
				ProductName:   "Virtual Machines " + series + " Series",
				SkuName:       meter,
				MeterName:     meter,
				Type:          "Consumption",
				UnitOfMeasure: "1 Hour",
				CurrencyCode:  "USD",
				RetailPrice:   linux,
			},
			{
				ArmRegionName: "eastus",
				ArmSkuName:    armSKU,
				ServiceName:   "Virtual Machines",
				ProductName:   "Virtual Machines " + series + " Series Windows",
				SkuName:       meter,
				MeterName:     meter,
				Type:          "Consumption",
				UnitOfMeasure: "1 Hour",
				CurrencyCode:  "USD",
				RetailPrice:   windows,
			},
		}
	}
	return map[string][]azureclient.PriceItem{
		"standard_ds3_v2":   pairRows("Standard_DS3_v2", "DSv2", 0.293, 0.476),
		"standard_d4ads_v5": pairRows("Standard_D4ads_v5", "Dadsv5", 0.206, 0.390),
		"standard_d4s_v4":   pairRows("Standard_D4s_v4", "Dsv4", 0.192, 0.376),
		"standard_d4as_v5":  pairRows("Standard_D4as_v5", "Dasv5", 0.172, 0.356),
		"standard_e4s_v3":   pairRows("Standard_E4s_v3", "Esv3", 0.252, 0.436),
		"standard_e4ads_v5": pairRows("Standard_E4ads_v5", "Eadsv5", 0.262, 0.446),
		"standard_d2_v2":    pairRows("Standard_D2_v2", "Dv2", 0.146, 0.238),
		"standard_d2ads_v5": pairRows("Standard_D2ads_v5", "Dadsv5", 0.103, 0.195),
	}
}

func newRecTestCalc(
	t *testing.T,
	rowsBySKU map[string][]azureclient.PriceItem,
	clock func() time.Time,
) (*Calculator, *atomic.Int32) {
	t.Helper()

	var requests atomic.Int32
	calc := newRoutedPricingCalc(t, func(r *http.Request) []azureclient.PriceItem {
		requests.Add(1)
		filter := strings.ToLower(r.URL.Query().Get("$filter"))
		if strings.Contains(filter, "reservation") || r.URL.Query().Get("api-version") != "" {
			t.Errorf("unexpected advisory query: %s", r.URL.String())
		}
		for sku, items := range rowsBySKU {
			if strings.Contains(filter, "armskuname eq '"+sku+"'") {
				return items
			}
		}
		return nil
	})
	if clock != nil {
		calc.now = clock
	}
	return calc, &requests
}

func fixedRecClock(t time.Time) func() time.Time {
	return func() time.Time { return t }
}

func assertValidRecommendations(t *testing.T, resp *finfocusv1.GetRecommendationsResponse) {
	t.Helper()
	if resp == nil {
		t.Fatal("response is nil")
	}
	if resp.GetSummary() == nil {
		t.Fatal("response summary is nil")
	}
	if err := pluginsdk.ValidateRecommendationSummary(resp.GetSummary()); err != nil {
		t.Fatalf("ValidateRecommendationSummary() error = %v", err)
	}
	for _, rec := range resp.GetRecommendations() {
		if err := pluginsdk.ValidateRecommendation(rec); err != nil {
			t.Fatalf("ValidateRecommendation(%q) error = %v", rec.GetId(), err)
		}
		if rec.GetCreatedAt() != nil {
			t.Fatalf("recommendation %q has non-nil created_at: %v", rec.GetId(), rec.GetCreatedAt())
		}
		if rec.GetSource() != PluginInfo().Name {
			t.Fatalf("recommendation %q source = %q, want %q", rec.GetId(), rec.GetSource(), PluginInfo().Name)
		}
		if rec.GetPricingCategory() != finfocusv1.FocusPricingCategory_FOCUS_PRICING_CATEGORY_UNSPECIFIED {
			t.Fatalf("recommendation %q pricing_category = %v, want UNSPECIFIED", rec.GetId(), rec.GetPricingCategory())
		}
	}
}

func recByModType(recs []*finfocusv1.Recommendation, modType string) *finfocusv1.Recommendation {
	for _, rec := range recs {
		if rec.GetModify().GetModificationType() == modType {
			return rec
		}
	}
	return nil
}

func TestVMGenerationUpgrades_AllPairs_MatchSpecTableInvariants(t *testing.T) {
	t.Parallel()

	const wantPairCount = 64
	if len(vmGenerationUpgrades) != wantPairCount {
		t.Fatalf("len(vmGenerationUpgrades) = %d, want %d", len(vmGenerationUpgrades), wantPairCount)
	}

	for key, pair := range vmGenerationUpgrades {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			srcSpec, ok := vmSizeSpecs[pair.source]
			if !ok {
				t.Fatalf("source %q missing from vmSizeSpecs", pair.source)
			}
			dstSpec, ok := vmSizeSpecs[pair.target]
			if !ok {
				t.Fatalf("target %q missing from vmSizeSpecs", pair.target)
			}
			if srcSpec.vCPUs != dstSpec.vCPUs {
				t.Fatalf("%s (%d vCPUs) -> %s (%d vCPUs): vCPU count mismatch",
					pair.source, srcSpec.vCPUs, pair.target, dstSpec.vCPUs)
			}
			if dstSpec.memoryGiB < srcSpec.memoryGiB {
				t.Fatalf("%s (%d GiB) -> %s (%d GiB): target memory smaller than source",
					pair.source, srcSpec.memoryGiB, pair.target, dstSpec.memoryGiB)
			}
			if (srcSpec.tempDiskGiB > 0) != (dstSpec.tempDiskGiB > 0) {
				t.Fatalf("%s (temp %d GiB) -> %s (temp %d GiB): temp disk presence mismatch",
					pair.source, srcSpec.tempDiskGiB, pair.target, dstSpec.tempDiskGiB)
			}
		})
	}

	// Verify case-insensitive matching, optional Standard_ prefix, and exclusions.
	for _, tc := range []struct {
		input      string
		wantFound  bool
		wantSource string
		wantTarget string
	}{
		{input: "Standard_DS3_v2", wantFound: true, wantSource: "Standard_DS3_v2", wantTarget: "Standard_D4ads_v5"},
		{input: "standard_ds3_v2", wantFound: true, wantSource: "Standard_DS3_v2", wantTarget: "Standard_D4ads_v5"},
		{input: "ds3_v2", wantFound: true, wantSource: "Standard_DS3_v2", wantTarget: "Standard_D4ads_v5"},
		{input: "D4s_v4", wantFound: true, wantSource: "Standard_D4s_v4", wantTarget: "Standard_D4as_v5"},
		{input: "Standard_DS2_v2_Promo", wantFound: false},
		{input: "Standard_D2_v3", wantFound: false},
		{input: "Standard_D2s_v3", wantFound: false},
		{input: "Standard_F2s_v2", wantFound: false},
		{input: "Standard_A2_v2", wantFound: false},
		{input: "Standard_B2s", wantFound: false},
		{input: "Standard_D1_v2", wantFound: false},
		{input: "Standard_DS1_v2", wantFound: false},
		{input: "Standard_E64is_v3", wantFound: false},
		{input: "Standard_E8-4s_v3", wantFound: false},
		{input: "Standard_D4_v4", wantFound: false},
		{input: "Standard_E4_v4", wantFound: false},
		{input: "Standard_D4d_v4", wantFound: false},
		{input: "Standard_E4d_v4", wantFound: false},
	} {
		pair, found := lookupVMGenerationUpgrade(tc.input)
		if found != tc.wantFound {
			t.Errorf("lookupVMGenerationUpgrade(%q) found = %v, want %v", tc.input, found, tc.wantFound)
			continue
		}
		if found && (pair.source != tc.wantSource || pair.target != tc.wantTarget) {
			t.Errorf("lookupVMGenerationUpgrade(%q) = %s->%s, want %s->%s",
				tc.input, pair.source, pair.target, tc.wantSource, tc.wantTarget)
		}
	}
}

func TestParseVMSeries_AllCases_MatchExpectedSeries(t *testing.T) {
	t.Parallel()

	positives := []struct {
		input      string
		wantSeries string
		wantDate   string
	}{
		{"D2_v2", "Dv2", "2028-05-01"},
		{"D11_v2", "Dv2", "2028-05-01"},
		{"Standard_D2_v2", "Dv2", "2028-05-01"},
		{"DS2_v2", "Dsv2", "2028-05-01"},
		{"DS11_v2", "Dsv2", "2028-05-01"},
		{"DS2_v2_Promo", "Dsv2", "2028-05-01"},
		{"DS11-1_v2", "Dsv2", "2028-05-01"},
		{"D2", "D", "2028-05-01"},
		{"D11", "D", "2028-05-01"},
		{"DS2", "Ds", "2028-05-01"},
		{"D2_v3", "Dv3", "2029-11-15"},
		{"D2s_v3", "Dsv3", "2029-11-15"},
		{"E2_v3", "Ev3", "2029-11-15"},
		{"E2s_v3", "Esv3", "2029-11-15"},
		{"E8-4s_v3", "Esv3", "2029-11-15"},
		{"E64is_v3", "Esv3", "2029-11-15"},
		{"A2_v2", "Av2", "2028-11-15"},
		{"A2m_v2", "Av2", "2028-11-15"},
		{"B2s", "B", "2028-11-15"},
		{"B1ls", "B", "2028-11-15"},
		{"B2ms", "B", "2028-11-15"},
		{"B20ms", "B", "2028-11-15"},
		{"F2", "F", "2028-11-15"},
		{"F2s", "Fs", "2028-11-15"},
		{"F2s_v2", "Fsv2", "2028-11-15"},
		{"F72s_v2", "Fsv2", "2028-11-15"},
		{"G5", "G", "2028-11-15"},
		{"GS5", "Gs", "2028-11-15"},
		{"GS5-16", "Gs", "2028-11-15"},
		{"L8s", "Ls", "2028-05-01"},
		{"L8s_v2", "Lsv2", "2028-11-15"},
		{"NV12s_v3", "NVv3", "2026-09-30"},
		{"NV4as_v4", "NVv4", "2026-09-30"},
		{"NC6s_v3", "NCv3", "2025-09-30"},
		{"NC24rs_v3", "NCv3", "2025-09-30"},
		{"NP10s", "NP", "2027-05-31"},
		{"HC44rs", "HC", "2027-05-31"},
		{"HB120rs_v2", "HBv2", "2027-05-31"},
		{"DC2s_v2", "DCsv2", "2026-06-30"},
		{"DC8_v2", "DCsv2", "2026-06-30"},
		{"DC2s_v3", "DCsv3", "2029-10-31"},
		{"DC2ds_v3", "DCdsv3", "2029-10-31"},
		{"DC4as_cc_v5", "DCas_cc_v5", "2026-09-01"},
		{"DC4ads_cc_v5", "DCads_cc_v5", "2026-09-01"},
		{"EC4as_cc_v5", "ECas_cc_v5", "2026-09-01"},
		{"EC4ads_cc_v5", "ECads_cc_v5", "2026-09-01"},
		{"Standard_M192idms_v2", "M192v2", "2027-03-31"},
		{"M192ids_v2", "M192v2", "2027-03-31"},
		{"M192ims_v2", "M192v2", "2027-03-31"},
		{"M192is_v2", "M192v2", "2027-03-31"},
		{"standard_ds2_v2_promo", "Dsv2", "2028-05-01"},
	}

	for _, tc := range positives {
		t.Run("match_"+tc.input, func(t *testing.T) {
			t.Parallel()
			entry, ok := lookupVMRetirement(tc.input)
			if !ok {
				t.Fatalf("lookupVMRetirement(%q) = false, want series %q", tc.input, tc.wantSeries)
			}
			if entry.series != tc.wantSeries {
				t.Fatalf("series = %q, want %q", entry.series, tc.wantSeries)
			}
			if gotDate := entry.date.Format(time.DateOnly); gotDate != tc.wantDate {
				t.Fatalf("date = %q, want %q", gotDate, tc.wantDate)
			}
		})
	}

	negatives := []string{
		"B2s_v2", "B2as_v2", "B2ats_v2", "B2pts_v2",
		"D2s_v4", "D2as_v4", "D2a_v4",
		"D2as_v5", "D2ads_v5", "D2ps_v5", "D2lds_v5",
		"E2as_v4", "E2bs_v5",
		"F2as_v6",
		"L8s_v3", "L8as_v3",
		"NV6", "NV36ads_A10_v5",
		"NC4as_T4_v3",
		"HB120rs_v3",
		"DC2as_v5",
		"M64s", "M192idms_v3",
		"A2", "Basic_A2",
		"", "junk", pulumiUnknownValue,
		"Standard_D2_", "Standard_D2__v3", "Standard_",
	}

	for _, input := range negatives {
		t.Run("nomatch_"+input, func(t *testing.T) {
			t.Parallel()
			if entry, ok := lookupVMRetirement(input); ok {
				t.Fatalf("lookupVMRetirement(%q) matched %q, want no match", input, entry.series)
			}
		})
	}
}

func TestGetRecommendations_GenerationUpgrade_RecommendsWhenCheaper(t *testing.T) {
	t.Parallel()

	clock := fixedRecClock(time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC))
	calc, _ := newRecTestCalc(t, realEastUSVMPrices(), clock)

	// Resolve an azurerm token to verify Terraform-resolved tokens work too.
	resolvedResp, err := calc.ResolveResourceTypes(context.Background(), &finfocusv1.ResolveResourceTypesRequest{
		SourceFormat: finfocusv1.SourceFormat_SOURCE_FORMAT_TERRAFORM,
		SourceTypes:  []string{"azurerm_linux_virtual_machine"},
	})
	if err != nil || len(resolvedResp.GetMappings()) != 1 {
		t.Fatalf("ResolveResourceTypes failed: resp=%v err=%v", resolvedResp, err)
	}
	resolvedLinuxType := resolvedResp.GetMappings()["azurerm_linux_virtual_machine"].GetPulumiToken()

	attrsOnly, err := structpb.NewStruct(map[string]any{
		"location": "eastus",
		"hardwareProfile": map[string]any{
			"vmSize": "Standard_D4s_v4",
		},
	})
	if err != nil {
		t.Fatalf("structpb.NewStruct: %v", err)
	}

	tests := []struct {
		name             string
		desc             *finfocusv1.ResourceDescriptor
		wantSource       string
		wantTarget       string
		wantCurrentHr    float64
		wantTargetHr     float64
		wantCount        int
		wantReason       finfocusv1.RecommendationReason
		wantRetirement   bool
		wantReasoningSub []string
		noReasoningSub   []string
	}{
		{
			name: "linux DS3_v2 classic token gets A and B",
			desc: &finfocusv1.ResourceDescriptor{
				Id:           "vm-linux-ds3",
				Provider:     "azure",
				ResourceType: "azure:compute/linuxVirtualMachine:LinuxVirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_DS3_v2",
			},
			wantSource:     "Standard_DS3_v2",
			wantTarget:     "Standard_D4ads_v5",
			wantCurrentHr:  0.293,
			wantTargetHr:   0.206,
			wantCount:      1,
			wantReason:     finfocusv1.RecommendationReason_RECOMMENDATION_REASON_OBSOLETE_GENERATION,
			wantRetirement: true,
			wantReasoningSub: []string{
				"on-demand list prices",
				"Intel to AMD",
				"the maximum number of data disks drops from 16 to 8",
				"the maximum number of network interfaces drops from 4 to 2",
				"CPU performance per vCPU may differ, so test CPU-heavy work before resizing",
			},
			noReasoningSub: []string{"temp disk", "full core"},
		},
		{
			name: "windows DS3_v2 classic token uses Windows rates",
			desc: &finfocusv1.ResourceDescriptor{
				Id:           "vm-win-ds3",
				Provider:     "azure",
				ResourceType: "azure:compute/windowsVirtualMachine:WindowsVirtualMachine",
				Region:       "eastus",
				Sku:          "ds3_v2",
			},
			wantSource:     "Standard_DS3_v2",
			wantTarget:     "Standard_D4ads_v5",
			wantCurrentHr:  0.476,
			wantTargetHr:   0.390,
			wantCount:      1,
			wantReason:     finfocusv1.RecommendationReason_RECOMMENDATION_REASON_OBSOLETE_GENERATION,
			wantRetirement: true,
		},
		{
			name: "windows hybrid benefit uses base rate for both sizes",
			desc: &finfocusv1.ResourceDescriptor{
				Id:           "vm-win-ahub",
				Provider:     "azure",
				ResourceType: "azure:compute/windowsVirtualMachine:WindowsVirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_DS3_v2",
				Tags:         map[string]string{"licenseType": "Windows_Server"},
			},
			wantSource:     "Standard_DS3_v2",
			wantTarget:     "Standard_D4ads_v5",
			wantCurrentHr:  0.293,
			wantTargetHr:   0.206,
			wantCount:      1,
			wantReason:     finfocusv1.RecommendationReason_RECOMMENDATION_REASON_OBSOLETE_GENERATION,
			wantRetirement: true,
		},
		{
			name: "native scale set multiplies by sku.capacity",
			desc: &finfocusv1.ResourceDescriptor{
				Id:           "vmss-native",
				Provider:     "azure-native",
				ResourceType: "azure-native:compute:VirtualMachineScaleSet",
				Region:       "eastus",
				Sku:          "Standard_D4s_v4",
				Tags:         map[string]string{"sku.capacity": "3"},
			},
			wantSource:     "Standard_D4s_v4",
			wantTarget:     "Standard_D4as_v5",
			wantCurrentHr:  0.192,
			wantTargetHr:   0.172,
			wantCount:      3,
			wantReason:     finfocusv1.RecommendationReason_RECOMMENDATION_REASON_UNSPECIFIED,
			wantRetirement: false,
			noReasoningSub: []string{"data disks", "network interfaces", "temp disk", "CPU-heavy"},
		},
		{
			name: "legacy VM token",
			desc: &finfocusv1.ResourceDescriptor{
				Id:           "vm-legacy",
				Provider:     "azure",
				ResourceType: "azure:compute/virtualMachine:VirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_D2_v2",
			},
			wantSource:     "Standard_D2_v2",
			wantTarget:     "Standard_D2ads_v5",
			wantCurrentHr:  0.146,
			wantTargetHr:   0.103,
			wantCount:      1,
			wantReason:     finfocusv1.RecommendationReason_RECOMMENDATION_REASON_OBSOLETE_GENERATION,
			wantRetirement: true,
			wantReasoningSub: []string{
				"the maximum number of data disks drops from 8 to 4",
				"100 GiB to 75 GiB",
				"CPU performance per vCPU may differ, so test CPU-heavy work before resizing",
			},
			noReasoningSub: []string{"network interfaces"},
		},
		{
			name: "azurerm-resolved token",
			desc: &finfocusv1.ResourceDescriptor{
				Id:           "vm-tf",
				Provider:     "azure",
				ResourceType: resolvedLinuxType,
				Region:       "eastus",
				Sku:          "Standard_D4s_v4",
			},
			wantSource:     "Standard_D4s_v4",
			wantTarget:     "Standard_D4as_v5",
			wantCurrentHr:  0.192,
			wantTargetHr:   0.172,
			wantCount:      1,
			wantReason:     finfocusv1.RecommendationReason_RECOMMENDATION_REASON_UNSPECIFIED,
			wantRetirement: false,
		},
		{
			name: "attributes-only native VM input",
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "azure-native:compute:VirtualMachine",
				Attributes:   attrsOnly,
			},
			wantSource:     "Standard_D4s_v4",
			wantTarget:     "Standard_D4as_v5",
			wantCurrentHr:  0.192,
			wantTargetHr:   0.172,
			wantCount:      1,
			wantReason:     finfocusv1.RecommendationReason_RECOMMENDATION_REASON_UNSPECIFIED,
			wantRetirement: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			resp, callErr := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
				TargetResources: []*finfocusv1.ResourceDescriptor{tc.desc},
			})
			if callErr != nil {
				t.Fatalf("GetRecommendations() error = %v", callErr)
			}
			assertValidRecommendations(t, resp)

			wantRecs := 1
			if tc.wantRetirement {
				wantRecs = 2
			}
			if len(resp.GetRecommendations()) != wantRecs {
				t.Fatalf("got %d recs, want %d", len(resp.GetRecommendations()), wantRecs)
			}

			// The warning comes first, the upgrade last.
			upgrade := resp.GetRecommendations()[wantRecs-1]
			if upgrade.GetModify().GetModificationType() != modTypeGenerationUpgrade {
				t.Fatalf("last rec modification_type = %q, want %q",
					upgrade.GetModify().GetModificationType(), modTypeGenerationUpgrade)
			}
			if upgrade.GetCategory() != finfocusv1.RecommendationCategory_RECOMMENDATION_CATEGORY_COST {
				t.Fatalf("category = %v, want COST", upgrade.GetCategory())
			}
			if upgrade.GetActionType() != finfocusv1.RecommendationActionType_RECOMMENDATION_ACTION_TYPE_MODIFY {
				t.Fatalf("action = %v, want MODIFY", upgrade.GetActionType())
			}
			if upgrade.GetModify().GetCurrentConfig()[configKeyVMSize] != tc.wantSource ||
				upgrade.GetModify().GetRecommendedConfig()[configKeyVMSize] != tc.wantTarget {
				t.Fatalf("modify config = %v -> %v, want %s -> %s",
					upgrade.GetModify().GetCurrentConfig(),
					upgrade.GetModify().GetRecommendedConfig(),
					tc.wantSource, tc.wantTarget)
			}
			if upgrade.GetResource().GetProvider() != providerAzure {
				t.Fatalf("resource.provider = %q, want azure", upgrade.GetResource().GetProvider())
			}
			if upgrade.GetPriority() != finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_MEDIUM {
				t.Fatalf("priority = %v, want MEDIUM", upgrade.GetPriority())
			}
			if upgrade.GetConfidenceScore() != recommendationConfidenceUpgrade {
				t.Fatalf("confidence = %v, want %v", upgrade.GetConfidenceScore(), recommendationConfidenceUpgrade)
			}
			if upgrade.GetPrimaryReason() != tc.wantReason {
				t.Fatalf("primary_reason = %v, want %v", upgrade.GetPrimaryReason(), tc.wantReason)
			}

			wantCur := tc.wantCurrentHr * pluginsdk.HoursPerMonth * float64(tc.wantCount)
			wantProj := tc.wantTargetHr * pluginsdk.HoursPerMonth * float64(tc.wantCount)
			wantSav := wantCur - wantProj
			wantPct := ((tc.wantCurrentHr - tc.wantTargetHr) / tc.wantCurrentHr) * 100
			impact := upgrade.GetImpact()
			if math.Abs(impact.GetCurrentCost()-wantCur) > 1e-9 ||
				math.Abs(impact.GetProjectedCost()-wantProj) > 1e-9 ||
				math.Abs(impact.GetEstimatedSavings()-wantSav) > 1e-9 ||
				math.Abs(impact.GetSavingsPercentage()-wantPct) > 1e-9 {
				t.Fatalf("impact = %+v, want cur=%v proj=%v sav=%v pct=%v",
					impact, wantCur, wantProj, wantSav, wantPct)
			}

			joined := strings.Join(upgrade.GetReasoning(), "\n")
			for _, sub := range tc.wantReasoningSub {
				if !strings.Contains(joined, sub) {
					t.Errorf("reasoning missing %q:\n%s", sub, joined)
				}
			}
			for _, sub := range tc.noReasoningSub {
				if strings.Contains(strings.ToLower(joined), strings.ToLower(sub)) {
					t.Errorf("reasoning unexpectedly contains %q:\n%s", sub, joined)
				}
			}

			if tc.wantRetirement {
				ret := resp.GetRecommendations()[0]
				if ret.GetModify().GetModificationType() != modTypeSeriesRetirement {
					t.Fatalf("first rec modification_type = %q, want %q",
						ret.GetModify().GetModificationType(), modTypeSeriesRetirement)
				}
				if ret.GetId() == upgrade.GetId() {
					t.Fatalf("A and B share id %q", ret.GetId())
				}
			}
		})
	}
}

func TestGetRecommendations_E4sV3MoreExpensive_OmitsUpgradeKeepsRetirement(t *testing.T) {
	t.Parallel()

	clock := fixedRecClock(time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC))
	calc, _ := newRecTestCalc(t, realEastUSVMPrices(), clock)

	resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		TargetResources: []*finfocusv1.ResourceDescriptor{{
			Id:           "vm-e4sv3",
			Provider:     "azure",
			ResourceType: "compute/VirtualMachine",
			Region:       "eastus",
			Sku:          "Standard_E4s_v3",
		}},
	})
	if err != nil {
		t.Fatalf("GetRecommendations() error = %v", err)
	}
	assertValidRecommendations(t, resp)
	if len(resp.GetRecommendations()) != 1 {
		t.Fatalf("got %d recs, want 1 (retirement only)", len(resp.GetRecommendations()))
	}
	rec := resp.GetRecommendations()[0]
	if rec.GetModify().GetModificationType() != modTypeSeriesRetirement {
		t.Fatalf("modification_type = %q, want %q", rec.GetModify().GetModificationType(), modTypeSeriesRetirement)
	}
	if rec.GetModify().GetCurrentConfig()[configKeyVMSeries] != "Esv3" {
		t.Fatalf("vm_series = %q, want Esv3", rec.GetModify().GetCurrentConfig()[configKeyVMSeries])
	}
}

func TestGetRecommendations_SavingsThresholdBoundary_RequiresAtLeastThreePercent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		currentHr float64
		targetHr  float64
		wantRec   bool
	}{
		{name: "exact 3 percent", currentHr: 100, targetHr: 97, wantRec: true},
		{name: "exact 3 percent with decimal prices", currentHr: 0.12, targetHr: 0.1164, wantRec: true},
		{name: "just below 3 percent", currentHr: 1.00, targetHr: 0.9701, wantRec: false},
		{name: "equal price", currentHr: 0.20, targetHr: 0.20, wantRec: false},
		{name: "higher target price", currentHr: 0.20, targetHr: 0.25, wantRec: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rows := map[string][]azureclient.PriceItem{
				"standard_d4s_v4": {
					vmRow("Standard_D4s_v4", "Virtual Machines Dsv4 Series", "D4s v4", tc.currentHr),
				},
				"standard_d4as_v5": {
					vmRow("Standard_D4as_v5", "Virtual Machines Dasv5 Series", "D4as v5", tc.targetHr),
				},
			}
			calc, _ := newRecTestCalc(t, rows, nil)
			resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
				TargetResources: []*finfocusv1.ResourceDescriptor{{
					Provider:     "azure",
					ResourceType: "compute/VirtualMachine",
					Region:       "eastus",
					Sku:          "Standard_D4s_v4",
				}},
			})
			if err != nil {
				t.Fatalf("GetRecommendations() error = %v", err)
			}
			assertValidRecommendations(t, resp)
			got := len(resp.GetRecommendations()) > 0
			if got != tc.wantRec {
				t.Fatalf("recommended = %v, want %v (cur=%v target=%v)", got, tc.wantRec, tc.currentHr, tc.targetHr)
			}
		})
	}
}

func TestGetRecommendations_NoUpgradeGuardsAndRequestCount_SkipsCleanly(t *testing.T) {
	t.Parallel()

	clock := fixedRecClock(time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC))

	t.Run("spot VM skips A without HTTP and keeps B", func(t *testing.T) {
		t.Parallel()
		calc, reqs := newRecTestCalc(t, realEastUSVMPrices(), clock)
		resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			TargetResources: []*finfocusv1.ResourceDescriptor{{
				Provider:     "azure",
				ResourceType: "compute/VirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_DS3_v2",
				Tags:         map[string]string{"priority": "Spot"},
			}},
		})
		if err != nil {
			t.Fatalf("GetRecommendations() error = %v", err)
		}
		assertValidRecommendations(t, resp)
		if reqs.Load() != 0 {
			t.Fatalf("HTTP requests = %d, want 0 for Spot VM", reqs.Load())
		}
		if len(resp.GetRecommendations()) != 1 ||
			resp.GetRecommendations()[0].GetModify().GetModificationType() != modTypeSeriesRetirement {
			t.Fatalf("recs = %v, want retirement only", resp.GetRecommendations())
		}
	})

	t.Run("non-table size makes zero HTTP requests", func(t *testing.T) {
		t.Parallel()
		calc, reqs := newRecTestCalc(t, realEastUSVMPrices(), clock)
		resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			TargetResources: []*finfocusv1.ResourceDescriptor{
				{Provider: "azure", ResourceType: "compute/VirtualMachine", Region: "eastus", Sku: "Standard_D2s_v5"},
				{Provider: "azure", ResourceType: "compute/VirtualMachine", Region: "eastus", Sku: "Standard_B2s"},
			},
		})
		if err != nil {
			t.Fatalf("GetRecommendations() error = %v", err)
		}
		assertValidRecommendations(t, resp)
		if reqs.Load() != 0 {
			t.Fatalf("HTTP requests = %d, want 0", reqs.Load())
		}
		if len(resp.GetRecommendations()) != 1 {
			t.Fatalf("got %d recs, want 1 (B2s retirement)", len(resp.GetRecommendations()))
		}
	})

	t.Run("upgrade queries only source and target without advisories", func(t *testing.T) {
		t.Parallel()
		calc, reqs := newRecTestCalc(t, realEastUSVMPrices(), clock)
		req := &finfocusv1.GetRecommendationsRequest{
			TargetResources: []*finfocusv1.ResourceDescriptor{{
				Provider:     "azure",
				ResourceType: "compute/VirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_D4s_v4",
			}},
		}
		resp, err := calc.GetRecommendations(context.Background(), req)
		if err != nil {
			t.Fatalf("GetRecommendations() error = %v", err)
		}
		assertValidRecommendations(t, resp)
		if reqs.Load() != 2 {
			t.Fatalf("HTTP requests = %d, want exactly 2 (source + target, no advisories)", reqs.Load())
		}
		// Second call hits cache: 0 additional requests.
		if _, err = calc.GetRecommendations(context.Background(), req); err != nil {
			t.Fatalf("second GetRecommendations() error = %v", err)
		}
		if reqs.Load() != 2 {
			t.Fatalf("HTTP requests after cache hit = %d, want 2", reqs.Load())
		}
	})

	t.Run("missing price drops A quietly and keeps B", func(t *testing.T) {
		t.Parallel()
		rows := map[string][]azureclient.PriceItem{
			"standard_ds3_v2": realEastUSVMPrices()["standard_ds3_v2"],
			// Standard_D4ads_v5 omitted.
		}
		calc, _ := newRecTestCalc(t, rows, clock)
		resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			TargetResources: []*finfocusv1.ResourceDescriptor{{
				Provider:     "azure",
				ResourceType: "compute/VirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_DS3_v2",
			}},
		})
		if err != nil {
			t.Fatalf("GetRecommendations() error = %v", err)
		}
		assertValidRecommendations(t, resp)
		if len(resp.GetRecommendations()) != 1 ||
			resp.GetRecommendations()[0].GetModify().GetModificationType() != modTypeSeriesRetirement {
			t.Fatalf("want retirement only, got %v", resp.GetRecommendations())
		}
	})

	t.Run("nil client skips A and keeps B", func(t *testing.T) {
		t.Parallel()
		resp, err := NewCalculator(zerolog.Nop()).GetRecommendations(
			context.Background(),
			&finfocusv1.GetRecommendationsRequest{TargetResources: []*finfocusv1.ResourceDescriptor{{
				Id: "vm", Provider: "azure", ResourceType: "compute/VirtualMachine",
				Region: "eastus", Sku: "Standard_DS3_v2",
			}}},
		)
		if err != nil {
			t.Fatalf("GetRecommendations() error = %v", err)
		}
		if got := resp.GetRecommendations(); len(got) != 1 ||
			got[0].GetModify().GetModificationType() != modTypeSeriesRetirement {
			t.Fatalf("got %v, want one retirement warning", got)
		}
	})

	t.Run("missing region, count zero, and invalid priority skip A and keep B", func(t *testing.T) {
		t.Parallel()
		calc, requests := newRecTestCalc(t, realEastUSVMPrices(), clock)
		resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			TargetResources: []*finfocusv1.ResourceDescriptor{
				{
					Id:           "no-region",
					Provider:     "azure",
					ResourceType: "compute/VirtualMachine",
					Sku:          "Standard_DS3_v2",
				},
				{
					Id:           "count-zero",
					Provider:     "azure",
					ResourceType: "compute/VirtualMachine",
					Region:       "eastus",
					Sku:          "Standard_DS3_v2",
					Tags:         map[string]string{"instances": "0"},
				},
				{
					Id:           "bad-priority",
					Provider:     "azure",
					ResourceType: "compute/VirtualMachine",
					Region:       "eastus",
					Sku:          "Standard_DS3_v2",
					Tags:         map[string]string{"priority": "Low"},
				},
			},
		})
		if err != nil {
			t.Fatalf("GetRecommendations() error = %v", err)
		}
		assertValidRecommendations(t, resp)
		if len(resp.GetRecommendations()) != 3 {
			t.Fatalf("got %d recs, want 3 retirement warnings", len(resp.GetRecommendations()))
		}
		if got := requests.Load(); got != 0 {
			t.Fatalf("price requests = %d, want 0", got)
		}
		for _, rec := range resp.GetRecommendations() {
			if rec.GetModify().GetModificationType() != modTypeSeriesRetirement {
				t.Fatalf("got %q, want series_retirement", rec.GetModify().GetModificationType())
			}
		}
	})
}

func TestGetRecommendations_APIErrorAndCancellation_HandlesErrorsCorrectly(t *testing.T) {
	t.Parallel()

	clock := fixedRecClock(time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC))

	t.Run("API 500 drops A and keeps B", func(t *testing.T) {
		t.Parallel()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "boom", http.StatusInternalServerError)
		}))
		t.Cleanup(server.Close)

		cached := newCalculatorTestCachedClient(t, server.URL)
		t.Cleanup(func() { cached.Close() })
		calc := NewCalculator(zerolog.Nop(), cached)
		calc.now = clock

		resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			TargetResources: []*finfocusv1.ResourceDescriptor{{
				Id:           "vm-api-err",
				Provider:     "azure",
				ResourceType: "compute/VirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_DS3_v2",
			}},
		})
		if err != nil {
			t.Fatalf("GetRecommendations() error = %v", err)
		}
		assertValidRecommendations(t, resp)
		if len(resp.GetRecommendations()) != 1 ||
			resp.GetRecommendations()[0].GetModify().GetModificationType() != modTypeSeriesRetirement {
			t.Fatalf("want retirement only on API failure, got %v", resp.GetRecommendations())
		}
	})

	t.Run("canceled context returns Canceled instead of partial list", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithCancel(context.Background())
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			cancel()
			http.Error(w, "canceled", http.StatusServiceUnavailable)
		}))
		t.Cleanup(server.Close)

		cached := newCalculatorTestCachedClient(t, server.URL)
		t.Cleanup(func() { cached.Close() })
		calc := NewCalculator(zerolog.Nop(), cached)
		calc.now = clock

		_, err := calc.GetRecommendations(ctx, &finfocusv1.GetRecommendationsRequest{
			TargetResources: []*finfocusv1.ResourceDescriptor{{
				Id:           "vm-cancel",
				Provider:     "azure",
				ResourceType: "compute/VirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_DS3_v2",
			}},
		})
		if status.Code(err) != codes.Canceled {
			t.Fatalf("code = %v (%v), want Canceled", status.Code(err), err)
		}
	})

	t.Run("expired deadline returns DeadlineExceeded", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer cancel()

		calc := NewCalculator(zerolog.Nop())
		_, err := calc.GetRecommendations(ctx, &finfocusv1.GetRecommendationsRequest{
			TargetResources: []*finfocusv1.ResourceDescriptor{{
				Provider:     "azure",
				ResourceType: "compute/VirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_DS3_v2",
			}},
		})
		if status.Code(err) != codes.DeadlineExceeded {
			t.Fatalf("code = %v (%v), want DeadlineExceeded", status.Code(err), err)
		}
	})
}

func TestGetRecommendations_RetirementPriorityAndUTC_FollowsBoundaries(t *testing.T) {
	t.Parallel()

	// Dsv3 retires on 2029-11-15 00:00:00 UTC.
	retireDate := time.Date(2029, time.November, 15, 0, 0, 0, 0, time.UTC)
	minus5 := time.FixedZone("UTC-5", -5*3600)
	plus5 := time.FixedZone("UTC+5", 5*3600)

	tests := []struct {
		name         string
		now          time.Time
		wantPriority finfocusv1.RecommendationPriority
		wantRetired  bool
		wantDescSub  string
		wantNoFuture bool
	}{
		{
			name:         "731 days before is LOW",
			now:          retireDate.Add(-731 * 24 * time.Hour),
			wantPriority: finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_LOW,
			wantDescSub:  "Azure retires the Dsv3 series on 2029-11-15; plan a move to a newer series",
		},
		{
			name:         "730 days before is MEDIUM",
			now:          retireDate.Add(-730 * 24 * time.Hour),
			wantPriority: finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_MEDIUM,
			wantDescSub:  "Azure retires the Dsv3 series on 2029-11-15; plan a move to a newer series",
		},
		{
			name:         "366 days before is MEDIUM",
			now:          retireDate.Add(-366 * 24 * time.Hour),
			wantPriority: finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_MEDIUM,
			wantDescSub:  "Azure retires the Dsv3 series on 2029-11-15; plan a move to a newer series",
		},
		{
			name:         "365 days before is HIGH",
			now:          retireDate.Add(-365 * 24 * time.Hour),
			wantPriority: finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_HIGH,
			wantDescSub:  "Azure retires the Dsv3 series on 2029-11-15; plan a move to a newer series",
		},
		{
			name:         "day before is HIGH",
			now:          retireDate.Add(-24 * time.Hour),
			wantPriority: finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_HIGH,
			wantDescSub:  "Azure retires the Dsv3 series on 2029-11-15; plan a move to a newer series",
		},
		{
			name:         "retirement day 00:00 UTC is CRITICAL",
			now:          retireDate,
			wantPriority: finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_CRITICAL,
			wantRetired:  true,
			wantDescSub:  "Azure retired the Dsv3 series on 2029-11-15; move to a supported series",
			wantNoFuture: true,
		},
		{
			name:         "non-UTC clock past UTC midnight is CRITICAL",
			now:          time.Date(2029, time.November, 14, 20, 0, 0, 0, minus5), // 2029-11-15 01:00 UTC.
			wantPriority: finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_CRITICAL,
			wantRetired:  true,
			wantDescSub:  "Azure retired the Dsv3 series on 2029-11-15; move to a supported series",
			wantNoFuture: true,
		},
		{
			name:         "non-UTC clock before UTC midnight is HIGH",
			now:          time.Date(2029, time.November, 15, 1, 0, 0, 0, plus5), // 2029-11-14 20:00 UTC.
			wantPriority: finfocusv1.RecommendationPriority_RECOMMENDATION_PRIORITY_HIGH,
			wantDescSub:  "Azure retires the Dsv3 series on 2029-11-15; plan a move to a newer series",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			calc := NewCalculator(zerolog.Nop())
			calc.now = fixedRecClock(tc.now)
			resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
				TargetResources: []*finfocusv1.ResourceDescriptor{{
					Id:           "vm-dsv3",
					Provider:     "azure",
					ResourceType: "compute/VirtualMachine",
					Region:       "eastus",
					Sku:          "Standard_D2s_v3",
				}},
			})
			if err != nil {
				t.Fatalf("GetRecommendations() error = %v", err)
			}
			assertValidRecommendations(t, resp)
			if len(resp.GetRecommendations()) != 1 {
				t.Fatalf("got %d recs, want 1", len(resp.GetRecommendations()))
			}
			rec := resp.GetRecommendations()[0]
			if rec.GetPriority() != tc.wantPriority {
				t.Fatalf("priority = %v, want %v", rec.GetPriority(), tc.wantPriority)
			}
			if rec.GetCategory() != finfocusv1.RecommendationCategory_RECOMMENDATION_CATEGORY_RELIABILITY {
				t.Fatalf("category = %v, want RELIABILITY", rec.GetCategory())
			}
			if rec.GetActionType() != finfocusv1.RecommendationActionType_RECOMMENDATION_ACTION_TYPE_MIGRATE {
				t.Fatalf("action = %v, want MIGRATE", rec.GetActionType())
			}
			if rec.GetConfidenceScore() != recommendationConfidenceRetirement {
				t.Fatalf("confidence = %v, want %v", rec.GetConfidenceScore(), recommendationConfidenceRetirement)
			}
			if rec.GetPrimaryReason() != finfocusv1.RecommendationReason_RECOMMENDATION_REASON_OBSOLETE_GENERATION {
				t.Fatalf("primary_reason = %v, want OBSOLETE_GENERATION", rec.GetPrimaryReason())
			}
			if rec.GetDescription() != tc.wantDescSub {
				t.Fatalf("description = %q, want %q", rec.GetDescription(), tc.wantDescSub)
			}
			if rec.GetImpact().GetEstimatedSavings() != 0 ||
				rec.GetImpact().GetCurrentCost() != 0 ||
				rec.GetImpact().GetProjectedCost() != 0 {
				t.Fatalf("impact costs must be zero: %+v", rec.GetImpact())
			}
			if rec.GetModify().GetRecommendedConfig()[configKeyVMSeries] != vmReplacementsDv3 {
				t.Fatalf("recommended vm_series = %q, want %q",
					rec.GetModify().GetRecommendedConfig()[configKeyVMSeries], vmReplacementsDv3)
			}
			joined := strings.Join(rec.GetReasoning(), "\n")
			for _, want := range []string{
				"New subscriptions can't deploy this series, and Azure doesn't approve more quota for it",
				vmRetirementsSourceURL,
				vmRetirementsReadDate,
				"This warning claims no saving",
			} {
				if !strings.Contains(joined, want) {
					t.Errorf("reasoning missing %q:\n%s", want, joined)
				}
			}
			if tc.wantNoFuture && strings.Contains(joined, "will be deallocated") {
				t.Errorf("retired reasoning uses future tense:\n%s", joined)
			}
		})
	}

	// Non-restricted series with no replacement list omits vm_series and points to retirement page.
	t.Run("already retired NVv3 omits vm_series and restriction text", func(t *testing.T) {
		t.Parallel()
		calc := NewCalculator(zerolog.Nop())
		calc.now = fixedRecClock(time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC))
		resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			TargetResources: []*finfocusv1.ResourceDescriptor{{
				Provider:     "azure",
				ResourceType: "compute/VirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_NV12s_v3",
			}},
		})
		if err != nil {
			t.Fatalf("GetRecommendations() error = %v", err)
		}
		assertValidRecommendations(t, resp)
		rec := resp.GetRecommendations()[0]
		if rec.GetDescription() != "Azure retired the NVv3 series on 2026-09-30; move to a supported series" {
			t.Fatalf("description = %q", rec.GetDescription())
		}
		if _, hasSeries := rec.GetModify().GetRecommendedConfig()[configKeyVMSeries]; hasSeries {
			t.Fatalf("unexpected recommended vm_series: %v", rec.GetModify().GetRecommendedConfig())
		}
		joined := strings.Join(rec.GetReasoning(), "\n")
		if strings.Contains(joined, "New subscriptions") {
			t.Fatalf("NVv3 should not carry restriction note:\n%s", joined)
		}
		if !strings.Contains(joined, "See Microsoft's retirement page") {
			t.Fatalf("NVv3 missing retirement page pointer:\n%s", joined)
		}
	})
}

func TestGetRecommendations_RPCContract_ValidatesFiltersPagingDedupAndPeriods(t *testing.T) {
	t.Parallel()

	clock := fixedRecClock(time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC))

	t.Run("nil request and >100 targets return InvalidArgument without HTTP", func(t *testing.T) {
		t.Parallel()
		calc, reqs := newRecTestCalc(t, realEastUSVMPrices(), clock)

		if _, err := calc.GetRecommendations(context.Background(), nil); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("nil req code = %v, want InvalidArgument", status.Code(err))
		}
		tooMany := make([]*finfocusv1.ResourceDescriptor, 101)
		for i := range tooMany {
			tooMany[i] = &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "compute/VirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_D4s_v4",
			}
		}
		_, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			TargetResources: tooMany,
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("101 targets code = %v, want InvalidArgument", status.Code(err))
		}
		if reqs.Load() != 0 {
			t.Fatalf("HTTP requests = %d, want 0", reqs.Load())
		}
		if _, err = calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			TargetResources: tooMany[:100],
		}); err != nil {
			t.Fatalf("100 targets error = %v, want nil", err)
		}
	})

	t.Run("malformed page token fails before any price request", func(t *testing.T) {
		t.Parallel()
		calc, reqs := newRecTestCalc(t, realEastUSVMPrices(), clock)
		_, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			PageToken: "not a token",
			TargetResources: []*finfocusv1.ResourceDescriptor{{
				Id: "vm", Provider: "azure", ResourceType: "compute/VirtualMachine",
				Region: "eastus", Sku: "Standard_D4s_v4",
			}},
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("code = %v, want InvalidArgument", status.Code(err))
		}
		if got := reqs.Load(); got != 0 {
			t.Fatalf("price requests = %d, want 0", got)
		}
	})

	t.Run("empty target_resources returns empty list and valid summary", func(t *testing.T) {
		t.Parallel()
		calc, reqs := newRecTestCalc(t, realEastUSVMPrices(), clock)
		resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{})
		if err != nil {
			t.Fatalf("GetRecommendations() error = %v", err)
		}
		assertValidRecommendations(t, resp)
		if len(resp.GetRecommendations()) != 0 {
			t.Fatalf("got %d recs, want 0", len(resp.GetRecommendations()))
		}
		if resp.GetSummary().GetProjectionPeriod() != projectionPeriodMonthly {
			t.Fatalf("projection_period = %q, want monthly", resp.GetSummary().GetProjectionPeriod())
		}
		if reqs.Load() != 0 {
			t.Fatalf("HTTP requests = %d, want 0", reqs.Load())
		}
	})

	t.Run("projection periods scale costs and reject invalid period", func(t *testing.T) {
		t.Parallel()
		calc, _ := newRecTestCalc(t, realEastUSVMPrices(), clock)
		target := []*finfocusv1.ResourceDescriptor{{
			Id:           "vm-period",
			Provider:     "azure",
			ResourceType: "compute/VirtualMachine",
			Region:       "eastus",
			Sku:          "Standard_D4s_v4",
		}}
		for _, tc := range []struct {
			input      string
			wantPeriod string
			wantHours  float64
		}{
			{"", projectionPeriodMonthly, pluginsdk.HoursPerMonth},
			{projectionPeriodMonthly, projectionPeriodMonthly, pluginsdk.HoursPerMonth},
			{projectionPeriodDaily, projectionPeriodDaily, hoursPerDay},
			{projectionPeriodAnnual, projectionPeriodAnnual, estimation.HoursPerYear},
		} {
			resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
				ProjectionPeriod: tc.input,
				TargetResources:  target,
			})
			if err != nil {
				t.Fatalf("period %q error = %v", tc.input, err)
			}
			assertValidRecommendations(t, resp)
			rec := resp.GetRecommendations()[0]
			if rec.GetImpact().GetProjectionPeriod() != tc.wantPeriod ||
				resp.GetSummary().GetProjectionPeriod() != tc.wantPeriod {
				t.Fatalf("period = %q / %q, want %q",
					rec.GetImpact().GetProjectionPeriod(), resp.GetSummary().GetProjectionPeriod(), tc.wantPeriod)
			}
			wantSav := (0.192 - 0.172) * tc.wantHours
			if math.Abs(rec.GetImpact().GetEstimatedSavings()-wantSav) > 1e-9 {
				t.Fatalf("period %q savings = %v, want %v", tc.input, rec.GetImpact().GetEstimatedSavings(), wantSav)
			}
		}

		_, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			ProjectionPeriod: "weekly",
			TargetResources:  target,
		})
		if status.Code(err) != codes.InvalidArgument {
			t.Fatalf("weekly code = %v, want InvalidArgument", status.Code(err))
		}
	})

	t.Run("skips nil, over-limit, foreign provider, and non-VM targets in batch", func(t *testing.T) {
		t.Parallel()
		calc, _ := newRecTestCalc(t, realEastUSVMPrices(), clock)
		oversized, err := structpb.NewStruct(map[string]any{
			"blob": strings.Repeat("x", pluginsdk.MaxAttributesBytes+100),
		})
		if err != nil {
			t.Fatalf("structpb.NewStruct: %v", err)
		}
		resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			TargetResources: []*finfocusv1.ResourceDescriptor{
				nil,
				{
					Provider:     "azure",
					ResourceType: "compute/VirtualMachine",
					Region:       "eastus",
					Sku:          "Standard_D4s_v4",
					Attributes:   oversized,
				},
				{Provider: "aws", ResourceType: "aws:ec2/instance:Instance", Region: "us-east-1", Sku: "m5.large"},
				{Provider: "azure", ResourceType: "storage/ManagedDisk", Region: "eastus", Sku: "Premium_LRS"},
				{
					Id:           "vm-valid",
					Provider:     "azure",
					ResourceType: "compute/VirtualMachine",
					Region:       "eastus",
					Sku:          "Standard_D4s_v4",
				},
			},
		})
		if err != nil {
			t.Fatalf("GetRecommendations() error = %v", err)
		}
		assertValidRecommendations(t, resp)
		if len(resp.GetRecommendations()) != 1 || resp.GetRecommendations()[0].GetResource().GetId() != "vm-valid" {
			t.Fatalf("got %v, want only vm-valid", resp.GetRecommendations())
		}
	})

	t.Run("ID stability, deduplication, excluded IDs, filter, sort, and pagination", func(t *testing.T) {
		t.Parallel()
		testRecStabilityDedupAndExclusion(t, clock)
		testRecFilterSortPaginationAndFallbackID(t, clock)
	})
}

func testRecStabilityDedupAndExclusion(t *testing.T, clock func() time.Time) {
	t.Helper()

	calc1, _ := newRecTestCalc(t, realEastUSVMPrices(), clock)
	altPrices := realEastUSVMPrices()
	altPrices["standard_ds3_v2"][0].RetailPrice = 0.500
	calc2, _ := newRecTestCalc(t, altPrices, fixedRecClock(time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)))

	targetDS3 := &finfocusv1.ResourceDescriptor{
		Id:           "vm-ds3",
		Provider:     "azure",
		ResourceType: "compute/VirtualMachine",
		Region:       "eastus",
		Sku:          "Standard_DS3_v2",
	}
	r1, err := calc1.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		ProjectionPeriod: projectionPeriodMonthly,
		TargetResources:  []*finfocusv1.ResourceDescriptor{targetDS3, targetDS3},
	})
	if err != nil {
		t.Fatalf("calc1 error = %v", err)
	}
	r2, err := calc2.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		ProjectionPeriod: projectionPeriodAnnual,
		TargetResources:  []*finfocusv1.ResourceDescriptor{targetDS3},
	})
	if err != nil {
		t.Fatalf("calc2 error = %v", err)
	}
	if len(r1.GetRecommendations()) != 2 || len(r2.GetRecommendations()) != 2 {
		t.Fatalf("dedup failed: len(r1)=%d len(r2)=%d, want 2 each",
			len(r1.GetRecommendations()), len(r2.GetRecommendations()))
	}
	for i := range 2 {
		id1 := r1.GetRecommendations()[i].GetId()
		id2 := r2.GetRecommendations()[i].GetId()
		if id1 != id2 {
			t.Fatalf("id[%d] unstable: %q vs %q", i, id1, id2)
		}
		if !strings.HasPrefix(id1, "azure-public-") || len(id1) != len("azure-public-")+32 {
			t.Fatalf("unexpected id format: %q", id1)
		}
	}

	upgradeID := recByModType(r1.GetRecommendations(), modTypeGenerationUpgrade).GetId()
	excludedResp, err := calc1.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		ExcludedRecommendationIds: []string{upgradeID},
		IncludeDismissed:          true,
		TargetResources:           []*finfocusv1.ResourceDescriptor{targetDS3},
	})
	if err != nil {
		t.Fatalf("excluded error = %v", err)
	}
	if len(excludedResp.GetRecommendations()) != 1 ||
		excludedResp.GetRecommendations()[0].GetId() == upgradeID {
		t.Fatalf("excluded ID was not omitted: %v", excludedResp.GetRecommendations())
	}
}

func testRecFilterSortPaginationAndFallbackID(t *testing.T, clock func() time.Time) {
	t.Helper()

	calc, _ := newRecTestCalc(t, realEastUSVMPrices(), clock)
	multiTargets := []*finfocusv1.ResourceDescriptor{
		{
			Id:           "vm-ds3",
			Provider:     "azure",
			ResourceType: "compute/VirtualMachine",
			Region:       "eastus",
			Sku:          "Standard_DS3_v2",
		},
		{
			Id:           "vm-d4v4",
			Provider:     "azure",
			ResourceType: "compute/VirtualMachine",
			Region:       "eastus",
			Sku:          "Standard_D4s_v4",
		},
	}

	filteredResp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		TargetResources: multiTargets,
		Filter: &finfocusv1.RecommendationFilter{
			Category:            finfocusv1.RecommendationCategory_RECOMMENDATION_CATEGORY_COST,
			MinEstimatedSavings: 20,
			MaxAgeDays:          7,
		},
	})
	if err != nil {
		t.Fatalf("filtered error = %v", err)
	}
	assertValidRecommendations(t, filteredResp)
	if len(filteredResp.GetRecommendations()) != 1 ||
		filteredResp.GetRecommendations()[0].GetResource().GetId() != "vm-ds3" {
		t.Fatalf("filter returned %v, want only vm-ds3 COST > $20", filteredResp.GetRecommendations())
	}

	if _, err = calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		Filter: &finfocusv1.RecommendationFilter{MinEstimatedSavings: -1},
	}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("invalid filter code = %v, want InvalidArgument", status.Code(err))
	}

	page1, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		TargetResources: multiTargets,
		PageSize:        2,
	})
	if err != nil {
		t.Fatalf("page1 error = %v", err)
	}
	assertValidRecommendations(t, page1)
	if len(page1.GetRecommendations()) != 2 || page1.GetNextPageToken() == "" ||
		page1.GetSummary().GetTotalRecommendations() != 2 {
		t.Fatalf("unexpected page1: len=%d token=%q total=%d",
			len(page1.GetRecommendations()), page1.GetNextPageToken(), page1.GetSummary().GetTotalRecommendations())
	}

	page2, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		TargetResources: multiTargets,
		PageSize:        2,
		PageToken:       page1.GetNextPageToken(),
	})
	if err != nil {
		t.Fatalf("page2 error = %v", err)
	}
	assertValidRecommendations(t, page2)
	if len(page2.GetRecommendations()) != 1 || page2.GetNextPageToken() != "" ||
		page2.GetSummary().GetTotalRecommendations() != 1 {
		t.Fatalf("unexpected page2: len=%d token=%q total=%d",
			len(page2.GetRecommendations()), page2.GetNextPageToken(), page2.GetSummary().GetTotalRecommendations())
	}

	if _, err = calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		TargetResources: multiTargets,
		PageToken:       "not-valid-base64!!!",
	}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("bad page_token code = %v, want InvalidArgument", status.Code(err))
	}

	sortedResp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		TargetResources: multiTargets,
		Filter: &finfocusv1.RecommendationFilter{
			SortBy:    finfocusv1.RecommendationSortBy_RECOMMENDATION_SORT_BY_ESTIMATED_SAVINGS,
			SortOrder: finfocusv1.SortOrder_SORT_ORDER_ASC,
		},
	})
	if err != nil {
		t.Fatalf("sorted error = %v", err)
	}
	assertValidRecommendations(t, sortedResp)
	gotRecs := sortedResp.GetRecommendations()
	if len(gotRecs) != 3 ||
		gotRecs[0].GetImpact().GetEstimatedSavings() > gotRecs[1].GetImpact().GetEstimatedSavings() ||
		gotRecs[1].GetImpact().GetEstimatedSavings() > gotRecs[2].GetImpact().GetEstimatedSavings() {
		t.Fatalf("ascending sort failed: %v", gotRecs)
	}

	noIDResp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		TargetResources: []*finfocusv1.ResourceDescriptor{{
			Provider:     "azure",
			ResourceType: "compute/VirtualMachine",
			Region:       "eastus",
			Sku:          "Standard_D4s_v4",
		}},
	})
	if err != nil {
		t.Fatalf("no-id error = %v", err)
	}
	if got := noIDResp.GetRecommendations()[0].GetResource().GetId(); got !=
		"compute/VirtualMachine/eastus/Standard_D4s_v4" {
		t.Fatalf("fallback resource.id = %q, want compute/VirtualMachine/eastus/Standard_D4s_v4", got)
	}
}

func TestGetRecommendations_ServedOverGRPC_WorksDirectlyAndWithSupportPolicy(t *testing.T) {
	t.Parallel()

	clock := fixedRecClock(time.Date(2026, time.December, 25, 0, 0, 0, 0, time.UTC))

	t.Run("plain Calculator via pluginsdk.NewServer", func(t *testing.T) {
		t.Parallel()
		calc, _ := newRecTestCalc(t, realEastUSVMPrices(), clock)
		client := newDiscoveryClient(t, calc)

		resp, err := client.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			TargetResources: []*finfocusv1.ResourceDescriptor{{
				Id:           "vm-grpc",
				Provider:     "azure",
				ResourceType: "azure:compute/linuxVirtualMachine:LinuxVirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_DS3_v2",
			}},
		})
		if err != nil {
			t.Fatalf("gRPC GetRecommendations() error = %v", err)
		}
		assertValidRecommendations(t, resp)
		if len(resp.GetRecommendations()) != 2 {
			t.Fatalf("got %d recs over gRPC, want 2", len(resp.GetRecommendations()))
		}
	})

	t.Run("SupportPolicyPlugin wrapper preserves GetRecommendations and advertises capability", func(t *testing.T) {
		t.Parallel()
		calc, _ := newRecTestCalc(t, realEastUSVMPrices(), clock)
		wrapped := NewSupportPolicyPlugin(calc, finfocusv1.PolicySeverity_POLICY_SEVERITY_ADVISORY, 90, clock)
		conn := servePluginForTest(t, wrapped, SupportPolicyPluginInfo())
		client := finfocusv1.NewCostSourceServiceClient(conn)

		info, err := client.GetPluginInfo(context.Background(), &finfocusv1.GetPluginInfoRequest{})
		if err != nil {
			t.Fatalf("GetPluginInfo() error = %v", err)
		}
		if !slices.Contains(info.GetCapabilities(), finfocusv1.PluginCapability_PLUGIN_CAPABILITY_RECOMMENDATIONS) {
			t.Fatalf("SupportPolicyPlugin capabilities missing RECOMMENDATIONS: %v", info.GetCapabilities())
		}

		resp, err := client.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
			TargetResources: []*finfocusv1.ResourceDescriptor{{
				Id:           "vm-policy-grpc",
				Provider:     "azure",
				ResourceType: "compute/VirtualMachine",
				Region:       "eastus",
				Sku:          "Standard_D4s_v4",
			}},
		})
		if err != nil {
			t.Fatalf("GetRecommendations() over SupportPolicyPlugin error = %v", err)
		}
		assertValidRecommendations(t, resp)
		if len(resp.GetRecommendations()) != 1 {
			t.Fatalf("got %d recs, want 1", len(resp.GetRecommendations()))
		}
	})
}

func TestGetRecommendations_SlowOrFailingPriceAPI_KeepsEveryRetirementWarning(t *testing.T) {
	t.Parallel()

	var targets []*finfocusv1.ResourceDescriptor
	for _, size := range []string{"DS2_v2", "DS3_v2", "DS4_v2", "DS5_v2"} {
		targets = append(targets, &finfocusv1.ResourceDescriptor{
			Id: size, Provider: "azure", ResourceType: "compute/VirtualMachine",
			Region: "eastus", Sku: "Standard_" + size,
		})
	}

	tests := []struct {
		name          string
		hang          bool
		clientTimeout time.Duration
		budget        time.Duration
	}{
		{name: "API returns 503", clientTimeout: 5 * time.Second},
		{name: "one request times out", hang: true, clientTimeout: 50 * time.Millisecond},
		{name: "request budget runs out", hang: true, clientTimeout: 5 * time.Second, budget: 50 * time.Millisecond},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var requests atomic.Int32
			release := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				requests.Add(1)
				if tt.hang {
					<-release
				}
				w.WriteHeader(http.StatusServiceUnavailable)
			}))
			t.Cleanup(server.Close)
			t.Cleanup(func() { close(release) })

			cfg := azureclient.DefaultConfig()
			cfg.BaseURL = server.URL
			cfg.RetryMax = 0
			cfg.Timeout = tt.clientTimeout
			cfg.Logger = zerolog.Nop()
			client, err := azureclient.NewClient(cfg)
			if err != nil {
				t.Fatalf("NewClient() error = %v", err)
			}
			cached, err := azureclient.NewCachedClient(client, azureclient.DefaultCacheConfig())
			if err != nil {
				t.Fatalf("NewCachedClient() error = %v", err)
			}
			t.Cleanup(func() { cached.Close() })

			calc := NewCalculator(zerolog.Nop(), cached)
			calc.recommendationBudget = tt.budget
			start := time.Now()
			resp, err := calc.GetRecommendations(
				context.Background(),
				&finfocusv1.GetRecommendationsRequest{TargetResources: targets},
			)
			if err != nil {
				t.Fatalf("GetRecommendations() error = %v", err)
			}
			if elapsed := time.Since(start); elapsed > 3*time.Second {
				t.Fatalf("GetRecommendations() took %v, want well under the client timeout", elapsed)
			}
			assertValidRecommendations(t, resp)
			if got := len(resp.GetRecommendations()); got != len(targets) {
				t.Fatalf("recommendations = %d, want %d retirement warnings", got, len(targets))
			}
			if got := requests.Load(); got != 1 {
				t.Fatalf("price requests = %d, want 1: lookups stop after the first failure", got)
			}
		})
	}
}

func TestVMRetirementCalendar_RestrictedSeries_MatchMicrosoftList(t *testing.T) {
	t.Parallel()

	want := map[string]bool{
		"D": true, "Ds": true, "Dv2": true, "Dsv2": true, "Dv3": true, "Dsv3": true,
		"B": true, "Av2": true, "F": true, "Fs": true, "Fsv2": true, "Ev3": true,
		"Esv3": true, "G": true, "Gs": true, "Ls": true, "Lsv2": true,
	}
	for series, entry := range vmRetirementCalendar {
		if entry.restricted != want[series] {
			t.Errorf("%s restricted = %v, want %v", series, entry.restricted, want[series])
		}
		delete(want, series)
	}
	if len(want) != 0 {
		t.Errorf("series missing from the calendar: %v", want)
	}
}

func TestRecommendationID_EachField_ChangesID(t *testing.T) {
	t.Parallel()

	base := []string{modTypeGenerationUpgrade, "vm", "eastus", "Standard_D4s_v4", "Standard_D4as_v5"}
	id := func(f []string) string { return recommendationID(f[0], f[1], f[2], f[3], f[4]) }
	for i := range base {
		changed := slices.Clone(base)
		changed[i] += "x"
		if id(changed) == id(base) {
			t.Errorf("changing field %d kept the same id", i)
		}
	}
}

func recVM(id, region, sku string, tags map[string]string) *finfocusv1.ResourceDescriptor {
	return &finfocusv1.ResourceDescriptor{
		Id: id, Provider: "azure", ResourceType: "compute/VirtualMachine", Region: region, Sku: sku, Tags: tags,
	}
}

func TestGetRecommendations_TagFilter_MatchesResourceTags(t *testing.T) {
	t.Parallel()

	calc, _ := newRecTestCalc(t, realEastUSVMPrices(), nil)
	resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		Filter: &finfocusv1.RecommendationFilter{Tags: map[string]string{"env": "prod"}},
		TargetResources: []*finfocusv1.ResourceDescriptor{
			recVM("prod", "eastus", "Standard_DS3_v2", map[string]string{"env": "prod"}),
			recVM("dev", "eastus", "Standard_DS3_v2", map[string]string{"env": "dev"}),
		},
	})
	if err != nil {
		t.Fatalf("GetRecommendations() error = %v", err)
	}
	if got := len(resp.GetRecommendations()); got != 2 {
		t.Fatalf("recommendations = %d, want the upgrade and warning of the prod VM", got)
	}
	for _, rec := range resp.GetRecommendations() {
		if rec.GetResource().GetId() != "prod" {
			t.Errorf("resource = %q, want prod", rec.GetResource().GetId())
		}
	}
}

func TestGetRecommendations_CommercialOnlyRetirement_SkipsOtherClouds(t *testing.T) {
	t.Parallel()

	tests := []struct {
		size, region string
		want         int
	}{
		{"Standard_D2s_v3", "usgovvirginia", 0},
		{"Standard_D2_v3", "US Gov Virginia", 0},
		{"Standard_E2s_v3", "chinanorth3", 0},
		{"Standard_E2_v3", "usdodeast", 0},
		{"Standard_D2s_v3", "eastus", 1},
		{"Standard_D2s_v3", "germanywestcentral", 1},
		{"Standard_D2s_v3", "", 1},
		{"Standard_DS2_v2", "usgovvirginia", 1},
	}
	for _, tt := range tests {
		t.Run(tt.size+" "+tt.region, func(t *testing.T) {
			t.Parallel()
			resp, err := NewCalculator(zerolog.Nop()).GetRecommendations(
				context.Background(),
				&finfocusv1.GetRecommendationsRequest{
					TargetResources: []*finfocusv1.ResourceDescriptor{recVM("vm", tt.region, tt.size, nil)},
				},
			)
			if err != nil {
				t.Fatalf("GetRecommendations() error = %v", err)
			}
			if got := len(resp.GetRecommendations()); got != tt.want {
				t.Fatalf("warnings = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestGetRecommendations_SizeCasing_KeepsID(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"vm", ""} {
		resp, err := NewCalculator(zerolog.Nop()).GetRecommendations(
			context.Background(),
			&finfocusv1.GetRecommendationsRequest{TargetResources: []*finfocusv1.ResourceDescriptor{
				recVM(id, "eastus", "Standard_NC24rs_v3", nil),
				recVM(id, "EastUS", "STANDARD_nc24RS_V3", nil),
			}},
		)
		if err != nil {
			t.Fatalf("GetRecommendations() error = %v", err)
		}
		recs := resp.GetRecommendations()
		if len(recs) != 1 {
			t.Fatalf("id %q: warnings = %d, want 1 for one size in two casings", id, len(recs))
		}
		if got := recs[0].GetResource().GetSku(); got != "Standard_NC24rs_v3" {
			t.Errorf("sku = %q, want Standard_NC24rs_v3", got)
		}
	}
	for in, want := range map[string]string{
		"ds2_v2_promo": "Standard_DS2_v2_Promo", "E8-4S_V3": "Standard_E8-4s_v3",
		"b2MS": "Standard_B2ms", "dc4AS_CC_v5": "Standard_DC4as_cc_v5", "gs5-16": "Standard_GS5-16",
	} {
		if got := canonicalVMSize(in); got != want {
			t.Errorf("canonicalVMSize(%q) = %q, want %q", in, got, want)
		}
	}
}

// The first call loses the price API after one VM; the second page then sees
// every price. No item may be missing or repeated across the pages.
func TestGetRecommendations_PricesRecoverBetweenPages_KeepsPagePositions(t *testing.T) {
	t.Parallel()

	var failing atomic.Bool
	failing.Store(true)
	prices := realEastUSVMPrices()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filter := strings.ToLower(r.URL.Query().Get("$filter"))
		if failing.Load() && strings.Contains(filter, "'standard_d2_v2'") {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		for sku, items := range prices {
			if strings.Contains(filter, "'"+sku+"'") {
				_ = json.NewEncoder(w).Encode(azureclient.PriceResponse{Items: items})
				return
			}
		}
		_ = json.NewEncoder(w).Encode(azureclient.PriceResponse{Items: []azureclient.PriceItem{}})
	}))
	t.Cleanup(server.Close)
	cached := newCalculatorTestCachedClient(t, server.URL)
	t.Cleanup(func() { cached.Close() })
	calc := NewCalculator(zerolog.Nop(), cached)

	req := &finfocusv1.GetRecommendationsRequest{
		PageSize: 3,
		TargetResources: []*finfocusv1.ResourceDescriptor{
			recVM("a", "eastus", "Standard_DS3_v2", nil),
			recVM("b", "eastus", "Standard_D2_v2", nil),
			recVM("c", "eastus", "Standard_DS3_v2", nil),
		},
	}
	seen := map[string]int{}
	for {
		resp, err := calc.GetRecommendations(context.Background(), req)
		if err != nil {
			t.Fatalf("GetRecommendations() error = %v", err)
		}
		for _, rec := range resp.GetRecommendations() {
			seen[rec.GetId()]++
		}
		failing.Store(false)
		if resp.GetNextPageToken() == "" {
			break
		}
		req.PageToken = resp.GetNextPageToken()
	}
	if len(seen) != 6 {
		t.Errorf("distinct recommendations = %d, want 3 warnings and 3 upgrades", len(seen))
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("%s returned %d times, want once", id, n)
		}
	}
}

func TestGetRecommendations_CanceledWithOnlySkippedTargets_ReturnsCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := NewCalculator(zerolog.Nop()).GetRecommendations(ctx, &finfocusv1.GetRecommendationsRequest{
		TargetResources: []*finfocusv1.ResourceDescriptor{nil},
	})
	if status.Code(err) != codes.Canceled {
		t.Fatalf("code = %v, want Canceled", status.Code(err))
	}
}

func TestGetRecommendations_ResourceTags_ExcludeAttributes(t *testing.T) {
	t.Parallel()

	attrs, err := structpb.NewStruct(map[string]any{"env": "from-attributes", "adminUsername": "someone"})
	if err != nil {
		t.Fatalf("NewStruct() error = %v", err)
	}
	vm := recVM("vm", "eastus", "Standard_DS3_v2", map[string]string{"env": "prod"})
	vm.Attributes = attrs

	calc, _ := newRecTestCalc(t, realEastUSVMPrices(), nil)
	resp, err := calc.GetRecommendations(context.Background(), &finfocusv1.GetRecommendationsRequest{
		TargetResources: []*finfocusv1.ResourceDescriptor{vm},
	})
	if err != nil {
		t.Fatalf("GetRecommendations() error = %v", err)
	}
	if got := len(resp.GetRecommendations()); got != 2 {
		t.Fatalf("recommendations = %d, want a warning and an upgrade", got)
	}
	for _, rec := range resp.GetRecommendations() {
		if tags := rec.GetResource().GetTags(); len(tags) != 1 || tags["env"] != "prod" {
			t.Errorf("tags = %v, want only env=prod as sent", tags)
		}
	}
}
