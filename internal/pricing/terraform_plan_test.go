package pricing

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
	"github.com/rshade/finfocus-plugin-azure-public/pkg/typeregistry"
)

const terraformPlanDir = "testdata/terraform-real"

type terraformResource struct {
	Address string         `json:"address"`
	Type    string         `json:"type"`
	Values  map[string]any `json:"values"`
}

type terraformCase struct {
	Address         string  `json:"address"`
	Rows            string  `json:"rows"`
	ExpectedMonthly float64 `json:"expected_monthly"`
	MissingInput    string  `json:"missing_input"`
}

func TestGetProjectedCost_RealTerraformPlan_MatchesRetailPrices(t *testing.T) {
	t.Parallel()

	requireTerraformPrices(t, loadTerraformPlan(t))
}

func TestGetProjectedCost_TerraformState_MatchesRetailPrices(t *testing.T) {
	t.Parallel()

	requireTerraformPrices(t, loadTerraformState(t))
}

// requireTerraformPrices checks that resources hold every mapped type and that
// each one gets the result plan-expected.json records.
func requireTerraformPrices(t *testing.T, resources map[string]terraformResource) {
	t.Helper()

	var expected struct {
		Cases []terraformCase                    `json:"cases"`
		Rows  map[string][]azureclient.PriceItem `json:"rows"`
	}
	readRealJSON(t, filepath.Join(terraformPlanDir, "plan-expected.json"), &expected)

	unplanned := typeregistry.TerraformMappings()
	for _, resource := range resources {
		delete(unplanned, resource.Type)
	}
	if len(unplanned) != 0 {
		t.Errorf("mapped types missing from the fixture: %v", unplanned)
	}
	if len(expected.Cases) != len(resources) {
		t.Errorf("%d expected cases for %d resources", len(expected.Cases), len(resources))
	}

	for _, tc := range expected.Cases {
		t.Run(tc.Address, func(t *testing.T) {
			t.Parallel()

			resource, ok := resources[tc.Address]
			if !ok {
				t.Fatal("resource is not in the fixture")
			}
			calc := newPricingCalc(t, expected.Rows[tc.Rows])
			resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: terraformDescriptor(t, resource),
			})
			if tc.MissingInput != "" {
				if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), tc.MissingInput) {
					t.Fatalf("error = %v, want InvalidArgument naming %s", err, tc.MissingInput)
				}
				return
			}
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if got := resp.GetCostPerMonth(); math.Abs(got-tc.ExpectedMonthly) > realPlanAbsoluteTolerance {
				t.Errorf("monthly = %v, want %v (%s)", got, tc.ExpectedMonthly, resp.GetBillingDetail())
			}
		})
	}
}

func loadTerraformPlan(t *testing.T) map[string]terraformResource {
	t.Helper()
	var plan struct {
		PlannedValues struct {
			RootModule struct {
				Resources []terraformResource `json:"resources"`
			} `json:"root_module"`
		} `json:"planned_values"`
	}
	readRealJSON(t, filepath.Join(terraformPlanDir, "plan.json"), &plan)
	mapped := typeregistry.TerraformMappings()
	resources := make(map[string]terraformResource)
	for _, resource := range plan.PlannedValues.RootModule.Resources {
		if _, ok := mapped[resource.Type]; ok {
			resources[resource.Address] = resource
		}
	}
	return resources
}

// loadTerraformState reads state/<type>.tfstate for every mapped type and keys
// each instance by its Terraform address.
func loadTerraformState(t *testing.T) map[string]terraformResource {
	t.Helper()
	resources := make(map[string]terraformResource)
	for tfType := range typeregistry.TerraformMappings() {
		var state struct {
			Resources []struct {
				Type      string `json:"type"`
				Name      string `json:"name"`
				Instances []struct {
					IndexKey   *string        `json:"index_key"`
					Attributes map[string]any `json:"attributes"`
				} `json:"instances"`
			} `json:"resources"`
		}
		readRealJSON(t, filepath.Join(terraformPlanDir, "state", tfType+".tfstate"), &state)
		for _, resource := range state.Resources {
			for _, instance := range resource.Instances {
				address := resource.Type + "." + resource.Name
				if instance.IndexKey != nil {
					address += fmt.Sprintf("[%q]", *instance.IndexKey)
				}
				resources[address] = terraformResource{
					Address: address, Type: resource.Type, Values: instance.Attributes,
				}
			}
		}
	}
	return resources
}

// terraformDescriptor builds what finfocus core sends for a Terraform resource:
// the type resolved through ResolveResourceTypes, and the values with
// camelCase keys (internal/ingest/terraform_map.go) after redaction.
func terraformDescriptor(t *testing.T, resource terraformResource) *finfocusv1.ResourceDescriptor {
	t.Helper()
	resolved, err := NewCalculator(zerolog.Nop()).ResolveResourceTypes(
		context.Background(),
		&finfocusv1.ResolveResourceTypesRequest{
			SourceFormat: finfocusv1.SourceFormat_SOURCE_FORMAT_TERRAFORM,
			SourceTypes:  []string{resource.Type},
		},
	)
	if err != nil {
		t.Fatalf("ResolveResourceTypes() error = %v", err)
	}
	properties, ok := camelCaseKeys(resource.Values).(map[string]any)
	if !ok {
		t.Fatal("planned values are not an object")
	}
	attributes, err := structpb.NewStruct(redactPreviewInputs(properties))
	if err != nil {
		t.Fatalf("attributes: %v", err)
	}
	region, _ := resource.Values["location"].(string)
	return &finfocusv1.ResourceDescriptor{
		Provider:     "azure",
		ResourceType: resolved.GetMappings()[resource.Type].GetPulumiToken(),
		Region:       region,
		Attributes:   attributes,
	}
}

func camelCaseKeys(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, child := range typed {
			words := strings.Split(key, "_")
			for i, word := range words[1:] {
				if word != "" {
					words[i+1] = strings.ToUpper(word[:1]) + word[1:]
				}
			}
			out[strings.Join(words, "")] = camelCaseKeys(child)
		}
		return out
	case []any:
		out := make([]any, len(typed))
		for i, child := range typed {
			out[i] = camelCaseKeys(child)
		}
		return out
	default:
		return value
	}
}
