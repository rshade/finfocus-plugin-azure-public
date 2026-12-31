package bicepparse_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/pkg/bicepparse"
)

const sizedVM = `
param size string = 'Standard_B1s'
resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'v'
  location: 'eastus'
  properties: { hardwareProfile: { vmSize: size } }
}
`

func parseContent(
	t *testing.T, format string, files map[string]string, opts map[string]any,
) (*finfocusv1.ParseResponse, error) {
	t.Helper()
	return bicepparse.Parse(context.Background(), contentReq(format, files, mustStruct(t, opts)))
}

func parseBicep(t *testing.T, src string) *finfocusv1.ParseResponse {
	t.Helper()
	resp, err := parseContent(t, bicepparse.FormatBicep, map[string]string{"main.bicep": src}, nil)
	require.NoError(t, err)
	return resp
}

func parseARM(t *testing.T, sections, resources string) *finfocusv1.ParseResponse {
	t.Helper()
	resp, err := parseContent(t, bicepparse.FormatARM,
		map[string]string{"main.json": armTemplate(sections, resources)}, nil)
	require.NoError(t, err)
	return resp
}

func armTemplate(sections, resources string) string {
	return `{"$schema":"https://schema.management.azure.com/schemas/2019-04-01/deploymentTemplate.json#",` +
		sections + `"resources":` + resources + `}`
}

// skus maps each source_id to its descriptor SKU.
func skus(resp *finfocusv1.ParseResponse) map[string]string {
	out := make(map[string]string, len(resp.GetResources()))
	for _, r := range resp.GetResources() {
		out[r.GetSourceId()] = r.GetResource().GetSku()
	}
	return out
}

func warningCodes(resp *finfocusv1.ParseResponse) map[string]string {
	out := make(map[string]string, len(resp.GetWarnings()))
	for _, w := range resp.GetWarnings() {
		out[w.GetSourceId()] = w.GetCode()
	}
	return out
}

func TestParse_ModuleLoops_ExpandEveryInstanceWithItsParameters(t *testing.T) {
	t.Parallel()

	resp, err := parseContent(t, bicepparse.FormatBicep, map[string]string{
		"main.bicep": `
var sizes = ['Standard_D2s_v5', 'skip', 'Standard_D4s_v5']
module m './vm.bicep' = [for (s, i) in sizes: if (s != 'skip') {
  name: 'vm-${i}'
  params: { size: s }
}]
`,
		"vm.bicep": sizedVM,
	}, nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"m[0]/vm": "Standard_D2s_v5",
		"m[2]/vm": "Standard_D4s_v5",
	}, skus(resp))
	assert.Equal(t, bicepparse.WarningResourceSkipped, warningCodes(resp)["m[1]"])
}

func TestParse_UnresolvedLoops_WarnInsteadOfCountingOnceSilently(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
param n int
resource d 'Microsoft.Compute/disks@2024-03-02' = [for i in range(0, n): {
  name: 'd${i}'
  location: 'eastus'
  sku: { name: 'Standard_LRS' }
}]
`)
	assert.Len(t, resp.GetResources(), 1)
	assert.Equal(t, bicepparse.WarningLoopUnresolved, warningCodes(resp)["d"])

	resp = parseARM(
		t,
		`"parameters":{"n":{"type":"int"}},`,
		`[{"type":"Microsoft.Compute/disks","name":"d","location":"eastus","copy":{"name":"c","count":"[parameters('n')]"}}]`,
	)
	assert.Equal(t, bicepparse.WarningLoopUnresolved, warningCodes(resp)["d"])
}

func TestParse_InvalidLoopCounts_ReturnInvalidArgument(t *testing.T) {
	t.Parallel()

	for name, file := range map[string]struct{ format, path, src string }{
		"range over cap": {bicepparse.FormatBicep, "main.bicep", `
resource d 'Microsoft.Compute/disks@2024-03-02' = [for i in range(0, 300): { name: 'd${i}', location: 'eastus' }]
`},
		"negative copy count": {bicepparse.FormatARM, "main.json", armTemplate("",
			`[{"type":"Microsoft.Compute/disks","name":"d","location":"eastus","copy":{"name":"c","count":-1}}]`)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := parseContent(t, file.format, map[string]string{file.path: file.src}, nil)
			assert.Equal(t, codes.InvalidArgument, status.Code(err), "%v", err)
		})
	}
}

func TestParse_CopyIndexAndCopyBlocks_Expand(t *testing.T) {
	t.Parallel()

	resp := parseARM(
		t,
		`"variables":{"skus":["Standard_LRS","Premium_LRS"],"copy":[{"name":"names","count":2,"input":"[concat('n', copyIndex('names', 1))]"}]},`,
		`[{"type":"Microsoft.Compute/disks","name":"d","location":"eastus","copy":{"name":"c","count":2},
		   "sku":{"name":"[variables('skus')[copyIndex()]]"},"properties":{"label":"[variables('names')[copyIndex('c')]]"}},
		  {"type":"Microsoft.ContainerService/managedClusters","name":"k","location":"eastus",
		   "properties":{"copy":[{"name":"agentPoolProfiles","count":2,"input":{"name":"[concat('p', copyIndex('agentPoolProfiles'))]","vmSize":"Standard_D4s_v5"}}]}}]`,
	)
	assert.Equal(t, map[string]string{"d[0]": "Standard_LRS", "d[1]": "Premium_LRS", "k": ""}, skus(resp))
	assert.Equal(t, "n2", resp.GetResources()[1].GetResource().GetAttributes().AsMap()["label"])
	assert.Equal(t, []any{
		map[string]any{"name": "p0", "vmSize": "Standard_D4s_v5"},
		map[string]any{"name": "p1", "vmSize": "Standard_D4s_v5"},
	}, resp.GetResources()[2].GetResource().GetAttributes().AsMap()["agentPoolProfiles"])
}

func TestParse_UnresolvedParameterValues_NeverFallBackToDefaults(t *testing.T) {
	t.Parallel()

	for name, files := range map[string]map[string]string{
		"module params": {
			"main.bicep": "param s string\nmodule m './vm.bicep' = { name: 'm', params: { size: s } }\n",
			"vm.bicep":   sizedVM,
		},
		"parameter file": {
			"vm.bicep":      sizedVM,
			"vm.bicepparam": "using './vm.bicep'\nparam size = readEnvironmentVariable('SIZE')\n",
		},
		"variable object": {
			"main.bicep": `
param s string
var hardware = { vmSize: s }
resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'v'
  location: 'eastus'
  properties: { hardwareProfile: hardware }
}
`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			resp, err := parseContent(t, bicepparse.FormatBicep, files, nil)
			require.NoError(t, err)
			require.Len(t, resp.GetResources(), 1)
			assert.Empty(t, resp.GetResources()[0].GetResource().GetSku())
			assert.Equal(t, []string{"hardwareProfile.vmSize"}, resp.GetResources()[0].GetUnknownProperties())
		})
	}
}

func TestParse_ParameterFiles_ResolveVariablesAndWarnWhenUnused(t *testing.T) {
	t.Parallel()

	resp, err := parseContent(t, bicepparse.FormatBicep, map[string]string{
		"vm.bicep":        sizedVM,
		"vm.bicepparam":   "using './vm.bicep'\nvar family = 'D8s'\nparam size = 'Standard_${family}_v5'\n",
		"lost.bicepparam": "using './missing.bicep'\nparam size = 'Standard_D2s_v5'\n",
		"none.bicepparam": "using none\nparam size = 'Standard_D2s_v5'\n",
	}, nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"vm": "Standard_D8s_v5"}, skus(resp))
	require.Len(t, resp.GetWarnings(), 2)
	for _, w := range resp.GetWarnings() {
		assert.Equal(t, bicepparse.WarningParametersSkipped, w.GetCode())
	}
}

func TestParse_StringOptions_CoerceToDeclaredType(t *testing.T) {
	t.Parallel()

	src := map[string]string{"main.bicep": `
