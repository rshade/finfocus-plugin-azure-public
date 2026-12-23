package pricing

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

func TestPriorityRegularIsOnDemand(t *testing.T) {
	t.Parallel()

	calc := newPricingCalc(t, []azureclient.PriceItem{
		vmRow("Standard_B2s", "Virtual Machines BS Series", "B2s", 0.01),
		vmRow("Standard_B2s", "Virtual Machines BS Series", "B2s Spot", 0.048),
	})
	resp, err := calc.GetProjectedCost(context.Background(), vmRequest(
		"azure:compute/linuxVirtualMachine:LinuxVirtualMachine",
		"Standard_B2s",
		map[string]string{"priority": "Regular"},
	))
	if err != nil {
		t.Fatalf("GetProjectedCost() error = %v", err)
	}
	if resp.GetCostPerMonth() != 0.01*730 {
		t.Fatalf("cost = %v, want the on-demand row", resp.GetCostPerMonth())
	}
}

func TestPriorityLowStaysInvalid(t *testing.T) {
	t.Parallel()

	calc := newPricingCalc(t, []azureclient.PriceItem{
		vmRow("Standard_B2s", "Virtual Machines BS Series", "B2s", 0.048),
	})
	_, err := calc.GetProjectedCost(context.Background(), vmRequest(
		"azure:compute/linuxVirtualMachine:LinuxVirtualMachine",
		"Standard_B2s",
		map[string]string{"priority": "Low"},
	))
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %s, want InvalidArgument (%v)", status.Code(err), err)
	}
}

func TestClassicVMReadsSizeTag(t *testing.T) {
	t.Parallel()

	calc := newPricingCalc(t, []azureclient.PriceItem{
		vmRow("Standard_D4s_v5", "Virtual Machines Dsv5 Series", "D4s v5 Spot", 0.042504),
	})
	resp, err := calc.GetProjectedCost(context.Background(), vmRequest(
		"azure:compute/linuxVirtualMachine:LinuxVirtualMachine",
		"",
		map[string]string{"size": "Standard_D4s_v5", "priority": "Spot"},
	))
	if err != nil {
		t.Fatalf("GetProjectedCost() error = %v", err)
	}
	if resp.GetCostPerMonth() != 0.042504*730 {
		t.Fatalf("cost = %v, want the size tag meter", resp.GetCostPerMonth())
	}
}

func TestNativeVMReadsHardwareProfile(t *testing.T) {
	t.Parallel()

	calc := newPricingCalc(t, []azureclient.PriceItem{
		vmRow("Standard_B2s", "Virtual Machines BS Series", "B2s", 0.048),
	})
	resp, err := calc.GetProjectedCost(context.Background(), vmRequest(
		"azure-native:compute:VirtualMachine",
		"",
		map[string]string{"hardwareProfile": "Standard_B2s"},
	))
	if err != nil {
		t.Fatalf("GetProjectedCost() error = %v", err)
	}
	if resp.GetCostPerMonth() != 0.048*730 {
		t.Fatalf("cost = %v, want the hardwareProfile size", resp.GetCostPerMonth())
	}
}

func TestDottedHardwareProfileVMSize(t *testing.T) {
	t.Parallel()

	calc := newPricingCalc(t, []azureclient.PriceItem{
		vmRow("Standard_D4s_v5", "Virtual Machines Dsv5 Series", "D4s v5 Spot", 0.042504),
	})
	resp, err := calc.GetProjectedCost(context.Background(), vmRequest(
		"azure-native:compute:VirtualMachine",
		"",
		map[string]string{
			"hardwareProfile.vmSize": "Standard_D4s_v5",
			"priority":               "Spot",
		},
	))
	if err != nil {
		t.Fatalf("GetProjectedCost() error = %v", err)
	}
	if resp.GetCostPerMonth() != 0.042504*730 {
		t.Fatalf("cost = %v, want hardwareProfile.vmSize", resp.GetCostPerMonth())
	}
}

func TestHybridBenefitUsesLinuxRateAndNote(t *testing.T) {
	t.Parallel()

	calc := newPricingCalc(t, linuxAndWindowsVMRows())
	resp, err := calc.GetProjectedCost(context.Background(), vmRequest(
		"azure-native:compute:VirtualMachine",
		"Standard_D4s_v5",
		map[string]string{
			"licenseType": "Windows_Server",
			"osProfile":   "map[windowsConfiguration:map[provisionVMAgent:true]]",
		},
	))
	if err != nil {
		t.Fatalf("GetProjectedCost() error = %v", err)
	}
	if resp.GetCostPerMonth() != 0.23*730 {
		t.Fatalf("cost = %v, want the Linux rate", resp.GetCostPerMonth())
	}
	const note = "licenseType Windows_Server is Azure Hybrid Benefit: the licence is already paid, " +
		"so the compute rate is the base (Linux) rate. Confidence Medium " +
		"(Azure documentation, not verified against the Calculator)"
	if !strings.Contains(resp.GetBillingDetail(), note) {
		t.Fatalf("billing_detail = %q, want the Hybrid Benefit note", resp.GetBillingDetail())
	}
}

