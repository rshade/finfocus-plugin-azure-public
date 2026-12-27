package pricing

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rs/zerolog"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-azure-public/pkg/typeregistry"
)

func TestResolveResourceTypes_OverGRPC_ResolvesAndOmitsUnknown(t *testing.T) {
	t.Parallel()

	want := typeregistry.TerraformMappings()
	sourceTypes := append(slices.Collect(maps.Keys(want)), "azurerm_key_vault")
	client := newDiscoveryClient(t, NewCalculator(zerolog.Nop()))
	resp, err := client.ResolveResourceTypes(context.Background(), &finfocusv1.ResolveResourceTypesRequest{
		SourceFormat: finfocusv1.SourceFormat_SOURCE_FORMAT_TERRAFORM,
		SourceTypes:  sourceTypes,
	})
	if err != nil {
		t.Fatalf("ResolveResourceTypes() error = %v", err)
	}

	got := make(map[string]string, len(resp.GetMappings()))
	for tfType, mapping := range resp.GetMappings() {
		got[tfType] = mapping.GetPulumiToken()
	}
	if !maps.Equal(got, want) {
		t.Errorf("mappings = %v, want %v", got, want)
	}
	if ttl := time.Until(resp.GetExpiresAt().AsTime()); ttl < 23*time.Hour || ttl > 24*time.Hour {
		t.Errorf("expires_at is %v away, want about 24h", ttl)
	}
}

func TestResolveResourceTypes_AllMappedTokens_RecognizedByClassifier(t *testing.T) {
	t.Parallel()

	for tfType, pulumiToken := range typeregistry.TerraformMappings() {
		t.Run(tfType, func(t *testing.T) {
			t.Parallel()

			normalized := strings.ToLower(strings.TrimSpace(pulumiToken))
			_, priced := resolveMappedResource(normalized, nil)
			_, zeroCost := lookupZeroCost(pulumiToken)
			if !priced && !zeroCost {
				t.Fatalf("token %q for %q is neither priced nor zero-cost", pulumiToken, tfType)
			}
		})
	}
}

// TestTerraformMappings_SupportedTypes_HaveEntryOrReason fails when a supported
// type is added without a Terraform entry, so Terraform users are not left out.
func TestTerraformMappings_SupportedTypes_HaveEntryOrReason(t *testing.T) {
	t.Parallel()

	noEntry := map[string]string{
		"storage/BlobStorage": "azurerm_storage_blob is one object and carries no SKU, redundancy, or region",
		canonicalFunctionApp:  "azurerm_linux_function_app and its siblings bill through their azurerm_service_plan",
	}

	mappedKinds := make(map[string]bool)
	mappedZeroCost := make(map[string]bool)
	for _, token := range typeregistry.TerraformMappings() {
		if mapped, ok := resolveMappedResource(strings.ToLower(token), nil); ok {
			mappedKinds[mapped.kind] = true
		}
		if entry, ok := lookupZeroCost(token); ok {
			mappedZeroCost[entry.canonical] = true
		}
	}

	for _, canonical := range SupportedResourceTypes() {
		covered := mappedZeroCost[canonical]
		if mapped, ok := resolveMappedResource(strings.ToLower(canonical), nil); ok {
			covered = mappedKinds[mapped.kind]
		}
		_, excused := noEntry[canonical]
		switch {
		case !covered && !excused:
			t.Errorf("%s has no azurerm type in typeregistry.TerraformMappings and no listed reason", canonical)
		case covered && excused:
			t.Errorf("%s has an azurerm type, so remove its reason", canonical)
		}
	}
}