param n int = 1
param on bool = true
resource d 'Microsoft.Compute/disks@2024-03-02' = [for i in range(0, n): { name: 'd${i}', location: 'eastus' }]
resource e 'Microsoft.Compute/disks@2024-03-02' = if (on) { name: 'e', location: 'eastus' }
`}
	resp, err := parseContent(t, bicepparse.FormatBicep, src,
		map[string]any{"parameters": map[string]any{"n": "3", "on": "false"}})
	require.NoError(t, err)
	assert.Len(t, resp.GetResources(), 3)
	assert.Equal(t, bicepparse.WarningResourceSkipped, warningCodes(resp)["e"])

	_, err = parseContent(t, bicepparse.FormatBicep, src,
		map[string]any{"parameters": map[string]any{"n": "many"}})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = parseContent(t, bicepparse.FormatBicep, src,
		map[string]any{"parameters": map[string]any{"n": 1e20}})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	resp, err = parseContent(t, bicepparse.FormatBicep, src,
		map[string]any{"parameters": map[string]any{"typo": "3"}})
	require.NoError(t, err)
	assert.Contains(t, warningCodes(resp), "options.parameters.typo")
}

func TestParse_NestedDeployments_UseTheirExpressionScope(t *testing.T) {
	t.Parallel()

	const outer = `"parameters":{"size":{"type":"string","defaultValue":"Standard_B1s"}},`
	nested := func(scope string) string {
		return `[{"type":"Microsoft.Resources/deployments","name":"n","properties":{` + scope +
			`"parameters":{"size":{"value":"Standard_D4s_v5"},"on":{"value":false}},
			"template":{"parameters":{"size":{"type":"string"},"on":{"type":"bool"}},"resources":[
			 {"type":"Microsoft.Compute/virtualMachineScaleSets","name":"v","location":"eastus","copy":{"name":"c","count":2},
			  "sku":{"name":"[parameters('size')]","capacity":3}},
			 {"type":"Microsoft.Compute/disks","name":"off","location":"eastus","condition":"[parameters('on')]"}]}}}]`
	}

	resp := parseARM(t, outer, nested(`"expressionEvaluationOptions":{"scope":"inner"},`))
	assert.Equal(t, map[string]string{"n/v[0]": "Standard_D4s_v5", "n/v[1]": "Standard_D4s_v5"}, skus(resp))
	assert.Equal(t, bicepparse.WarningResourceSkipped, warningCodes(resp)["n/off"])
	assert.Equal(t, map[string]any{"name": "Standard_D4s_v5", "capacity": 3.0},
		resp.GetResources()[0].GetResource().GetAttributes().AsMap()["sku"])

	resp = parseARM(t, outer, nested(""))
	assert.Equal(t, "Standard_B1s", skus(resp)["n/v[0]"])
}

func TestParse_ExistingParents_KeepTheirChildren(t *testing.T) {
	t.Parallel()

	src := `
resource srv 'Microsoft.Sql/servers@2023-08-01-preview' existing = {
  name: 'srv'
  resource nested 'databases' = { name: 'a', sku: { name: 'GP_Gen5', capacity: 2 } }
}
resource byParent 'Microsoft.Sql/servers/databases@2023-08-01-preview' = [for n in ['b']: {
  parent: srv
  name: n
  sku: { name: 'GP_Gen5', capacity: 2 }
}]
`
	resp, err := parseContent(t, bicepparse.FormatBicep, map[string]string{"main.bicep": src},
		map[string]any{"location": "westus2"})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"srv/nested": "GP_Gen5", "byParent[0]": "GP_Gen5"}, skus(resp))
	for _, r := range resp.GetResources() {
		assert.Equal(t, "westus2", r.GetResource().GetRegion())
	}
}

func TestParse_ParentReferences_ResolveLocation(t *testing.T) {
	t.Parallel()

	t.Run("indexed parent in a loop", func(t *testing.T) {
		t.Parallel()
		resp := parseBicep(t, `
var regions = ['eastus', 'westus2']
resource srv 'Microsoft.Sql/servers@2023-08-01-preview' = [for r in regions: { name: 'srv-${r}', location: r }]
resource db 'Microsoft.Sql/servers/databases@2023-08-01-preview' = [for (r, i) in regions: {
  parent: srv[i]
  name: 'db'
  sku: { name: 'GP_Gen5', capacity: 2 }
}]
`)
		require.Len(t, resp.GetResources(), 2)
		assert.Equal(t, "eastus", resp.GetResources()[0].GetResource().GetRegion())
		assert.Equal(t, "westus2", resp.GetResources()[1].GetResource().GetRegion())
	})

	t.Run("ARM sibling parent matched by name", func(t *testing.T) {
		t.Parallel()
		resp := parseARM(t, "", `[{"type":"Microsoft.Sql/servers","name":"a","location":"eastus"},
			{"type":"Microsoft.Sql/servers","name":"b","location":"westus2"},
			{"type":"Microsoft.Sql/servers/databases","name":"b/db","sku":{"name":"GP_Gen5","capacity":2}}]`)
		require.Len(t, resp.GetResources(), 1)
		assert.Equal(t, "westus2", resp.GetResources()[0].GetResource().GetRegion())
	})

	t.Run("module scoped to a declared resource group", func(t *testing.T) {
		t.Parallel()
		resp, err := parseContent(t, bicepparse.FormatBicep, map[string]string{
			"main.bicep": `
targetScope = 'subscription'
resource rg 'Microsoft.Resources/resourceGroups@2024-03-01' = { name: 'rg', location: 'northeurope' }
module m './d.bicep' = { scope: rg, name: 'm' }
`,
			"d.bicep": "resource d 'Microsoft.Compute/disks@2024-03-02' = { name: 'd', location: resourceGroup().location }\n",
		}, map[string]any{"location": "eastus"})
		require.NoError(t, err)
		require.Len(t, resp.GetResources(), 2)
		assert.Equal(t, "northeurope", resp.GetResources()[1].GetResource().GetRegion())
	})
}

func TestParse_UnknownsInsideLists_KeepTheListAndWarn(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
param subnet string
resource aks 'Microsoft.ContainerService/managedClusters@2024-09-01' = {
  name: 'aks'
  location: 'eastus'
  zones: ['1', subnet]
  properties: { agentPoolProfiles: [{ name: 'p', count: 3, vmSize: 'Standard_D4s_v5', vnetSubnetID: subnet }] }
}
`)
	require.Len(t, resp.GetResources(), 1)
	attrs := resp.GetResources()[0].GetResource().GetAttributes().AsMap()
	assert.Equal(t, []any{map[string]any{"name": "p", "count": 3.0, "vmSize": "Standard_D4s_v5"}},
		attrs["agentPoolProfiles"])
	assert.Equal(t, []string{"zones"}, resp.GetResources()[0].GetUnknownProperties())
	require.Len(t, resp.GetWarnings(), 1)
	assert.Equal(t, bicepparse.WarningPropertyUnresolved, resp.GetWarnings()[0].GetCode())
	assert.Contains(t, resp.GetWarnings()[0].GetMessage(), "agentPoolProfiles[0].vnetSubnetID")
}