func TestWindowsWithoutLicenseDoesNotUseLinuxMeter(t *testing.T) {
	t.Parallel()

	calc := newPricingCalc(t, []azureclient.PriceItem{
		vmRow("Standard_D4s_v5", "Virtual Machines Dsv5 Series", "D4s v5", 0.23),
	})
	_, err := calc.GetProjectedCost(context.Background(), vmRequest(
		"azure-native:compute:VirtualMachine",
		"Standard_D4s_v5",
		map[string]string{
			"osProfile.windowsConfiguration.provisionVMAgent": "true",
		},
	))
	if status.Code(err) != codes.NotFound {
		t.Fatalf("code = %s, want NotFound (%v)", status.Code(err), err)
	}
}

func TestScaleSetMultipliesInstances(t *testing.T) {
	t.Parallel()

	row := vmRow("Standard_D2s_v5", "Virtual Machines Dsv5 Series", "D2s v5", 0.115)
	tests := []struct {
		name string
		typ  string
		tags map[string]string
	}{
		{
			name: "classic instances",
			typ:  "azure:compute/linuxVirtualMachineScaleSet:LinuxVirtualMachineScaleSet",
			tags: map[string]string{"instances": "3", "priority": "Regular"},
		},
		{
			name: "native capacity",
			typ:  "azure-native:compute:VirtualMachineScaleSet",
			tags: map[string]string{"sku.capacity": "3"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calc := newPricingCalc(t, []azureclient.PriceItem{row})
			resp, err := calc.GetProjectedCost(context.Background(), vmRequest(
				tt.typ, "Standard_D2s_v5", tt.tags,
			))
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			want := 0.115 * 730 * 3
			if math.Abs(resp.GetCostPerMonth()-want) > 1e-9 {
				t.Fatalf("cost = %v, want %v", resp.GetCostPerMonth(), want)
			}
		})
	}
}

func TestScaleSetNestedPrioritySelectsSpot(t *testing.T) {
	t.Parallel()

	calc := newPricingCalc(t, []azureclient.PriceItem{
		vmRow("Standard_D2s_v5", "Virtual Machines Dsv5 Series", "D2s v5", 0.115),
		vmRow("Standard_D2s_v5", "Virtual Machines Dsv5 Series", "D2s v5 Spot", 0.02),
	})
	resp, err := calc.GetProjectedCost(context.Background(), vmRequest(
		"azure-native:compute:VirtualMachineScaleSet",
		"Standard_D2s_v5",
		map[string]string{
			"sku.capacity":                   "3",
			"virtualMachineProfile.priority": "Spot",
		},
	))
	if err != nil {
		t.Fatalf("GetProjectedCost() error = %v", err)
	}
	want := 0.02 * 730 * 3
	if math.Abs(resp.GetCostPerMonth()-want) > 1e-9 {
		t.Fatalf("cost = %v, want %v", resp.GetCostPerMonth(), want)
	}
}

func vmRequest(resourceType, sku string, tags map[string]string) *finfocusv1.GetProjectedCostRequest {
	return &finfocusv1.GetProjectedCostRequest{
		Resource: &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: resourceType,
			Region:       "westeurope",
			Sku:          sku,
			Tags:         tags,
		},
	}
}

func vmRow(armSku, product, meter string, price float64) azureclient.PriceItem {
	return azureclient.PriceItem{
		ArmRegionName: "westeurope",
		ArmSkuName:    armSku,
		ProductName:   product,
		SkuName:       meter,
		MeterName:     meter,
		CurrencyCode:  "USD",
		RetailPrice:   price,
		UnitOfMeasure: "1 Hour",
		ServiceName:   "Virtual Machines",
	}
}

