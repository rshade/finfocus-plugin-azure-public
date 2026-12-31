package pricing

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
	"github.com/rshade/finfocus-plugin-azure-public/pkg/bicepparse"
)

const bicepARMFixtureDir = "testdata/bicep-arm"

func TestARMMappings_AllSupportedTypes_HaveFixturesAndMatchClassifier(t *testing.T) {
	t.Parallel()

	mappings := bicepparse.ARMMappings()
	if len(mappings) == 0 {
		t.Fatal("ARMMappings() returned empty map")
	}

	// Every canonical type except storage/BlobStorage must be covered by ARMMappings().
	coveredCanonical := map[string]bool{}
	for armType, token := range mappings {
		desc := &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: token,
		}
		if strings.EqualFold(armType, "Microsoft.Web/sites") {
			desc.Tags = map[string]string{"kind": "FunctionApp"}
		}
		lower := strings.ToLower(token)
		if _, isZero := lookupZeroCost(token); isZero {
			for _, z := range zeroCostResources {
				if strings.EqualFold(z.native, token) || strings.EqualFold(z.classic, token) {
					coveredCanonical[z.canonical] = true
				}
			}
			continue
		}
		kind, ok := recognizePricedKind(lower, desc.GetTags())
		if !ok {
			t.Errorf("ARMMappings()[%q] = %q is not recognized by resource classifier", armType, token)
			continue
		}
		if kind == kindVM {
			coveredCanonical["compute/VirtualMachine"] = true
		} else {
			for _, canonical := range canonicalResourceTypes {
				ck, _ := recognizePricedKind(strings.ToLower(canonical), nil)
				if ck == kind {
					coveredCanonical[canonical] = true
				}
			}
		}
	}

	for _, canonical := range SupportedResourceTypes() {
		if canonical == "storage/BlobStorage" {
			continue
		}
		if !coveredCanonical[canonical] {
			t.Errorf("SupportedResourceTypes() entry %q has no ARMMappings() entry", canonical)
		}
	}

	// Verify both main.bicep and main.json fixtures parse and cover every mapped type.
	for _, tc := range []struct {
		file   string
		format string
	}{
		{"main.bicep", bicepparse.FormatBicep},
		{"main.json", bicepparse.FormatARM},
	} {
		seenTokens := map[string]bool{}
		for _, pr := range parseFixture(t, tc.file, tc.format) {
			seenTokens[strings.ToLower(pr.GetResource().GetResourceType())] = true
		}
		for armType, token := range mappings {
			if !seenTokens[strings.ToLower(token)] {
				t.Errorf("fixture %s does not emit resource for %s (%s)", tc.file, armType, token)
			}
		}
	}
}

func TestBicepAndARMFixtures_ParseToProjectedCost_MatchesExpected(t *testing.T) {
	t.Parallel()

	calc := newPricingCalc(t, []azureclient.PriceItem{
		{
			ArmRegionName: "eastus",
			ArmSkuName:    "Standard_B1s",
			ServiceName:   "Virtual Machines",
			ProductName:   "Virtual Machines BS Series",
			MeterName:     "B1s",
			UnitOfMeasure: "1 Hour",
			RetailPrice:   0.0104,
			CurrencyCode:  "USD",
			Type:          "Consumption",
		},
	})

	tests := []struct {
		name   string
		file   string
		format string
	}{
		{"bicep vm and zero-cost", "vm_and_rg.bicep", bicepparse.FormatBicep},
		{"arm vm and zero-cost", "vm_and_rg.json", bicepparse.FormatARM},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var gotVM, gotRG bool
			for _, pr := range parseFixture(t, tt.file, tt.format) {
				resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
					Resource: pr.GetResource(),
				})
				if err != nil {
					if status.Code(err) == codes.Unimplemented {
						t.Fatalf("unexpected Unimplemented for %s: %v", pr.GetResource().GetResourceType(), err)
					}
					t.Fatalf("GetProjectedCost(%s) error = %v", pr.GetSourceId(), err)
				}
				switch pr.GetResource().GetResourceType() {
				case "azure-native:compute:VirtualMachine":
					gotVM = true
					if resp.GetCostPerMonth() < 7.5 || resp.GetCostPerMonth() > 7.7 {
						t.Fatalf("VM cost_per_month = %v, want ~7.59", resp.GetCostPerMonth())
					}
				case "azure-native:resources:ResourceGroup":
					gotRG = true
					if resp.GetCostPerMonth() != 0 {
						t.Fatalf("ResourceGroup cost_per_month = %v, want 0", resp.GetCostPerMonth())
					}
				}
			}
			if !gotVM || !gotRG {
				t.Fatalf("expected both VM (%v) and ResourceGroup (%v)", gotVM, gotRG)
			}
		})
	}
}

