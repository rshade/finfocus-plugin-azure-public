package bicepparse_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rshade/finfocus-plugin-azure-public/pkg/bicepparse"
)

func TestParseFiles_PureGoAPI_PreservesTypeVersionAndSentinels(t *testing.T) {
	t.Parallel()

	t.Run("preserves raw ARM type, apiVersion, file, line, and PulumiType", func(t *testing.T) {
		t.Parallel()
		src := `resource vm 'Microsoft.Compute/virtualMachines@2024-07-01' = {
  name: 'app-vm'
  location: 'eastus'
  properties: {
    hardwareProfile: { vmSize: 'Standard_B1s' }
  }
}
`
		res, err := bicepparse.ParseFiles(
			context.Background(),
			bicepparse.FormatBicep,
			map[string][]byte{"main.bicep": []byte(src)},
			bicepparse.Options{},
		)
		require.NoError(t, err)
		require.Len(t, res.Resources, 1)
		got := res.Resources[0]
		assert.Equal(t, "vm", got.SourceID)
		assert.Equal(t, "Microsoft.Compute/virtualMachines", got.Type)
		assert.Equal(t, "2024-07-01", got.APIVersion)
		assert.Equal(t, "azure-native:compute:VirtualMachine", got.PulumiType)
		assert.Equal(t, "Standard_B1s", got.SKU)
		assert.Equal(t, "eastus", got.Region)
		assert.Equal(t, "main.bicep", got.File)
		assert.Equal(t, 1, got.Line)
	})

	t.Run("returns sentinel errors", func(t *testing.T) {
		t.Parallel()
		_, err := bicepparse.ParseFiles(
			context.Background(),
			"helm",
			map[string][]byte{"a": []byte("x")},
			bicepparse.Options{},
		)
		assert.True(t, errors.Is(err, bicepparse.ErrUnsupportedFormat))

		_, err = bicepparse.ParseFiles(
			context.Background(),
			bicepparse.FormatBicep,
			map[string][]byte{"../x.bicep": {}},
			bicepparse.Options{},
		)
		assert.True(t, errors.Is(err, bicepparse.ErrInvalidInput))

		big := make([]byte, bicepparse.DefaultMaxInputBytes+1)
		_, err = bicepparse.ParseFiles(
			context.Background(),
			bicepparse.FormatBicep,
			map[string][]byte{"main.bicep": big},
			bicepparse.Options{},
		)
		assert.True(t, errors.Is(err, bicepparse.ErrLimitExceeded))
	})
}

func FuzzBicepParser(f *testing.F) {
	f.Add(
		[]byte(
			"param s string = 'ok'\nresource r 'Microsoft.Compute/disks@2024-03-02' = {\n  name: '${s}-d'\n  location: 'eastus'\n}\n",
		),
	)
	f.Add([]byte("var x = true ? 1 : 2\n"))
	f.Add(
		[]byte(
			"resource bad 'Microsoft.Compute/disks@2024-03-02' = [for i in range(0, 2): {\n  name: 'd${i}'\n  location: 'eastus'\n}]\n",
		),
	)
	f.Add([]byte("/* unterminated comment"))
	f.Add([]byte("var m = '''\nhello\n'''"))

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = bicepparse.ParseFiles(
			context.Background(),
			bicepparse.FormatBicep,
			map[string][]byte{"fuzz.bicep": data},
			bicepparse.Options{Location: "eastus"},
		)
	})
}

func FuzzARMLoader(f *testing.F) {
	f.Add(
		[]byte(
			`{"$schema":"https://schema.management.azure.com/schemas/2019-04-01/deploymentTemplate.json#","resources":[{"type":"Microsoft.Compute/virtualMachines","name":"vm","location":"[resourceGroup().location]","properties":{"hardwareProfile":{"vmSize":"[concat('Standard_','B1s')]"}}}]}`,
		),
	)
	f.Add(
		[]byte(
			`// comment\n{"$schema":"deploymentTemplate","languageVersion":"2.0","resources":{"a":{"type":"Microsoft.Compute/disks","name":"d","location":"eastus"}}}`,
		),
	)
	f.Add(
		[]byte(`{"$schema":"deploymentTemplate","resources":[{"type":"Microsoft.Compute/disks","name":"[invalid("}]}`),
	)
	f.Add([]byte(`{{{`))

	f.Fuzz(func(t *testing.T, data []byte) {
		_, _ = bicepparse.ParseFiles(
			context.Background(),
			bicepparse.FormatARM,
			map[string][]byte{"fuzz.json": data},
			bicepparse.Options{Location: "eastus"},
		)
	})
}