func TestVMOSWindows_WindowsBlock_DetectedOnlyWhenPresent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tags map[string]string
		want bool
	}{
		{name: "absent", tags: nil, want: false},
		{name: "empty Terraform list", tags: map[string]string{"osProfileWindowsConfig": ""}, want: false},
		{name: "formatted nil", tags: map[string]string{"osProfileWindowsConfig": formattedNil}, want: false},
		{name: "empty Pulumi block", tags: map[string]string{"osProfileWindowsConfig": "map[]"}, want: true},
		{name: "single true field", tags: map[string]string{"osProfileWindowsConfig": "true"}, want: true},
		{
			name: "single empty field",
			tags: map[string]string{"osProfileWindowsConfig": "", "osProfileWindowsConfig.timezone": ""},
			want: true,
		},
		{
			name: "Terraform Linux profile",
			tags: map[string]string{"osProfile": "map[linuxConfiguration:[map[a:b]] windowsConfiguration:[]]"},
			want: false,
		},
		{
			name: "Linux admin named like the block",
			tags: map[string]string{
				"osProfile": "map[linuxConfiguration:[map[adminUsername:windowsconfiguration]] windowsConfiguration:[]]",
			},
			want: false,
		},
		{
			name: "formatted nil child",
			tags: map[string]string{"osProfile.windowsConfiguration.provisionVMAgent": formattedNil},
			want: false,
		},
		{
			name: "null in collapsed profile",
			tags: map[string]string{"osProfile": "map[linuxConfiguration:map[a:b] windowsConfiguration:<nil>]"},
			want: false,
		},
		{
			name: "Terraform Windows profile",
			tags: map[string]string{"osProfile": "map[linuxConfiguration:[] windowsConfiguration:[map[a:b]]]"},
			want: true,
		},
		{
			name: "Terraform dotted Windows profile",
			tags: map[string]string{"osProfile.0.windowsConfiguration.0.patchMode": "Manual"},
			want: true,
		},
		{
			name: "Windows password holding an empty block",
			tags: map[string]string{
				"osProfile": "map[adminPassword:windowsConfiguration:[]Aa1! windowsConfiguration:map[provisionVMAgent:true]]",
			},
			want: true,
		},
		{
			name: "Windows password holding a null block",
			tags: map[string]string{
				"osProfile": "map[adminPassword:windowsConfiguration:<nil> windowsConfiguration:map[provisionVMAgent:true]]",
			},
			want: true,
		},
		{
			name: "Windows password with an unbalanced bracket",
			tags: map[string]string{
				"osProfile": "map[adminPassword:P]ss windowsConfiguration:map[provisionVMAgent:true]]",
			},
			want: true,
		},
		{
			name: "Linux password holding a block",
			tags: map[string]string{
				"osProfile": "map[adminPassword:windowsConfiguration:Aa1! linuxConfiguration:map[a:b]]",
			},
			want: false,
		},
		{
			name: "Linux password holding a block before an empty list",
			tags: map[string]string{
				"osProfile": "map[adminPassword:windowsConfiguration:Aa1! linuxConfiguration:[map[a:b]] windowsConfiguration:[]]",
			},
			want: false,
		},
		{
			name: "Linux password with a spaced block before an empty list",
			tags: map[string]string{
				"osProfile": "map[adminPassword:a windowsConfiguration:b linuxConfiguration:[map[a:b]] windowsConfiguration:[]]",
			},
			want: false,
		},
		{
			name: "empty Pulumi block in collapsed profile",
			tags: map[string]string{
				"osProfile": "map[adminUsername:azureuser windowsConfiguration:map[]]",
			},
			want: true,
		},
		{
			name: "Windows block as the first key",
			tags: map[string]string{
				"osProfile": "map[windowsConfiguration:map[a:b]]",
			},
			want: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := vmOSWindows(&finfocusv1.ResourceDescriptor{
				ResourceType: "azure:compute/virtualMachine:VirtualMachine",
				Tags:         tt.tags,
			})
			if got != tt.want {
				t.Errorf("vmOSWindows() = %v, want %v", got, tt.want)
			}
		})
	}
}

func linuxAndWindowsVMRows() []azureclient.PriceItem {
	return []azureclient.PriceItem{
		vmRow("Standard_D4s_v5", "Virtual Machines Dsv5 Series", "D4s v5", 0.23),
		vmRow("Standard_D4s_v5", "Virtual Machines Dsv5 Series Windows", "D4s v5", 0.414),
	}
}