func TestParse_NullHandling_SeparatesNullFromUnknown(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
param unset string?
param required object
resource a 'Microsoft.Compute/disks@2024-03-02' = { name: unset ?? 'fallback', location: 'eastus' }
resource b 'Microsoft.Compute/disks@2024-03-02' = { name: required.?name ?? 'fallback', location: 'eastus' }
resource c 'Microsoft.Compute/disks@2024-03-02' = if (unset != null) { name: 'c', location: 'eastus' }
`)
	require.Len(t, resp.GetResources(), 2)
	assert.Equal(t, "fallback", resp.GetResources()[0].GetResource().GetAttributes().AsMap()["name"])
	assert.Equal(t, []string{"name"}, resp.GetResources()[1].GetUnknownProperties())
	assert.Equal(t, bicepparse.WarningResourceSkipped, warningCodes(resp)["c"])
}

func TestParse_BicepSyntaxForms_DoNotFailTheFile(t *testing.T) {
	t.Parallel()

	disk := "resource d 'Microsoft.Compute/disks@2024-03-02' = { name: 'd', location: 'eastus', sku: { name: sku } }\n"
	for name, tc := range map[string]struct{ src, sku string }{
		"pragma":          {"#disable-next-line no-unused-params\nvar sku = 'S'\n", "S"},
		"BOM":             {"\ufeffvar sku = 'S'\n", "S"},
		"multi-line ?:":   {"var sku = true\n  ? 'S'\n  : 'P'\n", "S"},
		"computed key":    {"var k = 'a'\nvar o = { '${k}b': 'S' }\nvar sku = o.ab\n", "S"},
		"union type":      {"@allowed(['S'])\nparam sku 'S' | 'P' = 'S'\ntype t =\n  | 'a'\n  | 'b'\n", "S"},
		"lambda":          {"var l = map([1], x => x + 1)\nvar m = reduce([1], 0, (a, b) => a + b)\nvar sku = 'S'\n", "S"},
		"object spread":   {"var base = { a: 'P', b: 1 }\nvar o = { ...base, a: 'S' }\nvar sku = o.a\n", "S"},
		"array spread":    {"var base = ['P']\nvar l = [...base, 'S']\nvar sku = l[1]\n", "S"},
		"typed var":       {"var sku string = 'S'\n", "S"},
		"generic type":    {"param p resourceInput<'Microsoft.Compute/disks@2024-03-02'>\nvar sku = 'S'\n", "S"},
		"function decl":   {"func f(x string) string =>\n  '${x}!'\nvar sku = 'S'\n", "S"},
		"method call":     {"var k = other.listKeys().keys[0].value\nvar sku = 'S'\n", "S"},
		"unicode escape":  {`var sku = '\u{53}'` + "\n", "S"},
		"union function":  {"var o = union({ a: { x: 'P', y: 1 } }, { a: { x: 'S' } })\nvar sku = o.a.x\n", "S"},
		"intersection":    {"var sku = intersection(['P', 'S'], ['S', 'Q'])[0]\n", "S"},
		"items":           {"var sku = items({ b: 'P', a: 'S' })[0].value\n", "S"},
		"safe index":      {"var l = ['S']\nvar sku = l[?0]\n", "S"},
		"nested accessor": {"resource v 'Microsoft.Sql/servers@1' existing = {\n  name: 'v'\n  resource c 'databases' existing = { name: 'S' }\n}\nvar sku = v::c.name\n", "S"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, map[string]string{"d": tc.sku}, skus(parseBicep(t, tc.src+disk)))
		})
	}
}

func TestParse_NestedChildInResourceLoop_EmitsPerInstance(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
resource srv 'Microsoft.Sql/servers@2023-08-01-preview' = [for r in ['eastus', 'westus2']: {
  name: 'srv-${r}'
  location: r
  resource db 'databases' = { name: 'db', sku: { name: 'GP_Gen5', capacity: 2 } }
}]
`)
	assert.Equal(t, map[string]string{"srv[0]/db": "GP_Gen5", "srv[1]/db": "GP_Gen5"}, skus(resp))
	assert.Equal(t, "westus2", resp.GetResources()[1].GetResource().GetRegion())
}

func TestParse_DuplicateARMNames_GetUniqueSourceIDs(t *testing.T) {
	t.Parallel()

	resp := parseARM(
		t,
		"",
		`[{"type":"Microsoft.Web/serverfarms","name":"web","location":"eastus","sku":{"name":"P1v3"}},
		{"type":"Microsoft.Web/sites","name":"web","location":"eastus","kind":"functionapp"}]`,
	)
	assert.Equal(t, map[string]string{"web": "P1v3", "web#2": ""}, skus(resp))
}

func TestParse_UnrelatedJSON_IgnoredUnlessItLooksLikeATemplate(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"main.json":     armTemplate("", `[{"type":"Microsoft.Compute/disks","name":"d","location":"eastus"}]`),
		"tsconfig.json": `{"a":[1,],}`,
		"empty.json":    "",
	}
	resp, err := parseContent(t, bicepparse.FormatARM, files, nil)
	require.NoError(t, err)
	assert.Len(t, resp.GetResources(), 1)

	for name, broken := range map[string]string{
		"bad template":         strings.TrimSuffix(files["main.json"], "}"),
		"unterminated comment": files["main.json"] + "/* open",
	} {
		_, err = parseContent(t, bicepparse.FormatARM,
			map[string]string{"main.json": files["main.json"], "broken.json": broken}, nil)
		assert.Equal(t, codes.InvalidArgument, status.Code(err), name)
	}
}

func TestParse_ModuleGraph_DetachedCycleRejectedAndModuleParamsNotDoubled(t *testing.T) {
	t.Parallel()

	_, err := parseContent(t, bicepparse.FormatBicep, map[string]string{
		"main.bicep": sizedVM,
		"a.bicep":    "module b './b.bicep' = { name: 'b' }\n",
		"b.bicep":    "module a './a.bicep' = { name: 'a' }\n",
	}, nil)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	resp, err := parseContent(t, bicepparse.FormatBicep, map[string]string{
		"main.bicep":    "module m './vm.bicep' = { name: 'm' }\n",
		"vm.bicep":      sizedVM,
		"vm.bicepparam": "using './vm.bicep'\nparam size = 'Standard_D4s_v5'\n",
	}, nil)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"m/vm": "Standard_B1s"}, skus(resp))
	assert.Equal(t, bicepparse.WarningParametersSkipped, warningCodes(resp)["vm.bicepparam"])
}

func TestParse_ModuleDepthOverCap_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	files := map[string]string{fmt.Sprintf("m%d.bicep", bicepparse.MaxModuleDepth+1): ""}
	for i := range bicepparse.MaxModuleDepth + 1 {
		files[fmt.Sprintf("m%d.bicep", i)] = fmt.Sprintf("module m './m%d.bicep' = { name: 'm' }\n", i+1)
	}
	_, err := parseContent(t, bicepparse.FormatBicep, files, nil)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.ErrorContains(t, err, "depth")
}

