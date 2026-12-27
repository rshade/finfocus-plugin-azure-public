package pricing

import (
	"context"
	"slices"
	"testing"

	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const (
	nccSize          = "Standard_NCC40ads_H100_v5"
	nccRegion        = "eastus2"
	nccLinuxHourly   = 6.98
	nccWindowsHourly = 8.82
	nccLinuxSpot     = 1.289904
	nccWindowsSpot   = 1.629936
	linuxVMToken     = "azure:compute/linuxVirtualMachine:LinuxVirtualMachine"
	windowsVMToken   = "azure:compute/windowsVirtualMachine:WindowsVirtualMachine"
)

// nccEastUS2Rows holds the rows and order the Retail Prices API returned on
// 2026-12-27. Azure shortens Windows to Win for this size.
func nccEastUS2Rows() []azureclient.PriceItem {
	const (
		base    = "Virtual Machines NCCadsv5 Srs"
		windows = "Virtual Machines NCCadsv5 Srs Win"
	)
	return []azureclient.PriceItem{
		vmRow(nccSize, windows, "NCC40adsH100v5", nccWindowsHourly),
		vmRow(nccSize, windows, "NCC40adsH100v5 Spot", nccWindowsSpot),
		vmRow(nccSize, windows, "NCC40adsH100v5 Low Priority", 3.528),
		vmRow(nccSize, base, "NCC40adsH100v5 Spot", nccLinuxSpot),
		vmRow(nccSize, base, "NCC40adsH100v5", nccLinuxHourly),
		vmRow(nccSize, base, "NCC40adsH100v5 Low Priority", 1.396),
	}
}

func nccRowOrders() map[string][]azureclient.PriceItem {
	reversed := nccEastUS2Rows()
	slices.Reverse(reversed)
	return map[string][]azureclient.PriceItem{
		"Windows rows first": nccEastUS2Rows(),
		"Linux rows first":   reversed,
	}
}

func quoteNCC(
	t *testing.T, rows []azureclient.PriceItem, token string, inputs map[string]string,
) (*finfocusv1.GetProjectedCostResponse, *finfocusv1.EstimateCostResponse) {
	t.Helper()
	calc := newPricingCalc(t, rows)
	projected, err := calc.GetProjectedCost(context.Background(), &finfocusv1.GetProjectedCostRequest{
		Resource: &finfocusv1.ResourceDescriptor{
			Id: "vm", Provider: "azure", ResourceType: token,
			Region: nccRegion, Sku: nccSize, Tags: inputs,
		},
	})
	if err != nil {
		t.Fatalf("GetProjectedCost() error = %v", err)
	}

	fields := map[string]any{"location": nccRegion, "vmSize": nccSize}
	for key, value := range inputs {
		fields[key] = value
	}
	attrs, err := structpb.NewStruct(fields)
	if err != nil {
		t.Fatalf("NewStruct() error = %v", err)
	}
	estimate, err := calc.EstimateCost(context.Background(), &finfocusv1.EstimateCostRequest{
		ResourceType: token,
		Attributes:   attrs,
	})
	if err != nil {
		t.Fatalf("EstimateCost() error = %v", err)
	}
	return projected, estimate
}

func TestVMProductMatches_ProductNames_MatchGuestOS(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		product     string
		wantLinux   bool
		wantWindows bool
	}{
		{name: "base product", product: "Virtual Machines NCCadsv5 Srs", wantLinux: true},
		{name: "Win word", product: "Virtual Machines NCCadsv5 Srs Win", wantWindows: true},
		{name: "Win word in another case", product: "virtual machines nccadsv5 srs WIN ", wantWindows: true},
		{name: "Win word before the end", product: "Virtual Machines Win NCCadsv5 Srs", wantWindows: true},
		{name: "Windows", product: "Virtual Machines Dasv5 Series Windows", wantWindows: true},
		{name: "win starts another word", product: "Virtual Machines Winter Series", wantLinux: true},
		{name: "win ends another word", product: "Virtual Machines Darwin Series", wantLinux: true},
		{name: "Cloud Services", product: "Dasv5 Series Cloud Services"},
		{name: "Cloud Services with Win", product: "Dasv5 Srs CloudServices Win"},
		{name: "empty name", wantLinux: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := vmProductMatches(tt.product, false); got != tt.wantLinux {
				t.Errorf("vmProductMatches(%q, Linux) = %v, want %v", tt.product, got, tt.wantLinux)
			}
			if got := vmProductMatches(tt.product, true); got != tt.wantWindows {
				t.Errorf("vmProductMatches(%q, Windows) = %v, want %v", tt.product, got, tt.wantWindows)
			}
		})
	}
}

func TestVMQuote_WinProductName_PricesGuestRowInAnyOrder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		token    string
		priority string
		want     float64
	}{
		{name: "Linux Regular", token: linuxVMToken, priority: "Regular", want: nccLinuxHourly},
		{name: "Linux Spot", token: linuxVMToken, priority: "Spot", want: nccLinuxSpot},
		{name: "Windows Regular", token: windowsVMToken, priority: "Regular", want: nccWindowsHourly},
		{name: "Windows Spot", token: windowsVMToken, priority: "Spot", want: nccWindowsSpot},
	}
	for order, rows := range nccRowOrders() {
		for _, tt := range tests {
			t.Run(order+"/"+tt.name, func(t *testing.T) {
				t.Parallel()
				projected, estimate := quoteNCC(t, rows, tt.token, map[string]string{"priority": tt.priority})
				want := tt.want * pluginsdk.HoursPerMonth
				gotProjected, gotEstimate := projected.GetCostPerMonth(), estimate.GetCostMonthly()
				assertFloatPtr(t, "cost_per_month", &gotProjected, &want)
				assertFloatPtr(t, "cost_monthly", &gotEstimate, &want)
			})
		}
	}
}

func TestVMLicenseCosts_WinProductName_ReportsBothCosts(t *testing.T) {
	t.Parallel()

	included := nccWindowsHourly * pluginsdk.HoursPerMonth
	bringYourOwn := nccLinuxHourly * pluginsdk.HoursPerMonth
	tests := []struct {
		name      string
		inputs    map[string]string
		wantModel finfocusv1.LicenseModel
		wantCost  float64
	}{
		{
			name:      "licence included",
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_INCLUDED,
			wantCost:  included,
		},
		{
			name:      "Hybrid Benefit",
			inputs:    map[string]string{"licenseType": "Windows_Server"},
			wantModel: finfocusv1.LicenseModel_LICENSE_MODEL_BRING_YOUR_OWN,
			wantCost:  bringYourOwn,
		},
	}
	for order, rows := range nccRowOrders() {
		for _, tt := range tests {
			t.Run(order+"/"+tt.name, func(t *testing.T) {
				t.Parallel()
				projected, estimate := quoteNCC(t, rows, windowsVMToken, tt.inputs)
				gotCost := projected.GetCostPerMonth()
				assertFloatPtr(t, "cost_per_month", &gotCost, &tt.wantCost)
				assertProjectedLicense(t, projected, tt.wantModel, &included, &bringYourOwn)
				assertEstimateLicense(t, estimate, tt.wantModel, &included, &bringYourOwn)
			})
		}
	}
}