// TestBicepAndARMFixtures_EveryMappedType_PricedOrNamesMissingInput prices each
// resource of main.bicep and main.json with real Retail Prices rows. Azure bills
// storage, Cosmos DB, SQL storage, and Functions on usage that a template does
// not state, so those name the input they lack.
func TestBicepAndARMFixtures_EveryMappedType_PricedOrNamesMissingInput(t *testing.T) {
	t.Parallel()

	var prices struct {
		Rows map[string][]azureclient.PriceItem `json:"rows"`
	}
	readRealJSON(t, filepath.Join(terraformPlanDir, "plan-expected.json"), &prices)

	want := map[string]struct {
		rows    string
		monthly float64
		missing string
	}{
		"virtualmachine":         {rows: "Standard_B2s", monthly: 35.04},     // 0.048 * 730
		"virtualmachinescaleset": {rows: "Standard_D2s_v5", monthly: 167.90}, // 0.115 * 730 * 2
		"disk":                   {rows: "disk", monthly: 41.811428},
		"storageaccount":         {missing: "size_gb"},
		"appserviceplan":         {rows: "P1v3", monthly: 129.94}, // 0.178 * 730
		"functionapp":            {missing: "executions"},
		"managedcluster":         {rows: "aks", monthly: 576.70},  // (0.1 + 0.23 * 3) * 730
		"registry":               {rows: "acr", monthly: 50.6924}, // 1.6666 * 730 / 24
		"database":               {missing: "size_gb"},
		"dbforpostgresql:server": {rows: "pg", monthly: 331.4264},    // 0.1015 * 4 * 730 + 0.1369 * 256
		"dbformysql:server":      {rows: "mysql", monthly: 331.4264}, // 0.1015 * 4 * 730 + 0.1369 * 256
		"databaseaccount":        {missing: "ru_per_second"},
		"redis":                  {rows: "redis", monthly: 405.15},       // 0.555 * 730
		"redisenterprise":        {rows: "managedredis", monthly: 55.48}, // 0.038 * 2 * 730
		"deployment":             {rows: "ai", monthly: 36500},           // 1.0 * 50 * 730
		"loadbalancer":           {rows: "lb", monthly: 18.25},           // 0.025 * 730
		"natgateway":             {rows: "nat", monthly: 32.85},          // 0.045 * 730
		"publicipaddress":        {rows: "ip", monthly: 3.65},            // 0.005 * 730
		"applicationgateway":     {rows: "agw", monthly: 248.20},         // (0.26 + 0.008 * 10) * 730
		"azurefirewall":          {rows: "fw", monthly: 912.50},          // 1.25 * 730
		"bastionhost":            {rows: "bastion", monthly: 211.70},     // 0.29 * 730
		"virtualnetworkgateway":  {rows: "vpn", monthly: 357.70},         // 0.49 * 730
	}

	for file, format := range map[string]string{
		"main.bicep": bicepparse.FormatBicep,
		"main.json":  bicepparse.FormatARM,
	} {
		for _, parsed := range parseFixture(t, file, format) {
			desc := parsed.GetResource()
			parts := strings.SplitN(strings.ToLower(desc.GetResourceType()), ":", 3)
			expected, priced := want[parts[2]]
			if !priced {
				expected, priced = want[parts[1]+":"+parts[2]]
			}
			_, zeroCost := lookupZeroCost(desc.GetResourceType())
			if priced == zeroCost {
				t.Errorf("%s: %s needs an expected price or a zero-cost entry", file, desc.GetResourceType())
				continue
			}
			t.Run(file+"/"+parsed.GetSourceId(), func(t *testing.T) {
				t.Parallel()
				calc := newPricingCalc(t, prices.Rows[expected.rows])
				resp, err := calc.GetProjectedCost(
					context.Background(),
					&finfocusv1.GetProjectedCostRequest{Resource: desc},
				)
				if expected.missing != "" {
					if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), expected.missing) {
						t.Fatalf("GetProjectedCost() error = %v, want InvalidArgument naming %s", err, expected.missing)
					}
					return
				}
				if err != nil {
					t.Fatalf("GetProjectedCost() error = %v", err)
				}
				if math.Abs(resp.GetCostPerMonth()-expected.monthly) > realPlanAbsoluteTolerance {
					t.Fatalf("cost_per_month = %v, want %v", resp.GetCostPerMonth(), expected.monthly)
				}
			})
		}
	}
}

func parseFixture(t *testing.T, file, format string) []*finfocusv1.ParsedResource {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(bicepARMFixtureDir, file))
	if err != nil {
		t.Fatalf("read fixture %s: %v", file, err)
	}
	resp, err := NewCalculator(zerolog.Nop()).Parse(context.Background(), &finfocusv1.ParseRequest{
		Format: format,
		Input: &finfocusv1.ParseRequest_Files{
			Files: &finfocusv1.ParseFileSet{Files: []*finfocusv1.ParseFile{{Path: file, Content: raw}}},
		},
	})
	if err != nil {
		t.Fatalf("Parse(%s) error = %v", file, err)
	}
	return resp.GetResources()
}