func TestParse_HostileInput_IsBounded(t *testing.T) {
	t.Parallel()

	double := func(seed, step string, n int) string {
		var sb strings.Builder
		sb.WriteString("var v0 = " + seed + "\n")
		for i := 1; i <= n; i++ {
			sb.WriteString(
				strings.ReplaceAll(fmt.Sprintf("var v%d = ", i)+step, "PREV", fmt.Sprintf("v%d", i-1)) + "\n",
			)
		}
		return sb.String()
	}
	vnet := func(expr string) string {
		return "resource d 'Microsoft.Network/virtualNetworks@1' = { name: 'x', foo: " + expr + " }\n"
	}
	for name, tc := range map[string]struct {
		src  string
		want codes.Code
	}{
		"substring overflow": {vnet("substring('abc', 1, 9223372036854775807)"), codes.OK},
		"array doubling":     {double("[1, 2]", "concat(PREV, PREV)", 25) + vnet("length(v25)"), codes.ResourceExhausted},
		"object doubling":    {double("{ a: 'x' }", "{ a: PREV, b: PREV }", 25) + vnet("v25"), codes.ResourceExhausted},
		"replace growth": {
			vnet("replace('" + strings.Repeat("a", 20000) + "', 'a', '" + strings.Repeat("b", 20000) + "')"),
			codes.ResourceExhausted,
		},
		"join growth": {
			double("['', '']", "concat(PREV, PREV)", 10) + vnet("join(v10, '"+strings.Repeat("b", 20000)+"')"),
			codes.ResourceExhausted,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := parseContent(t, bicepparse.FormatBicep, map[string]string{"main.bicep": tc.src}, nil)
			assert.Equal(t, tc.want, status.Code(err), "%v", err)
		})
	}
}

func TestParse_NestedModuleLoops_StopAtStepBudget(t *testing.T) {
	t.Parallel()

	files := map[string]string{"m4.bicep": "resource v 'Microsoft.Network/virtualNetworks@1' = {}\n"}
	for i := range 4 {
		files[fmt.Sprintf("m%d.bicep", i)] = fmt.Sprintf("module m './m%d.bicep' = [for i in range(0, 256): {}]\n", i+1)
	}
	_, err := parseContent(t, bicepparse.FormatBicep, files, nil)
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
}

func TestParse_Secrets_RedactedThroughVariablesAndLists(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
var os = { computerName: 'c', adminPassword: 'LEAK1', customData: 'LEAK2' }
resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'v'
  location: 'eastus'
  properties: { osProfile: os, extras: [os] }
}
`)
	assert.NotContains(t, resp.String(), "LEAK")
	assert.Equal(t, map[string]any{"computerName": "c"},
		resp.GetResources()[0].GetResource().GetAttributes().AsMap()["osProfile"])
}

func TestParse_EmptyBlocks_SurviveForWindowsDetection(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'v'
  location: 'eastus'
  properties: { osProfile: { windowsConfiguration: {} } }
}
`)
	assert.Equal(t, map[string]any{"windowsConfiguration": map[string]any{}},
		resp.GetResources()[0].GetResource().GetAttributes().AsMap()["osProfile"])
}

func TestParse_OversizedAttributes_TrimmedWithWarning(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
resource v 'Microsoft.Network/virtualNetworks@2024-05-01' = {
  name: 'v'
  properties: { subnets: [`+strings.Repeat("{ name: 's', note: '"+strings.Repeat("x", 100)+"' }\n", 600)+`] }
}
`)
	require.Len(t, resp.GetResources(), 601)
	vnet := resp.GetResources()[0]
	assert.Equal(t, []string{"subnets"}, vnet.GetUnknownProperties())
	assert.NotContains(t, vnet.GetResource().GetAttributes().AsMap(), "subnets")
	assert.Equal(t, bicepparse.WarningAttributesTruncated, warningCodes(resp)["v"])
}

func TestParse_CloudTags_StayOutOfDescriptorTags(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
resource d 'Microsoft.Compute/disks@2024-03-02' = { name: 'd', location: 'eastus', tags: { priority: 'high' } }
`)
	res := resp.GetResources()[0].GetResource()
	assert.Empty(t, res.GetTags())
	assert.Equal(t, map[string]any{"priority": "high"}, res.GetAttributes().AsMap()["tags"])
}

func TestParse_PathModeSymlinks_EscapesRejectedAndAliasesCountedOnce(t *testing.T) {
	t.Parallel()

	parseDir := func(dir string) (*bicepparse.Result, error) {
		return bicepparse.ParseDir(context.Background(), bicepparse.FormatBicep, dir, bicepparse.Options{})
	}

	t.Run("escaping directory symlink", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		if err := os.Symlink(t.TempDir(), filepath.Join(dir, "modules")); err != nil {
			t.Skip("symlinks unavailable")
		}
		_, err := parseDir(dir)
		assert.ErrorIs(t, err, bicepparse.ErrInvalidInput)
	})

	t.Run("in-root alias", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "main.bicep"), []byte(sizedVM), 0o600))
		if err := os.Symlink("main.bicep", filepath.Join(dir, "alias.bicep")); err != nil {
			t.Skip("symlinks unavailable")
		}
		res, err := parseDir(dir)
		require.NoError(t, err)
		assert.Len(t, res.Resources, 1)
	})

	t.Run("module imported through an alias", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "vm.bicep"), []byte(sizedVM), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "main.bicep"),
			[]byte("module m './alias.bicep' = { params: { size: 'Standard_D4s_v5' } }\n"), 0o600))
		if err := os.Symlink("vm.bicep", filepath.Join(dir, "alias.bicep")); err != nil {
			t.Skip("symlinks unavailable")
		}
		res, err := parseDir(dir)
		require.NoError(t, err)
		require.Len(t, res.Resources, 1)
		assert.Equal(t, "m/vm", res.Resources[0].SourceID)
		assert.Equal(t, "Standard_D4s_v5", res.Resources[0].SKU)
	})

	t.Run("alias bytes counted once", func(t *testing.T) {
		t.Parallel()
		for _, alias := range []string{"alias.bicep", "zalias.bicep"} {
			dir := t.TempDir()
			padding := "//" + strings.Repeat("x", 600*1024) + "\n"
			require.NoError(t, os.WriteFile(filepath.Join(dir, "main.bicep"), []byte(padding+sizedVM), 0o600))
			if err := os.Symlink("main.bicep", filepath.Join(dir, alias)); err != nil {
				t.Skip("symlinks unavailable")
			}
			res, err := parseDir(dir)
			require.NoError(t, err)
			assert.Len(t, res.Resources, 1)
		}
	})

	t.Run("shared ARM parameter file", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		template := armTemplate(`"parameters":{"sku":{"type":"string","defaultValue":"Standard_LRS"}},`,
			`[{"type":"Microsoft.Compute/disks","name":"d","location":"eastus","sku":{"name":"[parameters('sku')]"}}]`)
		for name, content := range map[string]string{
			"a.json": template, "b.json": template,
			"a.parameters.json": `{"parameters":{"sku":{"value":"Premium_LRS"}}}`,
		} {
			require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
		}
		if err := os.Symlink("a.parameters.json", filepath.Join(dir, "b.parameters.json")); err != nil {
			t.Skip("symlinks unavailable")
		}
		res, err := bicepparse.ParseDir(context.Background(), bicepparse.FormatARM, dir, bicepparse.Options{})
		require.NoError(t, err)
		require.Len(t, res.Resources, 2)
		assert.Empty(t, res.Warnings)
		for _, r := range res.Resources {
			assert.Equal(t, "Premium_LRS", r.SKU, r.SourceID)
		}
	})
}

func TestParseDir_MissingRoot_KeepsCause(t *testing.T) {
	t.Parallel()

	_, err := bicepparse.ParseDir(context.Background(), bicepparse.FormatBicep,
		filepath.Join(t.TempDir(), "missing"), bicepparse.Options{})
	assert.True(t, errors.Is(err, bicepparse.ErrInvalidInput) && errors.Is(err, fs.ErrNotExist), "%v", err)
}

