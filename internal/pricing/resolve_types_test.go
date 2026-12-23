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
	sourceTypes := append(slices.Collect(maps.Keys(want)), "azurerm_nat_gateway")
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
			if _, ok := resolveMappedResource(normalized, nil); !ok {
				t.Fatalf("token %q for %q is not recognized by resolveMappedResource", pulumiToken, tfType)
			}
		})
	}
}
