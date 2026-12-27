package pricing

import (
	"context"
	"maps"
	"math"
	"path/filepath"
	"strings"
	"testing"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

func TestWithAttributeTags_SingleBlock_ReadAsObject(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		tags   map[string]string
		attrs  map[string]any
		want   map[string]string
		absent []string
	}{
		{
			name:  "attributes",
			attrs: map[string]any{"sku": []any{map[string]any{"name": "Standard_v2", "capacity": 2}}},
			want: map[string]string{
				"sku": "Standard_v2", "sku.name": "Standard_v2", "sku.capacity": "2", "sku.0.capacity": "2",
			},
		},
		{
			name: "tags without attributes",
			tags: map[string]string{"highAvailability.0.mode": "ZoneRedundant"},
			want: map[string]string{"highAvailability.mode": "ZoneRedundant"},
		},
		{
			name:  "attribute list over a stale object tag",
			tags:  map[string]string{"sku.capacity": "9"},
			attrs: map[string]any{"sku": []any{map[string]any{"capacity": 2}}},
			want:  map[string]string{"sku.capacity": "2"},
		},
		{
			name:  "attribute object over a stale list tag",
			tags:  map[string]string{"sku.0.capacity": "9"},
			attrs: map[string]any{"sku": map[string]any{"capacity": 2}},
			want:  map[string]string{"sku.capacity": "2"},
		},
		{
			name: "object key wins in the same source",
			tags: map[string]string{"storage.sizeGb": "64", "storage.0.sizeGb": "128"},
			want: map[string]string{"storage.sizeGb": "64"},
		},
		{
			name:   "two entries are a real list",
			tags:   map[string]string{"model.0.format": "OpenAI", "model.1.format": "Meta"},
			absent: []string{"model.format"},
		},
		{
			name: "other lists",
			attrs: map[string]any{
				"zones":             []any{"1"},
				"agentPoolProfiles": []any{map[string]any{"vmSize": "Standard_D4s_v5"}},
			},
			absent: []string{"zones.", "agentPoolProfiles.vmSize"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			desc := &finfocusv1.ResourceDescriptor{Tags: maps.Clone(tt.tags)}
			if tt.attrs != nil {
				desc.Attributes = mustAttributes(t, tt.attrs)
			}
			got, err := withAttributeTags(desc)
			if err != nil {
				t.Fatalf("withAttributeTags() error = %v", err)
			}
			for key, want := range tt.want {
				if got.GetTags()[key] != want {
					t.Errorf("tag %q = %q, want %q", key, got.GetTags()[key], want)
				}
			}
			for _, key := range tt.absent {
				if value, ok := got.GetTags()[key]; ok {
					t.Errorf("tag %q = %q, want it absent", key, value)
				}
			}
			if !maps.Equal(desc.GetTags(), tt.tags) {
				t.Errorf("request tags changed to %v", desc.GetTags())
			}
		})
	}
}

type singleBlockCase struct {
	name         string
	resourceType string
	rows         string
	object       map[string]any
	list         map[string]any
	component    string
}

func singleBlockCases() []singleBlockCase {
	block := func(fields map[string]any) []any { return []any{fields} }
	sku := map[string]any{"name": "Standard_v2", "tier": "Standard_v2", "capacity": 2}
	wafSKU := map[string]any{"name": "WAF_v2", "tier": "WAF_v2"}
	scale := map[string]any{"minCapacity": 3, "maxCapacity": 10}
	highAvailability := map[string]any{"mode": "ZoneRedundant", "standbyAvailabilityZone": "2"}
	storage := map[string]any{"sizeGb": 128, "autoGrowEnabled": true}
	aiSKU := map[string]any{"name": "GlobalProvisionedManaged", "capacity": 15}
	model := map[string]any{"format": "OpenAI", "name": "gpt-4o"}
	return []singleBlockCase{
		{
			name: "sku", resourceType: "azure:network/applicationGateway:ApplicationGateway", rows: "agw",
			object: map[string]any{"sku": sku}, list: map[string]any{"sku": block(sku)},
			component: appGatewayComponentCapacity,
		},
		{
			name:         "autoscaleConfiguration",
			resourceType: "azure:network/applicationGateway:ApplicationGateway",
			rows:         "agw",
			object:       map[string]any{"sku": wafSKU, "autoscaleConfiguration": scale},
			list:         map[string]any{"sku": block(wafSKU), "autoscaleConfiguration": block(scale)},
			component:    appGatewayComponentCapacity,
		},
		{
			name:         "storage and highAvailability",
			resourceType: "azure:mysql/flexibleServer:FlexibleServer",
			rows:         "mysql",
			object: map[string]any{
				"skuName": "GP_Standard_D2ds_v4", "storage": storage, "highAvailability": highAvailability,
			},
			list: map[string]any{
				"skuName":          "GP_Standard_D2ds_v4",
				"storage":          block(storage),
				"highAvailability": block(highAvailability),
			},
			component: "high_availability",
		},
		{
			name: "sku and model", resourceType: "azure:cognitive/deployment:Deployment", rows: "ai",
			object:    map[string]any{"sku": aiSKU, "model": model},
			list:      map[string]any{"sku": block(aiSKU), "model": block(model)},
			component: "provisioned_units",
		},
	}
}