func TestParse_ARMEnvelopeType_StaysOutOfAttributes(t *testing.T) {
	t.Parallel()

	resp := parseARM(t, "", `[{"type":"Microsoft.Network/virtualNetworkGateways","apiVersion":"2024-05-01",
		"name":"g","location":"eastus","properties":{"gatewayType":"Vpn"}}]`)
	require.Len(t, resp.GetResources(), 1)
	attrs := resp.GetResources()[0].GetResource().GetAttributes().AsMap()
	assert.NotContains(t, attrs, "type")
	assert.NotContains(t, attrs, "apiVersion")
	assert.Equal(t, "Vpn", attrs["gatewayType"])
}

func TestParse_UnconditionalModuleFanOut_StopsAtStepBudget(t *testing.T) {
	t.Parallel()

	files := map[string]string{"m8.bicep": "param unused string = ''\n"}
	for i := range 8 {
		var sb strings.Builder
		for j := range 10 {
			fmt.Fprintf(&sb, "module m%d './m%d.bicep' = {}\n", j, i+1)
		}
		files[fmt.Sprintf("m%d.bicep", i)] = sb.String()
	}
	_, err := parseContent(t, bicepparse.FormatBicep, files, nil)
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
}

func TestParse_NestedSymbols_ResolveWithinTheirParent(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
resource first 'Microsoft.Sql/servers@2023-08-01-preview' = {
  name: 'first'
  location: 'eastus'
  resource db 'databases' = { name: 'one', sku: { name: 'GP_Gen5', capacity: 2 } }
  resource copy 'databases' = { name: db.name, sku: { name: 'GP_Gen5', capacity: 2 } }
}
resource second 'Microsoft.Sql/servers@2023-08-01-preview' = {
  name: 'second'
  location: 'westus2'
  resource db 'databases' = { name: 'two', sku: { name: 'GP_Gen5', capacity: 2 } }
}
resource disk 'Microsoft.Compute/disks@2024-03-02' = { name: first::db.name, location: 'eastus' }
`)
	names := make(map[string]any)
	for _, r := range resp.GetResources() {
		names[r.GetSourceId()] = r.GetResource().GetAttributes().AsMap()["name"]
	}
	assert.Equal(t, map[string]any{"first/db": "one", "first/copy": "one", "second/db": "two", "disk": "one"}, names)
}

func TestParse_ARMParentByName_IgnoresUnrelatedSibling(t *testing.T) {
	t.Parallel()

	const resources = `[{"type":"Microsoft.Sql/servers","name":"a","location":"eastus"},
		{"type":"Microsoft.Sql/servers/databases","name":"b/db","sku":{"name":"GP_Gen5","capacity":2}}]`
	resp, err := parseContent(t, bicepparse.FormatARM, map[string]string{"main.json": armTemplate("", resources)},
		map[string]any{"location": "westus2"})
	require.NoError(t, err)
	require.Len(t, resp.GetResources(), 1)
	assert.Equal(t, "westus2", resp.GetResources()[0].GetResource().GetRegion())
}

func TestParse_NestedDeployments_LanguageVersion2DefaultsToInnerScope(t *testing.T) {
	t.Parallel()

	resp := parseARM(
		t,
		`"languageVersion":"2.0","parameters":{"size":{"type":"string","defaultValue":"Standard_B1s"}},`,
		`{"n":{"type":"Microsoft.Resources/deployments","name":"n","properties":{
			"parameters":{"size":{"value":"Standard_D4s_v5"},"secret":{"reference":{}}},
			"template":{"parameters":{"size":{"type":"string"},"secret":{"type":"string","defaultValue":"d"}},"resources":[
			 {"type":"Microsoft.Compute/virtualMachines","name":"v","location":"eastus",
			  "properties":{"hardwareProfile":{"vmSize":"[parameters('size')]"},"note":"[parameters('secret')]"}}]}}}}`,
	)
	assert.Equal(t, map[string]string{"n/v": "Standard_D4s_v5"}, skus(resp))
	assert.Equal(t, []string{"note"}, resp.GetResources()[0].GetUnknownProperties())
}

func TestParse_NestedDeploymentDepthOverCap_ReturnsInvalidArgument(t *testing.T) {
	t.Parallel()

	resources := "[]"
	for range bicepparse.MaxModuleDepth + 1 {
		resources = `[{"type":"Microsoft.Resources/deployments","name":"n","properties":{"template":{"resources":` +
			resources + `}}}]`
	}
	_, err := parseContent(t, bicepparse.FormatARM, map[string]string{"main.json": armTemplate("", resources)}, nil)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	assert.ErrorContains(t, err, "nested deployment depth")
}

func TestParse_UnresolvedSpreadsAndKeys_NeverLeaveStaleValues(t *testing.T) {
	t.Parallel()

	resp, err := parseContent(t, bicepparse.FormatBicep, map[string]string{
		"main.bicep": `
param extra object
param key string
var merged = { size: 'Standard_B1s', ...extra }
module m './vm.bicep' = { params: { ...extra } }
resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'v'
  location: 'eastus'
  zones: extra == 'x' ? ['1'] : ['2']
  tags: { 'a.b': key }
  properties: {
    hardwareProfile: { ...{ vmSize: 'Standard_B1s' }, ...extra }
  }
}
`,
		"vm.bicep": sizedVM,
	}, nil)
	require.NoError(t, err)
	unknown := make(map[string][]string)
	for _, r := range resp.GetResources() {
		unknown[r.GetSourceId()] = r.GetUnknownProperties()
	}
	assert.Equal(t, map[string]string{"vm": "", "m/vm": ""}, skus(resp))
	assert.Equal(t, map[string][]string{
		"vm":   {"hardwareProfile", "tags", "zones"},
		"m/vm": {"hardwareProfile.vmSize"},
	}, unknown)
}

func TestParse_EnvelopeSpread_HidesEarlierProperties(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
param extra object
resource d 'Microsoft.Compute/disks@2024-03-02' = {
  sku: { name: 'Premium_LRS' }
  ...extra
  name: 'd'
  location: 'eastus'
}
`)
	require.Len(t, resp.GetResources(), 1)
	assert.Empty(t, resp.GetResources()[0].GetResource().GetSku())
	assert.Equal(t, []string{"sku"}, resp.GetResources()[0].GetUnknownProperties())
	assert.Equal(t, bicepparse.WarningPropertyUnresolved, warningCodes(resp)["d"])
}