func TestVMOSWindows_NativeScaleSetProfiles_DetectsWindowsAndRejectsNonWindows(t *testing.T) {
	t.Parallel()

	const coreViewLinuxVMSS = "map[billingProfile:map[maxPrice:-1] evictionPolicy:Delete " +
		"osProfile:map[adminPassword:FAKE-PASSWORD adminUsername:azureuser computerNamePrefix:vmss " +
		"linuxConfiguration:map[disablePasswordAuthentication:false]] priority:Spot " +
		"storageProfile:map[imageReference:map[offer:0001-com-ubuntu-server-jammy publisher:Canonical " +
		"sku:22_04-lts version:latest] osDisk:map[createOption:FromImage managedDisk:map[storageAccountType:Standard_LRS]]]]"

	tests := []struct {
		name  string
		tags  map[string]string
		attrs map[string]any
		want  bool
	}{
		{
			name: "dotted windowsConfiguration child",
			tags: map[string]string{"virtualMachineProfile.osProfile.windowsConfiguration.provisionVMAgent": "true"},
			want: true,
		},
		{
			name: "dotted empty windowsConfiguration map",
			tags: map[string]string{"virtualMachineProfile.osProfile.windowsConfiguration": "map[]"},
			want: true,
		},
		{
			name: "dotted windowsConfiguration empty parent with child",
			tags: map[string]string{
				"virtualMachineProfile.osProfile.windowsConfiguration":          "",
				"virtualMachineProfile.osProfile.windowsConfiguration.timeZone": "",
			},
			want: true,
		},
		{
			name: "dotted windowsConfiguration empty string",
			tags: map[string]string{"virtualMachineProfile.osProfile.windowsConfiguration": ""},
			want: false,
		},
		{
			name: "dotted windowsConfiguration nil",
			tags: map[string]string{"virtualMachineProfile.osProfile.windowsConfiguration": formattedNil},
			want: false,
		},
		{
			name: "dotted windowsConfiguration empty list",
			tags: map[string]string{"virtualMachineProfile.osProfile.windowsConfiguration": "[]"},
			want: false,
		},
		{
			name: "dotted windowsConfiguration nil child",
			tags: map[string]string{
				"virtualMachineProfile.osProfile.windowsConfiguration.provisionVMAgent": formattedNil,
			},
			want: false,
		},
		{
			name: "dotted linuxConfiguration",
			tags: map[string]string{
				"virtualMachineProfile.osProfile.linuxConfiguration.disablePasswordAuthentication": "true",
			},
			want: false,
		},
		{
			name: "dotted osDisk osType Windows",
			tags: map[string]string{"virtualMachineProfile.storageProfile.osDisk.osType": "Windows"},
			want: true,
		},
		{
			name: "dotted osDisk osType lowercase windows",
			tags: map[string]string{"virtualMachineProfile.storageProfile.osDisk.osType": "windows"},
			want: true,
		},
		{
			name: "dotted osDisk osType uppercase WINDOWS",
			tags: map[string]string{"virtualMachineProfile.storageProfile.osDisk.osType": "WINDOWS"},
			want: true,
		},
		{
			name: "dotted osDisk osType Linux",
			tags: map[string]string{"virtualMachineProfile.storageProfile.osDisk.osType": "Linux"},
			want: false,
		},
		{
			name: "dotted osDisk osType unknown placeholder",
			tags: map[string]string{"virtualMachineProfile.storageProfile.osDisk.osType": pulumiUnknownValue},
			want: false,
		},
		{
			name: "dotted osDisk osType nil",
			tags: map[string]string{"virtualMachineProfile.storageProfile.osDisk.osType": formattedNil},
			want: false,
		},
		{
			name: "collapsed virtualMachineProfile text is not read",
			tags: map[string]string{
				"virtualMachineProfile": "map[osProfile:map[adminUsername:azureuser computerNamePrefix:win windowsConfiguration:map[provisionVMAgent:true]] storageProfile:map[osDisk:map[createOption:FromImage]]]",
			},
			want: false,
		},
		{
			name: "collapsed core-view Linux VMSS",
			tags: map[string]string{"virtualMachineProfile": coreViewLinuxVMSS},
			want: false,
		},
		{
			name: "attributes nested windowsConfiguration",
			attrs: map[string]any{
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"computerNamePrefix":   "win",
						"windowsConfiguration": map[string]any{"provisionVMAgent": true},
					},
				},
			},
			want: true,
		},
		{
			name: "attributes single-key windowsConfiguration",
			attrs: map[string]any{
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"windowsConfiguration": map[string]any{"provisionVMAgent": true},
					},
				},
			},
			want: true,
		},
		{
			name: "attributes single-key empty windowsConfiguration object",
			attrs: map[string]any{
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"windowsConfiguration": map[string]any{},
					},
				},
			},
			want: true,
		},
		{
			name: "attributes null windowsConfiguration",
			attrs: map[string]any{
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"windowsConfiguration": nil,
					},
				},
			},
			want: false,
		},
		{
			name: "attributes empty list windowsConfiguration",
			attrs: map[string]any{
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"windowsConfiguration": []any{},
					},
				},
			},
			want: false,
		},
		{
			name: "attributes linuxConfiguration",
			attrs: map[string]any{
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"linuxConfiguration": map[string]any{"disablePasswordAuthentication": true},
					},
				},
			},
			want: false,
		},
		{
			name: "attributes storageProfile osDisk osType Windows",
			attrs: map[string]any{
				"virtualMachineProfile": map[string]any{
					"storageProfile": map[string]any{
						"osDisk": map[string]any{"osType": "Windows"},
					},
				},
			},
			want: true,
		},
		{
			name: "attributes storageProfile osDisk osType Linux",
			attrs: map[string]any{
				"virtualMachineProfile": map[string]any{
					"storageProfile": map[string]any{
						"osDisk": map[string]any{"osType": "Linux"},
					},
				},
			},
			want: false,
		},
		{
			name: "attributes Linux with hostile userData",
			attrs: map[string]any{
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"computerNamePrefix": "lin",
						"linuxConfiguration": map[string]any{"disablePasswordAuthentication": true},
					},
					"userData": "foo windowsConfiguration:map[a:b]",
				},
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "azure-native:compute:VirtualMachineScaleSet",
				Region:       testVMRegion,
				Sku:          testVMSKU,
				Tags:         tt.tags,
			}
			if tt.attrs != nil {
				desc.Attributes = mustAttributes(t, tt.attrs)
			}
			merged, err := withAttributeTags(desc)
			if err != nil {
				t.Fatalf("withAttributeTags() error = %v", err)
			}
			if got := vmOSWindows(merged); got != tt.want {
				t.Errorf("vmOSWindows() = %v, want %v (tags=%v)", got, tt.want, merged.GetTags())
			}
		})
	}
}