func terraformFixtureRows(t *testing.T, key string) []azureclient.PriceItem {
	t.Helper()
	var expected struct {
		Rows map[string][]azureclient.PriceItem `json:"rows"`
	}
	readRealJSON(t, filepath.Join(terraformPlanDir, "plan-expected.json"), &expected)
	if len(expected.Rows[key]) == 0 {
		t.Fatalf("no %q rows in plan-expected.json", key)
	}
	return expected.Rows[key]
}

func TestGetProjectedCost_SingleBlockShapes_MatchObject(t *testing.T) {
	t.Parallel()

	for _, tt := range singleBlockCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc := newPricingCalc(t, terraformFixtureRows(t, tt.rows))
			quote := func(attrs map[string]any) *finfocusv1.GetProjectedCostResponse {
				resp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
					Resource: &finfocusv1.ResourceDescriptor{
						Provider: "azure", ResourceType: tt.resourceType, Region: "westeurope",
						Attributes: mustAttributes(t, attrs),
					},
				})
				if err != nil {
					t.Fatalf("GetProjectedCost(%v) error = %v", attrs, err)
				}
				return resp
			}
			object, list := quote(tt.object), quote(tt.list)
			if list.GetCostBreakdown()[tt.component] <= 0 {
				t.Errorf("breakdown = %v, want %s", list.GetCostBreakdown(), tt.component)
			}
			if !maps.Equal(list.GetCostBreakdown(), object.GetCostBreakdown()) ||
				list.GetBillingDetail() != object.GetBillingDetail() {
				t.Errorf("list = %v (%s), want %v (%s)", list.GetCostBreakdown(), list.GetBillingDetail(),
					object.GetCostBreakdown(), object.GetBillingDetail())
			}
		})
	}
}

func TestEstimateCost_SingleBlock_MatchesProjected(t *testing.T) {
	t.Parallel()

	for _, tt := range singleBlockCases() {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			calc := newPricingCalc(t, terraformFixtureRows(t, tt.rows))
			projected, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: &finfocusv1.ResourceDescriptor{
					Provider: "azure", ResourceType: tt.resourceType, Region: "westeurope",
					Attributes: mustAttributes(t, tt.object),
				},
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			attrs := maps.Clone(tt.list)
			attrs["location"] = "westeurope"
			estimate, err := calc.EstimateCost(context.Background(), &finfocusv1.EstimateCostRequest{
				ResourceType: tt.resourceType, Attributes: mustAttributes(t, attrs),
			})
			if err != nil {
				t.Fatalf("EstimateCost() error = %v", err)
			}
			if math.Abs(estimate.GetCostMonthly()-projected.GetCostPerMonth()) > realPlanAbsoluteTolerance {
				t.Errorf("estimate = %v, want %v", estimate.GetCostMonthly(), projected.GetCostPerMonth())
			}
		})
	}
}

func TestEstimateCost_SingleBlockUnknownValue_IsRefused(t *testing.T) {
	t.Parallel()

	calc := newPricingCalc(t, terraformFixtureRows(t, "agw"))
	_, err := calc.EstimateCost(context.Background(), &finfocusv1.EstimateCostRequest{
		ResourceType: "azure:network/applicationGateway:ApplicationGateway",
		Attributes: mustAttributes(t, map[string]any{
			"location": "westeurope",
			"sku":      []any{map[string]any{"name": "Standard_v2", "capacity": pulumiUnknownValue}},
		}),
	})
	if status.Code(err) != codes.InvalidArgument || !strings.Contains(err.Error(), "sku.capacity is not known yet") {
		t.Fatalf("error = %v, want InvalidArgument naming sku.capacity", err)
	}
}