func TestParse_SkippedParent_WarnsForEachChild(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
resource srv 'Microsoft.Sql/servers@2023-08-01-preview' = if (false) {
  name: 's'
  location: 'eastus'
  resource db 'databases' = { name: 'd', sku: { name: 'GP_Gen5', capacity: 2 } }
}
`)
	assert.Empty(t, resp.GetResources())
	assert.Equal(t, map[string]string{
		"srv":    bicepparse.WarningResourceSkipped,
		"srv/db": bicepparse.WarningResourceSkipped,
	}, warningCodes(resp))
}

func TestParse_ChildLocations_NeverGuessed(t *testing.T) {
	t.Parallel()

	const server = `
resource srv 'Microsoft.Sql/servers@2023-08-01-preview' = {
  name: 's'
  location: 'eastus'
  resource db 'databases' = { name: 'd', location: loc, sku: { name: 'GP_Gen5', capacity: 2 } }
}
`
	_, err := parseContent(t, bicepparse.FormatBicep,
		map[string]string{"main.bicep": "param loc string\n" + server}, nil)
	assert.Equal(t, codes.InvalidArgument, status.Code(err), "an unresolved own location must not become the parent's")

	resp := parseBicep(t, `
var regions = ['eastus', 'westus2']
resource srv 'Microsoft.Sql/servers@2023-08-01-preview' = [for region in regions: { name: 's', location: region }]
resource db 'Microsoft.Sql/servers/databases@2023-08-01-preview' = {
  parent: srv[1]
  name: 'd'
  sku: { name: 'GP_Gen5', capacity: 2 }
}
`)
	require.Len(t, resp.GetResources(), 1)
	assert.Equal(t, "westus2", resp.GetResources()[0].GetResource().GetRegion())

	resp, err = parseContent(t, bicepparse.FormatARM, map[string]string{"main.json": armTemplate("",
		`[{"type":"Microsoft.Sql/servers/databases","name":"s/d","sku":{"name":"GP_Gen5","capacity":2}}]`)},
		map[string]any{"location": "westus2"})
	require.NoError(t, err)
	require.Len(t, resp.GetResources(), 1)
	assert.Equal(t, "westus2", resp.GetResources()[0].GetResource().GetRegion())
}

func TestParse_CancelledContextAndInvalidText_ReturnMatchingCodes(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := bicepparse.Parse(ctx,
		contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": sizedVM}, mustStruct(t, nil)))
	assert.Equal(t, codes.Canceled, status.Code(err))

	_, parseErr := bicepparse.ParseFiles(context.Background(), bicepparse.FormatBicep,
		map[string][]byte{"main.bicep": []byte("var a = '\xff'\n")}, bicepparse.Options{})
	require.ErrorIs(t, parseErr, bicepparse.ErrInvalidInput)
}

func TestParse_NestedReferenceFromOutside_SeesTheChildsOwnScope(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
resource outer 'Microsoft.Resources/resourceGroups@2024-03-01' = {
  name: 'o'
  location: 'eastus'
  resource base 'Microsoft.Sql/servers@2023-08-01-preview' = { name: 'base', location: 'westus2' }
  resource srv 'Microsoft.Sql/servers@2023-08-01-preview' = { name: base.name, location: base.location }
}
resource db 'Microsoft.Sql/servers/databases@2023-08-01-preview' = {
  parent: outer::srv
  name: outer::srv.name
  sku: { name: 'GP_Gen5', capacity: 2 }
}
`)
	for _, r := range resp.GetResources() {
		if r.GetSourceId() == "db" {
			assert.Equal(t, "westus2", r.GetResource().GetRegion())
			assert.Equal(t, "base", r.GetResource().GetAttributes().AsMap()["name"])
			return
		}
	}
	t.Fatal("db was not emitted")
}

func TestParse_ModuleScope_UsesOnlyResourceGroupLocation(t *testing.T) {
	t.Parallel()

	module := "resource d 'Microsoft.Compute/disks@2024-03-02' = { name: 'd', location: resourceGroup().location }\n"
	for scopeType, want := range map[string]string{
		"Microsoft.Resources/resourceGroups": "eastus",
		"Microsoft.Compute/disks":            "westus2",
	} {
		resp, err := parseContent(t, bicepparse.FormatBicep, map[string]string{
			"main.bicep": "resource s '" + scopeType + "@2024-03-01' = { name: 's', location: 'eastus' }\n" +
				"module m './m.bicep' = { scope: s }\n",
			"m.bicep": module,
		}, map[string]any{"location": "westus2"})
		require.NoError(t, err)
		require.Len(t, resp.GetResources(), 2)
		for _, r := range resp.GetResources() {
			if r.GetSourceId() == "m/d" {
				assert.Equal(t, want, r.GetResource().GetRegion(), scopeType)
			}
		}
	}
}

func TestParse_ExistingResourcesInModules_CountTowardStepBudget(t *testing.T) {
	t.Parallel()

	repeat := func(n int, line string) string {
		var sb strings.Builder
		for i := range n {
			fmt.Fprintf(&sb, line, i)
		}
		return sb.String()
	}
	files := map[string]string{
		"m5.bicep": repeat(20, "resource r%d 'Microsoft.Compute/disks@2024-03-02' existing = {}\n"),
	}
	for i := range 5 {
		files[fmt.Sprintf("m%d.bicep", i)] = repeat(10, fmt.Sprintf("module m%%d './m%d.bicep' = {}\n", i+1))
	}
	_, err := parseContent(t, bicepparse.FormatBicep, files, nil)
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
}

// expiringContext reports cancellation after a number of Err calls, so a parse
// is cancelled partway through.
type expiringContext struct {
	context.Context

	remaining int
}

func (c *expiringContext) Err() error {
	c.remaining--
	if c.remaining < 0 {
		return context.Canceled
	}
	return nil
}

func TestParse_CancelledDuringEvaluation_ReturnsCanceled(t *testing.T) {
	t.Parallel()

	src := "resource d 'Microsoft.Compute/disks@2024-03-02' = [for i in range(0, 256): {\n" +
		"  name: 'd'\n  location: 'eastus'\n  zones: [for j in range(0, 256): j]\n}]\n"
	req := contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": src}, mustStruct(t, nil))
	_, err := bicepparse.Parse(&expiringContext{Context: context.Background(), remaining: 5}, req)
	assert.Equal(t, codes.Canceled, status.Code(err))
}

func TestParse_DeploymentIdentity_StaysUnknown(t *testing.T) {
	t.Parallel()

	for _, condition := range []string{
		"resourceGroup().name == 'production'",
		"deployment().name == 'production'",
		"(resourceGroup().?name ?? 'dev') == 'production'",
		"(resourceGroup().?tags ?? 'dev') == 'production'",
		"true == 1",
		"subscription().subscriptionId == '1'",
		"uniqueString('seed') == 'a'",
	} {
		resp, err := parseContent(t, bicepparse.FormatBicep, map[string]string{"main.bicep": `
resource d 'Microsoft.Compute/disks@2024-03-02' = if (` + condition + `) {
  name: 'd'
  location: resourceGroup().location
}
`}, map[string]any{"location": "eastus"})
		require.NoError(t, err)
		assert.Len(t, resp.GetResources(), 1, condition)
		assert.Equal(t, bicepparse.WarningConditionUnresolved, warningCodes(resp)["d"], condition)
	}
}

func TestParse_EnvelopeSpreads_ApplyBeforePropertiesAreUnwrapped(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
param extra object
var size = { properties: { hardwareProfile: { vmSize: 'Standard_D2s_v5' } } }
resource known 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'k'
  location: 'eastus'
  ...size
}
resource unknown 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  properties: { hardwareProfile: { vmSize: 'Standard_B1s' } }
  ...extra
  name: 'u'
  location: 'eastus'
}
`)
	assert.Equal(t, map[string]string{"known": "Standard_D2s_v5", "unknown": ""}, skus(resp))
	for _, r := range resp.GetResources() {
		assert.NotContains(t, r.GetResource().GetAttributes().AsMap(), "properties")
	}

	_, err := parseContent(t, bicepparse.FormatBicep, map[string]string{"main.bicep": `
