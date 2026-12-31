package pricing

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-azure-public/pkg/bicepparse"
)

func mustParseOpts(t *testing.T, loc string) *structpb.Struct {
	t.Helper()
	opts, err := structpb.NewStruct(map[string]any{
		"location": loc,
	})
	if err != nil {
		t.Fatalf("structpb.NewStruct: %v", err)
	}
	return opts
}

func TestCostParse_PluginConformance(t *testing.T) {
	t.Parallel()

	calc := NewCalculator(zerolog.Nop())
	bicepTmpl := `
resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'app-vm'
  location: resourceGroup().location
  properties: {
    hardwareProfile: { vmSize: 'Standard_B1s' }
  }
}
`
	armTmpl := `{
  "$schema": "https://schema.management.azure.com/schemas/2019-04-01/deploymentTemplate.json#",
  "contentVersion": "1.0.0.0",
  "resources": [
    {
      "type": "Microsoft.Compute/virtualMachines",
      "apiVersion": "2024-07-01",
      "name": "app-vm",
      "location": "[resourceGroup().location]",
      "properties": {
        "hardwareProfile": { "vmSize": "Standard_B1s" }
      }
    }
  ]
}`
	opts := mustParseOpts(t, "eastus")

	bicepDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(bicepDir, "main.bicep"), []byte(bicepTmpl), 0o600); err != nil {
		t.Fatalf("write main.bicep: %v", err)
	}
	bicepContentReq := &finfocusv1.ParseRequest{
		Format: bicepparse.FormatBicep,
		Input: &finfocusv1.ParseRequest_Files{
			Files: &finfocusv1.ParseFileSet{
				Files: []*finfocusv1.ParseFile{{Path: "main.bicep", Content: []byte(bicepTmpl)}},
			},
		},
		Options: opts,
	}
	bicepPathReq := &finfocusv1.ParseRequest{
		Format:  bicepparse.FormatBicep,
		Input:   &finfocusv1.ParseRequest_RootPath{RootPath: bicepDir},
		Options: opts,
	}

	armDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(armDir, "main.json"), []byte(armTmpl), 0o600); err != nil {
		t.Fatalf("write main.json: %v", err)
	}
	armContentReq := &finfocusv1.ParseRequest{
		Format: bicepparse.FormatARM,
		Input: &finfocusv1.ParseRequest_Files{
			Files: &finfocusv1.ParseFileSet{
				Files: []*finfocusv1.ParseFile{{Path: "main.json", Content: []byte(armTmpl)}},
			},
		},
		Options: opts,
	}
	armPathReq := &finfocusv1.ParseRequest{
		Format:  bicepparse.FormatARM,
		Input:   &finfocusv1.ParseRequest_RootPath{RootPath: armDir},
		Options: opts,
	}

	t.Run("bicep", func(t *testing.T) {
		t.Parallel()
		plugintesting.RunCostParseConformance(t, calc, plugintesting.CostParseConformanceConfig{
			Limits:         *bicepparse.Limits(),
			ValidRequest:   bicepContentReq,
			ContentRequest: bicepContentReq,
			PathRequest:    bicepPathReq,
		})
	})

	t.Run("arm", func(t *testing.T) {
		t.Parallel()
		plugintesting.RunCostParseConformance(t, calc, plugintesting.CostParseConformanceConfig{
			Limits:         *bicepparse.Limits(),
			ValidRequest:   armContentReq,
			ContentRequest: armContentReq,
			PathRequest:    armPathReq,
		})
	})
}

func TestCostParse_OverGRPC_LogsCountsWithoutAttributes(t *testing.T) {
	t.Parallel()

	var logBuf bytes.Buffer
	logger := zerolog.New(&logBuf)
	calc := NewCalculator(logger)

	secret := "SUPER_SECRET_SENTINEL_VALUE_12345"
	tmpl := `
@secure()
param adminPassword string = '` + secret + `'
resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'my-vm'
  location: 'eastus'
  properties: {
    hardwareProfile: { vmSize: 'Standard_B1s' }
    osProfile: { adminPassword: adminPassword }
  }
}
`
	resp, err := calc.Parse(context.Background(), &finfocusv1.ParseRequest{
		Format: bicepparse.FormatBicep,
		Input: &finfocusv1.ParseRequest_Files{
			Files: &finfocusv1.ParseFileSet{
				Files: []*finfocusv1.ParseFile{{Path: "main.bicep", Content: []byte(tmpl)}},
			},
		},
	})
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if len(resp.GetResources()) != 1 {
		t.Fatalf("len(resources) = %d, want 1", len(resp.GetResources()))
	}
	if bytes.Contains(logBuf.Bytes(), []byte(secret)) {
		t.Fatalf("log output leaked attribute/secret value: %s", logBuf.String())
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(`"resources":1`)) {
		t.Fatalf("log output missing resources count: %s", logBuf.String())
	}

	// Verify ServeConfig metadata matches ParseLimits.
	info := PluginInfo()
	limits, err := pluginsdk.ParseParseLimits(info.Metadata)
	if err != nil {
		t.Fatalf("ParseParseLimits() error = %v", err)
	}
	if limits == nil || limits.MaxInputBytes != bicepparse.DefaultMaxInputBytes {
		t.Fatalf("unexpected parse limits: %+v", limits)
	}
}
