package bicepparse_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-azure-public/pkg/bicepparse"
)

func mustStruct(t *testing.T, m map[string]any) *structpb.Struct {
	t.Helper()
	s, err := structpb.NewStruct(m)
	require.NoError(t, err)
	return s
}

func contentReq(format string, files map[string]string, opts *structpb.Struct) *finfocusv1.ParseRequest {
	pf := make([]*finfocusv1.ParseFile, 0, len(files))
	for p, body := range files {
		pf = append(pf, &finfocusv1.ParseFile{Path: p, Content: []byte(body)})
	}
	return &finfocusv1.ParseRequest{
		Format: format,
		Input: &finfocusv1.ParseRequest_Files{
			Files: &finfocusv1.ParseFileSet{Files: pf},
		},
		Options: opts,
	}
}

func TestParse_RequestValidation_ReturnsExpectedStatus(t *testing.T) {
	t.Parallel()

	t.Run("unsupported format returns FailedPrecondition", func(t *testing.T) {
		t.Parallel()
		_, err := bicepparse.Parse(context.Background(), contentReq("helm", map[string]string{"a.yaml": "x: 1"}, nil))
		require.Error(t, err)
		assert.Equal(t, codes.FailedPrecondition, status.Code(err))
	})

	t.Run("missing input returns InvalidArgument", func(t *testing.T) {
		t.Parallel()
		_, err := bicepparse.Parse(context.Background(), &finfocusv1.ParseRequest{Format: bicepparse.FormatBicep})
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("over byte cap returns ResourceExhausted", func(t *testing.T) {
		t.Parallel()
		big := strings.Repeat("//", int(bicepparse.DefaultMaxInputBytes)/2+16)
		_, err := bicepparse.Parse(
			context.Background(),
			contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": big}, nil),
		)
		require.Error(t, err)
		assert.Equal(t, codes.ResourceExhausted, status.Code(err))
		assert.Contains(t, err.Error(), "parse_max_input_bytes")
	})

	t.Run("empty template emits info warning", func(t *testing.T) {
		t.Parallel()
		resp, err := bicepparse.Parse(
			context.Background(),
			contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": "// nothing here\n"}, nil),
		)
		require.NoError(t, err)
		assert.Empty(t, resp.GetResources())
		require.Len(t, resp.GetWarnings(), 1)
		assert.Equal(t, bicepparse.WarningEmptyTemplate, resp.GetWarnings()[0].GetCode())
		assert.Equal(
			t,
			finfocusv1.ParseWarningSeverity_PARSE_WARNING_SEVERITY_INFO,
			resp.GetWarnings()[0].GetSeverity(),
		)
	})
}

func TestParse_OptionsAndParameters_PrecedenceAndValidation(t *testing.T) {
	t.Parallel()

	t.Run("unknown option key rejected", func(t *testing.T) {
		t.Parallel()
		opts := mustStruct(t, map[string]any{"unknown": "x"})
		_, err := bicepparse.Parse(
			context.Background(),
			contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": ""}, opts),
		)
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("non-string location rejected", func(t *testing.T) {
		t.Parallel()
		opts := mustStruct(t, map[string]any{"location": 123})
		_, err := bicepparse.Parse(
			context.Background(),
			contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": ""}, opts),
		)
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("non-scalar parameter rejected", func(t *testing.T) {
		t.Parallel()
		opts := mustStruct(t, map[string]any{"parameters": map[string]any{"sizes": []any{"a"}}})
		_, err := bicepparse.Parse(
			context.Background(),
			contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": ""}, opts),
		)
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("options override param file and default and set resourceGroup location", func(t *testing.T) {
		t.Parallel()
		mainBicep := `
param vmSize string = 'Standard_B1s'
param tier string = 'Standard'
resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'app-vm'
  location: resourceGroup().location
  properties: {
    hardwareProfile: {
      vmSize: vmSize
    }
  }
}
`
		paramsBicep := `
using './main.bicep'
param vmSize = 'Standard_D2s_v3'
`
		opts := mustStruct(t, map[string]any{
			"location": "westus2",
			"parameters": map[string]any{
				"vmSize": "Standard_D4s_v5",
			},
		})
		resp, err := bicepparse.Parse(context.Background(), contentReq(bicepparse.FormatBicep, map[string]string{
			"main.bicep":      mainBicep,
			"main.bicepparam": paramsBicep,
		}, opts))
		require.NoError(t, err)
		require.Len(t, resp.GetResources(), 1)
		res := resp.GetResources()[0].GetResource()
		assert.Equal(t, "azure-native:compute:VirtualMachine", res.GetResourceType())
		assert.Equal(t, "westus2", res.GetRegion())
		assert.Equal(t, "Standard_D4s_v5", res.GetSku())
	})
}

func TestParse_PathMode_FiltersMarkersAndCountsBytes(t *testing.T) {
	t.Parallel()

	t.Run("ignores unrelated json files under arm path mode", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		tmpl := `{
  "$schema": "https://schema.management.azure.com/schemas/2019-04-01/deploymentTemplate.json#",
  "contentVersion": "1.0.0.0",
  "parameters": {
    "skuName": { "type": "string", "defaultValue": "Standard_B1s" }
  },
  "resources": [
    {
      "type": "Microsoft.Compute/virtualMachines",
      "apiVersion": "2024-07-01",
      "name": "vm1",
      "location": "eastus",
      "properties": {
        "hardwareProfile": { "vmSize": "[parameters('skuName')]" }
      }
    }
  ]
}`
		params := `{
  "$schema": "https://schema.management.azure.com/schemas/2019-04-01/deploymentParameters.json#",
  "contentVersion": "1.0.0.0",
  "parameters": {
    "skuName": { "value": "Standard_D2s_v3" }
  }
}`
		require.NoError(t, os.WriteFile(filepath.Join(dir, "template.json"), []byte(tmpl), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "template.parameters.json"), []byte(params), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"unrelated"}`), 0o600))

		resp, err := bicepparse.Parse(context.Background(), &finfocusv1.ParseRequest{
			Format: bicepparse.FormatARM,
			Input:  &finfocusv1.ParseRequest_RootPath{RootPath: dir},
		})
		require.NoError(t, err)
		require.Len(t, resp.GetResources(), 1)
		assert.Equal(t, "Standard_D2s_v3", resp.GetResources()[0].GetResource().GetSku())
		assert.Equal(t, "eastus", resp.GetResources()[0].GetResource().GetRegion())
	})

	t.Run("unrelated json counts toward byte cap", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		big := `{"pad":"` + strings.Repeat("a", int(bicepparse.DefaultMaxInputBytes)) + `"}`
		require.NoError(t, os.WriteFile(filepath.Join(dir, "package.json"), []byte(big), 0o600))
		_, err := bicepparse.Parse(context.Background(), &finfocusv1.ParseRequest{
			Format: bicepparse.FormatARM,
			Input:  &finfocusv1.ParseRequest_RootPath{RootPath: dir},
		})
		require.Error(t, err)
		assert.Equal(t, codes.ResourceExhausted, status.Code(err))
	})
}

func TestParse_UntrustedPathsAndSymlinks_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	t.Run("traversal path in files rejected", func(t *testing.T) {
		t.Parallel()
		_, err := bicepparse.Parse(context.Background(), contentReq(bicepparse.FormatBicep, map[string]string{
			"../escape.bicep": "",
		}, nil))
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})

	t.Run("escaping symlink in root_path rejected", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		outside := filepath.Join(t.TempDir(), "secret.bicep")
		require.NoError(t, os.WriteFile(outside, []byte("// secret"), 0o600))
		if err := os.Symlink(outside, filepath.Join(dir, "link.bicep")); err != nil {
			t.Skip("symlinks unavailable")
		}
		_, err := bicepparse.Parse(context.Background(), &finfocusv1.ParseRequest{
			Format: bicepparse.FormatBicep,
			Input:  &finfocusv1.ParseRequest_RootPath{RootPath: dir},
		})
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})
}

func TestARMLoader_V1V2CommentsAndExprs_ParsesIntoAST(t *testing.T) {
	t.Parallel()

	tmpl := `{
  // ARM languageVersion 2.0 template with symbolic names and expressions.
  "$schema": "https://schema.management.azure.com/schemas/2019-04-01/deploymentTemplate.json#",
  "languageVersion": "2.0",
  "contentVersion": "1.0.0.0",
  "parameters": {
    "prefix": { "type": "string", "defaultValue": "web" }
  },
  "variables": {
    "size": "[concat('Standard_', 'B2s')]"
  },
  "resources": {
    "appVm": {
      "type": "Microsoft.Compute/virtualMachines",
      "apiVersion": "2024-07-01",
      "name": "[format('{0}-vm', parameters('prefix'))]",
      "location": "eastus",
      "properties": {
        "hardwareProfile": {
          "vmSize": "[variables('size')]"
        }
      }
    }
  }
}`
	resp, err := bicepparse.Parse(
		context.Background(),
		contentReq(bicepparse.FormatARM, map[string]string{"main.json": tmpl}, nil),
	)
	require.NoError(t, err)
	require.Len(t, resp.GetResources(), 1)
	assert.Equal(t, "appVm", resp.GetResources()[0].GetSourceId())
	assert.Equal(t, "Standard_B2s", resp.GetResources()[0].GetResource().GetSku())
}

func TestBicepParser_DeclarationsInterpAndErrors_ParsesAndReportsLines(t *testing.T) {
	t.Parallel()

	t.Run("parses interp multiline decorators and skips targetScope/output", func(t *testing.T) {
		t.Parallel()
		src := `
targetScope = 'resourceGroup'
@description('VM name prefix')
param prefix string = 'fin'
@secure()
param adminPass string = 'super-secret'
var vmName = '${prefix}-vm'
var desc = '''
multi
line
'''
resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: vmName
  location: 'eastus'
  properties: {
    hardwareProfile: {
      vmSize: 'Standard_B1s'
    }
    osProfile: {
      adminPassword: adminPass
      customData: desc
    }
  }
}
output id string = vm.id
`
		resp, err := bicepparse.Parse(
			context.Background(),
			contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": src}, nil),
		)
		require.NoError(t, err)
		require.Len(t, resp.GetResources(), 1)
		attrs := resp.GetResources()[0].GetResource().GetAttributes().AsMap()
		assert.Equal(t, "fin-vm", attrs["name"])
		assert.NotContains(t, attrs, "osProfile") // redacted adminPassword and customData leave empty osProfile omitted
	})

	t.Run("syntax error includes line number", func(t *testing.T) {
		t.Parallel()
		src := "param a string = 'ok'\nresource bad 'Microsoft.Compute/disks@2024-03-02' = {\n"
		_, err := bicepparse.Parse(
			context.Background(),
			contentReq(bicepparse.FormatBicep, map[string]string{"bad.bicep": src}, nil),
		)
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.Contains(t, err.Error(), "bad.bicep:2:")
	})
}

func TestParse_ConditionsAndExisting_FilterAndWarn(t *testing.T) {
	t.Parallel()

	src := `
param deployDisk bool = false
param maybe bool
resource existingVnet 'Microsoft.Network/virtualNetworks@2024-05-01' existing = {
  name: 'vnet-existing'
}
resource skippedDisk 'Microsoft.Compute/disks@2024-03-02' = if (deployDisk) {
  name: 'disk-off'
  location: 'eastus'
  sku: { name: 'Standard_LRS' }
}
resource unknownDisk 'Microsoft.Compute/disks@2024-03-02' = if (maybe) {
  name: 'disk-maybe'
  location: 'eastus'
  sku: { name: 'Standard_LRS' }
}
`
	resp, err := bicepparse.Parse(
		context.Background(),
		contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": src}, nil),
	)
	require.NoError(t, err)
	require.Len(t, resp.GetResources(), 1)
	assert.Equal(t, "unknownDisk", resp.GetResources()[0].GetSourceId())

	codesBySource := map[string]string{}
	for _, w := range resp.GetWarnings() {
		codesBySource[w.GetSourceId()] = w.GetCode()
	}
	assert.Equal(t, bicepparse.WarningResourceSkipped, codesBySource["skippedDisk"])
	assert.Equal(t, bicepparse.WarningConditionUnresolved, codesBySource["unknownDisk"])
	assert.NotContains(t, codesBySource, "existingVnet")
}

func TestParse_UnknownExpressions_OmittedAndListedSorted(t *testing.T) {
	t.Parallel()

	src := `{
  "$schema": "https://schema.management.azure.com/schemas/2019-04-01/deploymentTemplate.json#",
  "contentVersion": "1.0.0.0",
  "resources": [
    {
      "type": "Microsoft.Compute/virtualMachines",
      "apiVersion": "2024-07-01",
      "name": "vm1",
      "location": "eastus",
      "properties": {
        "zebra": "[listKeys('id', '2023-01-01').key]",
        "alpha": "[reference('other').prop]",
        "hardwareProfile": { "vmSize": "Standard_B1s" }
      }
    }
  ]
}`
	resp, err := bicepparse.Parse(
		context.Background(),
		contentReq(bicepparse.FormatARM, map[string]string{"main.json": src}, nil),
	)
	require.NoError(t, err)
	require.Len(t, resp.GetResources(), 1)
	pr := resp.GetResources()[0]
	assert.Equal(t, []string{"alpha", "zebra"}, pr.GetUnknownProperties())
	attrs := pr.GetResource().GetAttributes().AsMap()
	assert.NotContains(t, attrs, "alpha")
	assert.NotContains(t, attrs, "zebra")
}

func TestParse_LoopsAndEvaluationBudgets_BoundedAndDeterministic(t *testing.T) {
	t.Parallel()

	t.Run("bicep for loop deterministic", func(t *testing.T) {
		t.Parallel()
		src := `
var names = ['a', 'b']
resource disks 'Microsoft.Compute/disks@2024-03-02' = [for n in names: {
  name: 'disk-${n}'
  location: 'eastus'
  sku: { name: 'Standard_LRS' }
  properties: { diskSizeGB: 128 }
}]
`
		req := contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": src}, nil)
		r1, err := bicepparse.Parse(context.Background(), req)
		require.NoError(t, err)
		r2, err := bicepparse.Parse(context.Background(), req)
		require.NoError(t, err)
		assert.True(t, proto.Equal(r1, r2))
		require.Len(t, r1.GetResources(), 2)
		assert.Equal(t, "disks[0]", r1.GetResources()[0].GetSourceId())
		assert.Equal(t, "disks[1]", r1.GetResources()[1].GetSourceId())
	})

	t.Run("arm copy count over limit rejected", func(t *testing.T) {
		t.Parallel()
		src := `{
  "$schema": "https://schema.management.azure.com/schemas/2019-04-01/deploymentTemplate.json#",
  "contentVersion": "1.0.0.0",
  "resources": [
    {
      "type": "Microsoft.Compute/disks",
      "apiVersion": "2024-03-02",
      "name": "d",
      "location": "eastus",
      "copy": { "name": "c", "count": 300 },
      "sku": { "name": "Standard_LRS" }
    }
  ]
}`
		_, err := bicepparse.Parse(
			context.Background(),
			contentReq(bicepparse.FormatARM, map[string]string{"main.json": src}, nil),
		)
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	})
}

func TestParse_LocalBicepModules_ExpandsWithScopedParameters(t *testing.T) {
	t.Parallel()

	mainBicep := `
module vmMod './modules/vm.bicep' = {
  name: 'vmDeploy'
  params: {
    size: 'Standard_D2s_v3'
  }
}
`
	vmModule := `
param size string = 'Standard_B1s'
resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'mod-vm'
  location: resourceGroup().location
  properties: {
    hardwareProfile: { vmSize: size }
  }
}
`
	opts := mustStruct(t, map[string]any{"location": "eastus"})
	resp, err := bicepparse.Parse(context.Background(), contentReq(bicepparse.FormatBicep, map[string]string{
		"main.bicep":       mainBicep,
		"modules/vm.bicep": vmModule,
	}, opts))
	require.NoError(t, err)
	// modules/vm.bicep must not be emitted twice as a standalone root.
	require.Len(t, resp.GetResources(), 1)
	assert.Equal(t, "vmMod/vm", resp.GetResources()[0].GetSourceId())
	assert.Equal(t, "Standard_D2s_v3", resp.GetResources()[0].GetResource().GetSku())
	assert.Equal(t, "eastus", resp.GetResources()[0].GetResource().GetRegion())
}

func TestParse_ExternalModulesAndLinkedDeployments_EmitsWarning(t *testing.T) {
	t.Parallel()

	t.Run("external bicep registry module emits module_skipped", func(t *testing.T) {
		t.Parallel()
		src := `
module kv 'br/public:avm/res/key-vault/vault:0.9.0' = {
  name: 'kv'
  params: {}
}
`
		resp, err := bicepparse.Parse(
			context.Background(),
			contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": src}, nil),
		)
		require.NoError(t, err)
		assert.Empty(t, resp.GetResources())
		require.Len(t, resp.GetWarnings(), 1)
		assert.Equal(t, bicepparse.WarningModuleSkipped, resp.GetWarnings()[0].GetCode())
		assert.Equal(t, "kv", resp.GetWarnings()[0].GetSourceId())
	})

	t.Run("linked ARM deployment emits nested_deployment_skipped", func(t *testing.T) {
		t.Parallel()
		src := `{
  "$schema": "https://schema.management.azure.com/schemas/2019-04-01/deploymentTemplate.json#",
  "contentVersion": "1.0.0.0",
  "resources": [
    {
      "type": "Microsoft.Resources/deployments",
      "apiVersion": "2022-09-01",
      "name": "linked",
      "properties": {
        "mode": "Incremental",
        "templateLink": { "uri": "https://example.com/nested.json" }
      }
    }
  ]
}`
		resp, err := bicepparse.Parse(
			context.Background(),
			contentReq(bicepparse.FormatARM, map[string]string{"main.json": src}, nil),
		)
		require.NoError(t, err)
		assert.Empty(t, resp.GetResources())
		require.Len(t, resp.GetWarnings(), 1)
		assert.Equal(t, bicepparse.WarningNestedDeploymentSkipped, resp.GetWarnings()[0].GetCode())
	})
}

func TestParse_ModuleCycleOrDepthExceeded_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	a := `module b './b.bicep' = { name: 'b' params: {} }`
	b := `module a './a.bicep' = { name: 'a' params: {} }`
	_, err := bicepparse.Parse(context.Background(), contentReq(bicepparse.FormatBicep, map[string]string{
		"a.bicep": a,
		"b.bicep": b,
	}, nil))
	require.Error(t, err)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.Contains(t, err.Error(), "cyclic module")
}

func TestParse_ChildResources_InheritParentLocation(t *testing.T) {
	t.Parallel()

	src := `
resource sqlServer 'Microsoft.Sql/servers@2023-08-01-preview' = {
  name: 'srv'
  location: 'eastus'
  resource db 'databases@2023-08-01-preview' = {
    name: 'appdb'
    sku: { name: 'GP_Gen5', tier: 'GeneralPurpose', capacity: 2 }
    properties: { maxSizeBytes: 10737418240 }
  }
}
resource site 'Microsoft.Web/sites@2023-12-01' = {
  name: 'plain-site'
  location: 'eastus'
  kind: 'app,linux'
}
`
	resp, err := bicepparse.Parse(
		context.Background(),
		contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": src}, nil),
	)
	require.NoError(t, err)
	var dbFound bool
	for _, pr := range resp.GetResources() {
		if pr.GetResource().GetResourceType() == "azure-native:sql:Database" {
			dbFound = true
			assert.Equal(t, "eastus", pr.GetResource().GetRegion())
		}
	}
	assert.True(t, dbFound, "expected child sql database to be emitted")

	var siteSkipped bool
	for _, w := range resp.GetWarnings() {
		if w.GetSourceId() == "site" && w.GetCode() == bicepparse.WarningResourceSkipped {
			siteSkipped = true
		}
	}
	assert.True(t, siteSkipped, "expected non-function site to be skipped with resource_skipped")
}

func TestParse_MissingRegion_RequiredOnlyForRegionalPricedResources(t *testing.T) {
	t.Parallel()

	t.Run("regional priced VM without location fails", func(t *testing.T) {
		t.Parallel()
		src := `
resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'vm1'
  location: resourceGroup().location
  properties: { hardwareProfile: { vmSize: 'Standard_B1s' } }
}
`
		_, err := bicepparse.Parse(
			context.Background(),
			contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": src}, nil),
		)
		require.Error(t, err)
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
		assert.Contains(t, err.Error(), "location")
	})

	t.Run("zero-cost resource without location succeeds", func(t *testing.T) {
		t.Parallel()
		src := `
resource vnet 'Microsoft.Network/virtualNetworks@2024-05-01' = {
  name: 'vnet1'
  location: resourceGroup().location
}
`
		resp, err := bicepparse.Parse(
			context.Background(),
			contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": src}, nil),
		)
		require.NoError(t, err)
		require.Len(t, resp.GetResources(), 1)
		assert.Equal(t, "azure-native:network:VirtualNetwork", resp.GetResources()[0].GetResource().GetResourceType())
	})
}

func TestParseMetadata_MatchesAdvertisedLimits(t *testing.T) {
	t.Parallel()
	meta := bicepparse.ParseMetadata()
	assert.Equal(t, "bicep,arm", meta["parse_formats"])
	assert.Equal(t, "content,path", meta["parse_input_modes"])
	assert.Equal(t, "1048576", meta["parse_max_input_bytes"])
}