param extra object
resource srv 'Microsoft.Sql/servers@2023-08-01-preview' = { name: 's', location: 'eastus', ...extra }
resource db 'Microsoft.Sql/servers/databases@2023-08-01-preview' = { parent: srv, name: 'd' }
`}, nil)
	assert.Equal(t, codes.InvalidArgument, status.Code(err), "the spread may replace the parent's location")
}

func TestParse_SharedPropertiesVariable_KeepsResourcesSeparate(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
var shared = { diskSizeGB: 128 }
resource a 'Microsoft.Compute/disks@2024-03-02' = {
  name: 'a'
  location: 'eastus'
  sku: { name: 'Premium_LRS' }
  properties: shared
}
resource b 'Microsoft.Compute/disks@2024-03-02' = { name: 'b', location: 'eastus', properties: shared }
`)
	assert.Equal(t, map[string]string{"a": "Premium_LRS", "b": ""}, skus(resp))
}

func TestParse_SafeAccessChain_ShortCircuitsToFallback(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
var empty = {}
resource a 'Microsoft.Compute/disks@2024-03-02' = {
  name: 'a'
  location: 'eastus'
  sku: { name: empty.?settings.sku ?? 'Premium_LRS' }
}
resource b 'Microsoft.Compute/disks@2024-03-02' = {
  name: 'b'
  location: 'eastus'
  sku: { name: empty.?settings['sku'][0] ?? 'Premium_LRS' }
}
`)
	assert.Equal(t, map[string]string{"a": "Premium_LRS", "b": "Premium_LRS"}, skus(resp))
}

func TestParse_IndexedResourceProperty_ResolvesThatInstance(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
var regions = ['eastus', 'westus2']
resource groups 'Microsoft.Resources/resourceGroups@2024-03-01' = [for region in regions: { name: 'g', location: region }]
resource d 'Microsoft.Compute/disks@2024-03-02' = [for i in range(0, 2): { name: 'd', location: groups[i].location }]
`)
	regions := make(map[string]string)
	for _, r := range resp.GetResources() {
		regions[r.GetSourceId()] = r.GetResource().GetRegion()
	}
	assert.Equal(t, "eastus", regions["d[0]"])
	assert.Equal(t, "westus2", regions["d[1]"])
}

func TestParse_SecureParameters_NeverReachOrdinaryAttributes(t *testing.T) {
	t.Parallel()

	const secret = "hunter2"
	bicep := parseBicep(t, `
@secure()
param s string = '`+secret+`'
resource d 'Microsoft.Compute/disks@2024-03-02' = { name: 'd', location: 'eastus', properties: { note: s } }
`)
	arm := parseARM(t, `"parameters":{"s":{"type":"secureString","defaultValue":"`+secret+`"},
		"o":{"type":"secureObject","defaultValue":{"k":"`+secret+`"}}},`,
		`[{"type":"Microsoft.Compute/disks","name":"d","location":"eastus",
		"properties":{"note":"[parameters('s')]","other":"[parameters('o')]"}}]`)
	assert.Equal(t, []string{"note"}, bicep.GetResources()[0].GetUnknownProperties())
	assert.Equal(t, []string{"note", "other"}, arm.GetResources()[0].GetUnknownProperties())
	assert.NotContains(t, bicep.String()+arm.String(), secret)
}

func TestParseFiles_NestedChild_InheritsParentAPIVersion(t *testing.T) {
	t.Parallel()

	res, err := bicepparse.ParseFiles(
		context.Background(),
		bicepparse.FormatBicep,
		map[string][]byte{"main.bicep": []byte(`
resource srv 'Microsoft.Sql/servers@2023-08-01-preview' = {
  name: 's'
  location: 'eastus'
  resource a 'databases' = { name: 'a' }
  resource b 'databases@2021-11-01' = { name: 'b' }
}
`)},
		bicepparse.Options{},
	)
	require.NoError(t, err)
	require.Len(t, res.Resources, 2)
	assert.Equal(t, "2023-08-01-preview", res.Resources[0].APIVersion)
	assert.Equal(t, "2021-11-01", res.Resources[1].APIVersion)
	assert.Equal(t, "Microsoft.Sql/servers/databases", res.Resources[0].Type)
}

func TestParse_SelfReferencingLoop_StopsAtStepBudget(t *testing.T) {
	t.Parallel()

	_, err := parseContent(t, bicepparse.FormatBicep, map[string]string{"main.bicep": `
resource r 'Microsoft.Compute/disks@2024-03-02' = [for x in [r[0].name]: { name: r[0].name, location: 'eastus' }]
`}, nil)
	assert.Equal(t, codes.ResourceExhausted, status.Code(err))
}

func TestParse_OversizedShapes_FinishQuickly(t *testing.T) {
	t.Parallel()

	const disk = "resource d 'Microsoft.Compute/disks@2024-03-02' = {\nname: 'd'\nlocation: 'eastus'\nproperties: {\n%s}\n}\n"
	lines := func(format string) string {
		var sb strings.Builder
		for i := range 45000 {
			fmt.Fprintf(&sb, format, i)
		}
		return sb.String()
	}
	for name, tc := range map[string]struct {
		src  string
		want codes.Code
	}{
		"long symbol in a loop": {"resource " + strings.Repeat("x", 900_000) +
			" 'Microsoft.Compute/disks@2024-03-02' = [for i in range(0, 256): { name: 'd', location: 'eastus' }]\n",
			codes.ResourceExhausted},
		"blank lines inside a type": {"param x string" + strings.Repeat("\n", 300_000) + "| 'b'\n", codes.OK},
		"many small properties":     {fmt.Sprintf(disk, lines("p%d: 'abcd'\n")), codes.OK},
		"nested ranges": {fmt.Sprintf(disk,
			"a: [for i in range(0, 256): [for j in range(0, 256): range(0, 256)]]\n"), codes.ResourceExhausted},
		"missing key lookups": {"var o = {\n" + lines("k%d: 1\n") + "}\n" + fmt.Sprintf(disk,
			"a: [for i in range(0, 256): [for j in range(0, 4): o.?zz ?? 1]]\n"), codes.ResourceExhausted},
		"long key merges": {"var o = { a" + strings.Repeat("X", 400_000) + ": 1 }\n" + fmt.Sprintf(disk,
			"a: [for i in range(0, 256): union(o, { ...o })]\n"), codes.ResourceExhausted},
		"many unresolved keys": {"param k string\n" + fmt.Sprintf(disk, lines("p%d: 1\n'${k}': 2\n")), codes.OK},
		"long key lookups": {"var o = { a" + strings.Repeat("x", 400_000) + ": 1 }\n" + fmt.Sprintf(disk,
			"a: [for i in range(0, 256): o.?A"+strings.Repeat("x", 400_000)+"]\n"), codes.ResourceExhausted},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_, err := bicepparse.Parse(ctx,
				contentReq(bicepparse.FormatBicep, map[string]string{"main.bicep": tc.src}, mustStruct(t, nil)))
			assert.Equal(t, tc.want, status.Code(err))
			assert.NoError(t, ctx.Err())
		})
	}
}

func TestParse_LargeOrdinaryTemplate_FitsBudgets(t *testing.T) {
	t.Parallel()

	var sb strings.Builder
	for i := range 10 {
		fmt.Fprintf(&sb, `
resource vm%d 'Microsoft.Compute/virtualMachines@2024-07-01' = [for i in range(0, 200): {
  name: 'vm-${i}'
  location: 'eastus'
  tags: { env: 'prod', index: string(i) }
  properties: {
    hardwareProfile: { vmSize: 'Standard_D4s_v5' }
    storageProfile: { osDisk: { diskSizeGB: 128, managedDisk: { storageAccountType: 'Premium_LRS' } } }
  }
}]
`, i)
	}
	assert.Len(t, parseBicep(t, sb.String()).GetResources(), 2000)
}