func TestVMHybridLicense_NativeScaleSet_PrecedenceAndUnknown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		tags        map[string]string
		wantLicense string
		wantHybrid  bool
	}{
		{
			name: "nested Windows_Server",
			tags: map[string]string{
				"virtualMachineProfile.osProfile.windowsConfiguration.provisionVMAgent": "true",
				"virtualMachineProfile.licenseType":                                     "Windows_Server",
			},
			wantLicense: "Windows_Server",
			wantHybrid:  true,
		},
		{
			name: "nested windows_client lowercase",
			tags: map[string]string{
				"virtualMachineProfile.osProfile.windowsConfiguration.provisionVMAgent": "true",
				"virtualMachineProfile.licenseType":                                     "windows_client",
			},
			wantLicense: "Windows_Client",
			wantHybrid:  true,
		},
		{
			name: "top-level wins over nested hybrid value",
			tags: map[string]string{
				"virtualMachineProfile.osProfile.windowsConfiguration.provisionVMAgent": "true",
				"licenseType":                       "Windows_Client",
				"virtualMachineProfile.licenseType": "Windows_Server",
			},
			wantLicense: "Windows_Client",
			wantHybrid:  true,
		},
		{
			name: "top-level None overrides nested Windows_Server",
			tags: map[string]string{
				"virtualMachineProfile.osProfile.windowsConfiguration.provisionVMAgent": "true",
				"licenseType":                       "None",
				"virtualMachineProfile.licenseType": "Windows_Server",
			},
			wantLicense: "",
			wantHybrid:  false,
		},
		{
			name: "top-level unknown falls back to nested Windows_Server",
			tags: map[string]string{
				"virtualMachineProfile.osProfile.windowsConfiguration.provisionVMAgent": "true",
				"licenseType":                       pulumiUnknownValue,
				"virtualMachineProfile.licenseType": "Windows_Server",
			},
			wantLicense: "Windows_Server",
			wantHybrid:  true,
		},
		{
			name: "nested unknown reads as not set",
			tags: map[string]string{
				"virtualMachineProfile.osProfile.windowsConfiguration.provisionVMAgent": "true",
				"virtualMachineProfile.licenseType":                                     pulumiUnknownValue,
			},
			wantLicense: "",
			wantHybrid:  false,
		},
		{
			name: "top-level nil falls back to nested Windows_Server",
			tags: map[string]string{
				"virtualMachineProfile.osProfile.windowsConfiguration.provisionVMAgent": "true",
				"licenseType":                       formattedNil,
				"virtualMachineProfile.licenseType": "Windows_Server",
			},
			wantLicense: "Windows_Server",
			wantHybrid:  true,
		},
		{
			name: "Linux scale set ignores nested licenseType",
			tags: map[string]string{
				"virtualMachineProfile.osProfile.linuxConfiguration.disablePasswordAuthentication": "true",
				"virtualMachineProfile.licenseType":                                                "Windows_Server",
			},
			wantLicense: "",
			wantHybrid:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "azure-native:compute:VirtualMachineScaleSet",
				Region:       testVMRegion,
				Sku:          testVMSKU,
				Tags:         tt.tags,
			}
			gotLicense, gotHybrid := vmHybridLicense(desc)
			if gotLicense != tt.wantLicense || gotHybrid != tt.wantHybrid {
				t.Errorf("vmHybridLicense() = (%q, %v), want (%q, %v)",
					gotLicense, gotHybrid, tt.wantLicense, tt.wantHybrid)
			}
		})
	}
}