func TestParse_CredentialFields_AreRedacted(t *testing.T) {
	t.Parallel()

	const secret = "hunter2"
	resp := parseBicep(t, `
resource p 'Microsoft.DBforPostgreSQL/flexibleServers@2024-08-01' = {
  name: 'p'
  location: 'eastus'
  properties: {
    administratorLoginPassword: '`+secret+`'
    servicePrincipalProfile: { clientId: 'c', secret: '`+secret+`' }
    siteConfig: { appSettings: [{ name: 'KEY', value: '`+secret+`' }] }
    'API Key': '`+secret+`'
    linuxConfiguration: { disablePasswordAuthentication: true }
    redisConfiguration: { 'rdb-storage-connection-string': '`+secret+`', 'aof-storage-connection-string-0': '`+secret+`' }
    windowsConfiguration: { additionalUnattendContent: [{ content: '`+secret+`' }] }
  }
}
`)
	assert.NotContains(t, resp.String(), secret)
	attrs := resp.GetResources()[0].GetResource().GetAttributes().AsMap()
	assert.Equal(t, map[string]any{"clientId": "c"}, attrs["servicePrincipalProfile"])
	assert.Equal(t, map[string]any{"disablePasswordAuthentication": true}, attrs["linuxConfiguration"])
}

func TestParse_BicepOperatorsAndLiterals_MatchTheLanguage(t *testing.T) {
	t.Parallel()

	for expr, want := range map[string]string{
		"true == 1 < 2 ? 'S' : 'P'":                                "S",
		"'''hello'''' == 'hello\\'' ? 'S' : 'P'":                   "S",
		"['P', 'S'][^1]":                                           "S",
		"['S'][?^5] ?? 'P'":                                        "P",
		"empty(first('') ?? 'P') ? 'S' : 'P'":                      "S",
		"empty(last('') ?? 'P') ? 'S' : 'P'":                       "S",
		"union({ name: 'P' }, { Name: 'S' }).name":                 "S",
		"{ name: 'P', ...{ Name: 'S' } }.name":                     "S",
		"union({ a: { b: 'P' } }, { A: { B: 'S' } }).a.b":          "S",
		"{ ...{ name: 'P' }, Name: 'S' }.name":                     "S",
		"length(intersection(['a', 'a'], ['a'])) == 1 ? 'S' : 'P'": "S",
		"length(union({ name: 1 }, { NAME: 2 })) == 1 ? 'S' : 'P'": "S",
	} {
		resp := parseBicep(
			t,
			"resource d 'Microsoft.Compute/disks@2024-03-02' = {\n name: 'd'\n location: 'eastus'\n sku: { name: "+
				expr+" }\n}\noutput last string = ['a'][^1]\n",
		)
		assert.Equal(t, map[string]string{"d": want}, skus(resp), expr)
	}
}

func TestParse_UnresolvedComputedKey_HidesEarlierProperties(t *testing.T) {
	t.Parallel()

	resp := parseBicep(t, `
param key string
resource d 'Microsoft.Compute/disks@2024-03-02' = {
  name: 'd'
  location: 'eastus'
  properties: { diskSizeGB: 128, '${key}': 256 }
}
`)
	assert.Equal(t, []string{"diskSizeGB"}, resp.GetResources()[0].GetUnknownProperties())
}

func TestParse_NestedDeploymentParameters_NeverFallBackToDefaults(t *testing.T) {
	t.Parallel()

	nested := func(parameters string) string {
		return `[{"type":"Microsoft.Resources/deployments","name":"n","properties":{
			"expressionEvaluationOptions":{"scope":"inner"},"parameters":` + parameters + `,
			"template":{"parameters":{"size":{"type":"string","defaultValue":"Standard_B1s"}},"resources":[
			 {"type":"Microsoft.Compute/virtualMachines","name":"v","location":"eastus",
			  "properties":{"hardwareProfile":{"vmSize":"[parameters('size')]"}}}]}}}]`
	}
	resp := parseARM(t, `"parameters":{"overrides":{"type":"object"}},`, nested(`"[parameters('overrides')]"`))
	assert.Equal(t, map[string]string{"n/v": ""}, skus(resp))
	resp = parseARM(t, "", nested(`{"SIZE":{"value":"Standard_D4s_v5"}}`))
	assert.Equal(t, map[string]string{"n/v": "Standard_D4s_v5"}, skus(resp))
}

func TestParse_ARMFileHandling_FollowsContent(t *testing.T) {
	t.Parallel()

	parse := func(files map[string]string) (*finfocusv1.ParseResponse, error) {
		return parseContent(t, bicepparse.FormatARM, files, nil)
	}
	const disk = `[{"type":"Microsoft.Compute/disks","name":"d","location":"eastus",%s}]`

	_, err := parse(map[string]string{"main.json": armTemplate("",
		fmt.Sprintf(disk, `"properties":{"diskSizeGB":1/*c*/2}`))})
	assert.Equal(t, codes.InvalidArgument, status.Code(err), "a comment must not join two numbers")

	resp, err := parse(map[string]string{"main.parameters.json": armTemplate(`"parameters":{},`,
		fmt.Sprintf(disk, `"sku":{"name":"Premium_LRS"}`))})
	require.NoError(t, err)
	assert.Len(t, resp.GetResources(), 1, "the schema outranks the file name")

	_, err = parse(map[string]string{"main.json": armTemplate("",
		"[\n{\"type\":\"Microsoft.Compute/disks\",\"location\":\"eastus\",\n\"name\":\"[concat('a',]\"}]")})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
	require.ErrorContains(t, err, "main.json:3:")

	template := armTemplate(`"parameters":{"sku":{"type":"string"}},`,
		fmt.Sprintf(disk, `"sku":{"name":"[parameters('sku')]"}`))
	resp, err = parse(map[string]string{
		"A.json": template, "a.json": template,
		"A.parameters.json": `{"parameters":{"sku":{"value":"Premium_LRS"}}}`,
		"a.parameters.json": `{"parameters":{"sku":{"value":"Standard_LRS"}}}`,
	})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"A.json:d": "Premium_LRS", "a.json:d": "Standard_LRS"}, skus(resp))
}

func TestParse_AssumedParentLocation_Warns(t *testing.T) {
	t.Parallel()

	const child = `{"type":"Microsoft.Sql/servers/databases","name":"[concat(parameters('s'),'/db')]"}`
	server := func(name, location string) string {
		return `{"type":"Microsoft.Sql/servers","name":"` + name + `","location":"` + location + `"},`
	}
	const params = `"parameters":{"s":{"type":"string"}},`
	resp := parseARM(t, params, "["+server("a", "eastus")+child+"]")
	assert.Contains(t, resp.String(), bicepparse.WarningLocationAssumed)
	assert.Equal(t, "eastus", resp.GetResources()[0].GetResource().GetRegion())

	resp = parseARM(t, params, "["+server("a", "eastus")+server("b", "eastus")+child+"]")
	assert.Equal(t, "eastus", resp.GetResources()[0].GetResource().GetRegion())

	_, err := parseContent(t, bicepparse.FormatARM, map[string]string{"main.json": armTemplate(params,
		"["+server("a", "eastus")+server("b", "westus2")+child+"]")}, nil)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestParseFiles_UnsupportedOptionType_ReturnsInvalidInput(t *testing.T) {
	t.Parallel()

	_, err := bicepparse.ParseFiles(context.Background(), bicepparse.FormatBicep,
		map[string][]byte{"main.bicep": []byte("param n string\n")},
		bicepparse.Options{Parameters: map[string]any{"n": int32(2)}})
	require.ErrorIs(t, err, bicepparse.ErrInvalidInput)
}