func TestNativeWindowsScaleSet_ProjectedAndEstimate_PricesWindowsAndLicenseFields(t *testing.T) {
	t.Parallel()

	const (
		nativeVMSS      = "azure-native:compute:VirtualMachineScaleSet"
		capacity        = 3
		wantWinMonthly  = testVMWindowsHourly * pluginsdk.HoursPerMonth * capacity
		wantBaseMonthly = testVMBaseHourly * pluginsdk.HoursPerMonth * capacity
		wantSpotWin     = testVMSpotWinHourly * pluginsdk.HoursPerMonth * capacity
		wantSpotBase    = testVMSpotBaseHourly * pluginsdk.HoursPerMonth * capacity
	)

	tests := []struct {
		name         string
		tags         map[string]string
		attrs        map[string]any
		wantCost     float64
		wantModel    finfocusv1.LicenseModel
		wantIncluded *float64
		wantBYOL     *float64
		wantDetails  []string
		forbidDetail string
	}{
		{
			name: "Windows dotted tags capacity 3",
			tags: map[string]string{
				"sku.capacity": "3",
				"virtualMachineProfile.osProfile.windowsConfiguration.provisionVMAgent": "true",
			},
			wantCost:     wantWinMonthly,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantWinMonthly),
			wantBYOL:     floatPtr(wantBaseMonthly),
			wantDetails:  []string{"On-demand", "3 instances"},
			forbidDetail: "Azure Hybrid Benefit",
		},
		{
			name: "Windows attributes capacity 3",
			attrs: map[string]any{
				"location": testVMRegion,
				"sku":      map[string]any{"name": testVMSKU, "capacity": capacity},
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"computerNamePrefix":   "win",
						"windowsConfiguration": map[string]any{"provisionVMAgent": true},
					},
				},
			},
			wantCost:     wantWinMonthly,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantWinMonthly),
			wantBYOL:     floatPtr(wantBaseMonthly),
			wantDetails:  []string{"On-demand", "3 instances"},
			forbidDetail: "Azure Hybrid Benefit",
		},
		{
			name: "Windows empty windowsConfiguration attributes capacity 3",
			attrs: map[string]any{
				"location": testVMRegion,
				"sku":      map[string]any{"name": testVMSKU, "capacity": capacity},
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"windowsConfiguration": map[string]any{},
					},
				},
			},
			wantCost:     wantWinMonthly,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantWinMonthly),
			wantBYOL:     floatPtr(wantBaseMonthly),
			wantDetails:  []string{"On-demand", "3 instances"},
			forbidDetail: "Azure Hybrid Benefit",
		},
		{
			name: "Windows osDisk osType attributes capacity 3",
			attrs: map[string]any{
				"location": testVMRegion,
				"sku":      map[string]any{"name": testVMSKU, "capacity": capacity},
				"virtualMachineProfile": map[string]any{
					"storageProfile": map[string]any{
						"osDisk": map[string]any{"osType": "windows"},
					},
				},
			},
			wantCost:     wantWinMonthly,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantWinMonthly),
			wantBYOL:     floatPtr(wantBaseMonthly),
			wantDetails:  []string{"On-demand", "3 instances"},
			forbidDetail: "Azure Hybrid Benefit",
		},
		{
			name: "Windows Hybrid Benefit nested licenseType attributes capacity 3",
			attrs: map[string]any{
				"location": testVMRegion,
				"sku":      map[string]any{"name": testVMSKU, "capacity": capacity},
				"virtualMachineProfile": map[string]any{
					"licenseType": "Windows_Server",
					"osProfile": map[string]any{
						"computerNamePrefix":   "win",
						"windowsConfiguration": map[string]any{"provisionVMAgent": true},
					},
				},
			},
			wantCost:     wantBaseMonthly,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantIncluded: floatPtr(wantWinMonthly),
			wantBYOL:     floatPtr(wantBaseMonthly),
			wantDetails:  []string{"On-demand", "3 instances", "licenseType Windows_Server is Azure Hybrid Benefit"},
		},
		{
			name: "Windows Hybrid Benefit top-level overrides nested licenseType",
			attrs: map[string]any{
				"location":    testVMRegion,
				"sku":         map[string]any{"name": testVMSKU, "capacity": capacity},
				"licenseType": "None",
				"virtualMachineProfile": map[string]any{
					"licenseType": "Windows_Server",
					"osProfile": map[string]any{
						"windowsConfiguration": map[string]any{"provisionVMAgent": true},
					},
				},
			},
			wantCost:     wantWinMonthly,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantWinMonthly),
			wantBYOL:     floatPtr(wantBaseMonthly),
			wantDetails:  []string{"On-demand", "3 instances"},
			forbidDetail: "Azure Hybrid Benefit",
		},
		{
			name: "Windows Hybrid Benefit top-level unknown falls back to nested licenseType",
			attrs: map[string]any{
				"location":    testVMRegion,
				"sku":         map[string]any{"name": testVMSKU, "capacity": capacity},
				"licenseType": pulumiUnknownValue,
				"virtualMachineProfile": map[string]any{
					"licenseType": "Windows_Client",
					"osProfile": map[string]any{
						"windowsConfiguration": map[string]any{"provisionVMAgent": true},
					},
				},
			},
			wantCost:     wantBaseMonthly,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantIncluded: floatPtr(wantWinMonthly),
			wantBYOL:     floatPtr(wantBaseMonthly),
			wantDetails:  []string{"On-demand", "3 instances", "licenseType Windows_Client is Azure Hybrid Benefit"},
		},
		{
			name: "Spot Windows nested priority attributes capacity 3",
			attrs: map[string]any{
				"location": testVMRegion,
				"sku":      map[string]any{"name": testVMSKU, "capacity": capacity},
				"virtualMachineProfile": map[string]any{
					"priority": "Spot",
					"osProfile": map[string]any{
						"computerNamePrefix":   "win",
						"windowsConfiguration": map[string]any{"provisionVMAgent": true},
					},
				},
			},
			wantCost:     wantSpotWin,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantIncluded: floatPtr(wantSpotWin),
			wantBYOL:     floatPtr(wantSpotBase),
			wantDetails:  []string{"Spot", "3 instances"},
			forbidDetail: "Azure Hybrid Benefit",
		},
		{
			name: "Spot Windows Hybrid Benefit nested priority and licenseType capacity 3",
			attrs: map[string]any{
				"location": testVMRegion,
				"sku":      map[string]any{"name": testVMSKU, "capacity": capacity},
				"virtualMachineProfile": map[string]any{
					"priority":    "Spot",
					"licenseType": "Windows_Server",
					"osProfile": map[string]any{
						"computerNamePrefix":   "win",
						"windowsConfiguration": map[string]any{"provisionVMAgent": true},
					},
				},
			},
			wantCost:     wantSpotBase,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantIncluded: floatPtr(wantSpotWin),
			wantBYOL:     floatPtr(wantSpotBase),
			wantDetails:  []string{"Spot", "3 instances", "licenseType Windows_Server is Azure Hybrid Benefit"},
		},
		{
			name: "Linux scale set stays Linux capacity 3",
			attrs: map[string]any{
				"location": testVMRegion,
				"sku":      map[string]any{"name": testVMSKU, "capacity": capacity},
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"computerNamePrefix": "lin",
						"linuxConfiguration": map[string]any{"disablePasswordAuthentication": true},
					},
				},
			},
			wantCost:     wantBaseMonthly,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED,
			wantDetails:  []string{"On-demand", "3 instances"},
			forbidDetail: "Azure Hybrid Benefit",
		},
		{
			name: "null windowsConfiguration stays Linux capacity 3",
			attrs: map[string]any{
				"location": testVMRegion,
				"sku":      map[string]any{"name": testVMSKU, "capacity": capacity},
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"computerNamePrefix":   "lin",
						"windowsConfiguration": nil,
					},
				},
			},
			wantCost:     wantBaseMonthly,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED,
			wantDetails:  []string{"On-demand", "3 instances"},
			forbidDetail: "Azure Hybrid Benefit",
		},
		{
			name: "empty list windowsConfiguration stays Linux capacity 3",
			attrs: map[string]any{
				"location": testVMRegion,
				"sku":      map[string]any{"name": testVMSKU, "capacity": capacity},
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"computerNamePrefix":   "lin",
						"windowsConfiguration": []any{},
					},
				},
			},
			wantCost:     wantBaseMonthly,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED,
			wantDetails:  []string{"On-demand", "3 instances"},
			forbidDetail: "Azure Hybrid Benefit",
		},
		{
			name: "hostile userData string stays Linux capacity 3",
			attrs: map[string]any{
				"location": testVMRegion,
				"sku":      map[string]any{"name": testVMSKU, "capacity": capacity},
				"virtualMachineProfile": map[string]any{
					"osProfile": map[string]any{
						"computerNamePrefix": "lin",
						"linuxConfiguration": map[string]any{"disablePasswordAuthentication": true},
					},
					"userData": "foo windowsConfiguration:map[a:b]",
				},
			},
			wantCost:     wantBaseMonthly,
			wantModel:    finfocusv1.LicenseModel_LICENSE_MODEL_UNSPECIFIED,
			wantDetails:  []string{"On-demand", "3 instances"},
			forbidDetail: "Azure Hybrid Benefit",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			calc := newPricingCalc(t, d2sv5EastUSRows())

			desc := &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: nativeVMSS,
				Region:       testVMRegion,
				Sku:          testVMSKU,
				Tags:         tt.tags,
			}
			if tt.attrs != nil {
				desc.Attributes = mustAttributes(t, tt.attrs)
			}
			projResp, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
				Resource: desc,
			})
			if err != nil {
				t.Fatalf("GetProjectedCost() error = %v", err)
			}
			if math.Abs(projResp.GetCostPerMonth()-tt.wantCost) > 1e-9 {
				t.Fatalf("GetProjectedCost() cost = %v, want %v", projResp.GetCostPerMonth(), tt.wantCost)
			}
			assertProjectedLicense(t, projResp, tt.wantModel, tt.wantIncluded, tt.wantBYOL)
			for _, snippet := range tt.wantDetails {
				if !strings.Contains(projResp.GetBillingDetail(), snippet) {
					t.Errorf("billing_detail = %q, want substring %q", projResp.GetBillingDetail(), snippet)
				}
			}
			if tt.forbidDetail != "" && strings.Contains(projResp.GetBillingDetail(), tt.forbidDetail) {
				t.Errorf("billing_detail = %q, did not want %q", projResp.GetBillingDetail(), tt.forbidDetail)
			}

			if tt.attrs != nil {
				estResp, estErr := calc.EstimateCost(
					context.Background(),
					newEstimateCostRequest(t, nativeVMSS, tt.attrs),
				)
				if estErr != nil {
					t.Fatalf("EstimateCost() error = %v", estErr)
				}
				if math.Abs(estResp.GetCostMonthly()-tt.wantCost) > 1e-9 {
					t.Fatalf("EstimateCost() cost = %v, want %v", estResp.GetCostMonthly(), tt.wantCost)
				}
				assertEstimateLicense(t, estResp, tt.wantModel, tt.wantIncluded, tt.wantBYOL)
			}
		})
	}

	t.Run("Windows scale set without Windows row returns NotFound on both RPCs", func(t *testing.T) {
		t.Parallel()
		calc := newPricingCalc(t, []azureclient.PriceItem{
			d2sv5Row("Virtual Machines Dsv5 Series", "D2s v5", testVMBaseHourly, "USD"),
		})
		attrs := map[string]any{
			"location": testVMRegion,
			"sku":      map[string]any{"name": testVMSKU, "capacity": capacity},
			"virtualMachineProfile": map[string]any{
				"osProfile": map[string]any{
					"windowsConfiguration": map[string]any{"provisionVMAgent": true},
				},
			},
		}
		_, projErr := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
			Resource: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: nativeVMSS,
				Region:       testVMRegion,
				Sku:          testVMSKU,
				Attributes:   mustAttributes(t, attrs),
			},
		})
		if status.Code(projErr) != codes.NotFound {
			t.Fatalf("GetProjectedCost() code = %s, want NotFound (%v)", status.Code(projErr), projErr)
		}
		_, estErr := calc.EstimateCost(context.Background(), newEstimateCostRequest(t, nativeVMSS, attrs))
		if status.Code(estErr) != codes.NotFound {
			t.Fatalf("EstimateCost() code = %s, want NotFound (%v)", status.Code(estErr), estErr)
		}
	})
}
