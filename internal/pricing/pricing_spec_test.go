package pricing

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rs/zerolog"
	"github.com/rshade/finfocus-spec/sdk/go/pluginsdk"
	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"
	plugintesting "github.com/rshade/finfocus-spec/sdk/go/testing"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/rshade/finfocus-plugin-azure-public/internal/azureclient"
)

const (
	specBillingPerHour    = "per_hour"
	specBillingPerGBMonth = "per_gb_month"
	specBillingPerMonth   = "per_month"
	specBillingPerSecond  = "per_second"
	specUnitHour          = "hour"
	specUnitGBMonth       = "GB-month"
	specUnitMonth         = "Month"
	specSourceRetail      = "azure-retail-prices"
)

type pricingSpecWant struct {
	billingMode string
	unit        string
	rate        float64
	hints       map[string]string
	reject      []float64
	zeroCost    bool
}

type pricingSpecFX struct {
	vmB1s        []azureclient.PriceItem
	vm           []azureclient.PriceItem
	disk         []azureclient.PriceItem
	blob         []azureclient.PriceItem
	storage      []azureclient.PriceItem
	app          []azureclient.PriceItem
	functions    []azureclient.PriceItem
	aks          []azureclient.PriceItem
	sqlCompute   []azureclient.PriceItem
	sqlStorage   []azureclient.PriceItem
	sqlLicense   []azureclient.PriceItem
	postgresFlex []azureclient.PriceItem
	mysqlFlex    []azureclient.PriceItem
	redis        []azureclient.PriceItem
	acr          []azureclient.PriceItem
	aiDeployment []azureclient.PriceItem
	cosmos       []azureclient.PriceItem
	loadBalancer []azureclient.PriceItem
	natGateway   []azureclient.PriceItem
	publicIP     []azureclient.PriceItem
	appGateway   []azureclient.PriceItem
	firewall     []azureclient.PriceItem
	bastion      []azureclient.PriceItem
	vpnGateway   []azureclient.PriceItem

	vmItem            azureclient.PriceItem
	diskItem          azureclient.PriceItem
	blobItem          azureclient.PriceItem
	storageItem       azureclient.PriceItem
	appItem           azureclient.PriceItem
	execItem          azureclient.PriceItem
	gbItem            azureclient.PriceItem
	vcpuItem          azureclient.PriceItem
	memoryItem        azureclient.PriceItem
	aksItem           azureclient.PriceItem
	nodeItem          azureclient.PriceItem
	sqlComputeItem    azureclient.PriceItem
	sqlStorageItem    azureclient.PriceItem
	sqlLicenseItem    azureclient.PriceItem
	pgFlexComputeItem azureclient.PriceItem
	pgFlexStorageItem azureclient.PriceItem
	myFlexComputeItem azureclient.PriceItem
	myFlexStorageItem azureclient.PriceItem
	redisCacheItem    azureclient.PriceItem
	managedRedisItem  azureclient.PriceItem
	acrItem           azureclient.PriceItem
	aiDeploymentItem  azureclient.PriceItem
	cosmosRU          azureclient.PriceItem
	cosmosStored      azureclient.PriceItem
	lbItem            azureclient.PriceItem
	natItem           azureclient.PriceItem
	publicIPItem      azureclient.PriceItem
	appGatewayItem    azureclient.PriceItem
	firewallItem      azureclient.PriceItem
	bastionItem       azureclient.PriceItem
	vpnGatewayItem    azureclient.PriceItem
}

func TestGetPricingSpecEverySupportedType(t *testing.T) {
	t.Parallel()

	fx := loadPricingSpecFX(t)
	wants := pricingSpecWants(t, fx)
	calc := newPricingSpecCalc(t, fx)
	descriptors := dryRunDescriptors()
	seen := make(map[string]struct{}, len(SupportedResourceTypes()))

	for _, resourceType := range SupportedResourceTypes() {
		t.Run(resourceType, func(t *testing.T) {
			t.Parallel()

			desc, ok := descriptors[resourceType]
			if !ok {
				t.Fatalf("no projected-cost descriptor for %s", resourceType)
			}
			want, ok := wants[resourceType]
			if !ok {
				t.Fatalf("no pricing spec expectation for %s", resourceType)
			}
			if desc.GetResourceType() != resourceType {
				t.Fatalf("descriptor type = %q, want %q", desc.GetResourceType(), resourceType)
			}

			resp, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
				Resource: desc,
			})
			if err != nil {
				t.Fatalf("GetPricingSpec() error = %v", err)
			}
			assertPricingSpec(t, resp, desc, want)
		})
		seen[resourceType] = struct{}{}
	}
	if len(seen) != len(SupportedResourceTypes()) || len(seen) != len(descriptors) || len(seen) != len(wants) {
		t.Fatalf(
			"covered %d types, supported %d, descriptors %d, expectations %d",
			len(seen),
			len(SupportedResourceTypes()),
			len(descriptors),
			len(wants),
		)
	}
}

func TestGetPricingSpecPremiumFunctions(t *testing.T) {
	t.Parallel()

	fx := loadPricingSpecFX(t)
	if fx.vcpuItem.UnitOfMeasure != "1 Hour" || fx.memoryItem.UnitOfMeasure != "1 GiB Hour" {
		t.Fatalf("premium units vcpu=%q memory=%q", fx.vcpuItem.UnitOfMeasure, fx.memoryItem.UnitOfMeasure)
	}
	if fx.vcpuItem.RetailPrice == fx.memoryItem.RetailPrice {
		t.Fatal("premium fixture cannot distinguish vcpu from memory")
	}

	calc := newPricingSpecCalc(t, fx)
	resp, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
		Resource: &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: "web/FunctionApp",
			Region:       "eastus",
			Sku:          "Premium",
			Tags: map[string]string{
				"vcpu_count": "2",
				"memory_gib": "4",
			},
		},
	})
	if err != nil {
		t.Fatalf("GetPricingSpec() error = %v", err)
	}
	assertPricingSpec(t, resp, &finfocusv1.ResourceDescriptor{
		ResourceType: "web/FunctionApp",
		Region:       "eastus",
	}, pricingSpecWant{
		billingMode: billingModePerVCPUHour,
		unit:        specUnitVCPUHour,
		rate:        fx.vcpuItem.RetailPrice,
		hints: map[string]string{
			"vcpu":       fx.vcpuItem.UnitOfMeasure,
			"memory":     fx.memoryItem.UnitOfMeasure,
			"vcpu_count": "vCPU",
			"memory_gib": "GiB",
		},
		reject: []float64{
			fx.memoryItem.RetailPrice,
			fx.vcpuItem.RetailPrice * pluginsdk.HoursPerMonth,
		},
	})
}

func TestGetPricingSpecMissingFieldNamesTheField(t *testing.T) {
	t.Parallel()

	calc := NewCalculator(zerolog.Nop())
	tests := []struct {
		name  string
		desc  *finfocusv1.ResourceDescriptor
		field string
	}{
		{
			name: "vm sku",
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "compute/VirtualMachine",
				Region:       "eastus",
			},
			field: "sku",
		},
		{
			name: "disk size",
			desc: &finfocusv1.ResourceDescriptor{
				Provider:     "azure",
				ResourceType: "storage/ManagedDisk",
				Region:       "eastus",
				Sku:          "Premium_SSD_LRS",
			},
			field: "size_gb",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
				Resource: tt.desc,
			})
			assertInvalidArgument(t, err, tt.field)
		})
	}
}

func TestGetPricingSpecUnsupportedType(t *testing.T) {
	t.Parallel()

	calc := NewCalculator(zerolog.Nop())
	_, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
		Resource: &finfocusv1.ResourceDescriptor{
			Provider:     "azure",
			ResourceType: "compute/VirtualMachineScaleSet",
			Region:       "eastus",
			Sku:          "Standard_B1s",
		},
	})
	if status.Code(err) != codes.Unimplemented {
		t.Fatalf("code = %s, want Unimplemented (%v)", status.Code(err), err)
	}
	if !strings.Contains(status.Convert(err).Message(), "compute/VirtualMachineScaleSet") {
		t.Fatalf("message %q does not name the type", status.Convert(err).Message())
	}
}

func TestGetPricingSpecNilClientNamesTask(t *testing.T) {
	t.Parallel()

	calc := NewCalculator(zerolog.Nop())
	_, err := calc.GetPricingSpec(context.Background(), &finfocusv1.GetPricingSpecRequest{
		Resource: dryRunDescriptors()["compute/VirtualMachine"],
	})
	if status.Code(err) != codes.Unimplemented {
		t.Fatalf("code = %s, want Unimplemented (%v)", status.Code(err), err)
	}
	if !strings.Contains(status.Convert(err).Message(), "AZ-2.11") {
		t.Fatalf("message %q does not name AZ-2.11", status.Convert(err).Message())
	}
}

func assertPricingSpec(
	t *testing.T,
	resp *finfocusv1.GetPricingSpecResponse,
	desc *finfocusv1.ResourceDescriptor,
	want pricingSpecWant,
) {
	t.Helper()

	if resp == nil || resp.GetSpec() == nil {
		t.Fatal("spec is nil")
	}
	spec := resp.GetSpec()
	if err := plugintesting.ValidatePricingSpec(spec); err != nil {
		t.Fatalf("ValidatePricingSpec() error = %v", err)
	}
	if spec.GetProvider() != "azure" {
		t.Fatalf("provider = %q, want azure", spec.GetProvider())
	}
	if spec.GetResourceType() != desc.GetResourceType() {
		t.Fatalf("resource_type = %q, want %q", spec.GetResourceType(), desc.GetResourceType())
	}
	if spec.GetCurrency() != "USD" {
		t.Fatalf("currency = %q, want USD", spec.GetCurrency())
	}
	if spec.GetSource() != specSourceRetail {
		t.Fatalf("source = %q, want %s", spec.GetSource(), specSourceRetail)
	}
	if spec.GetRegion() != desc.GetRegion() {
		t.Fatalf("region = %q, want %q", spec.GetRegion(), desc.GetRegion())
	}
	if !want.zeroCost && spec.GetSku() == "" {
		t.Fatal("sku is empty")
	}
	if spec.GetBillingMode() != want.billingMode {
		t.Fatalf("billing_mode = %q, want %q", spec.GetBillingMode(), want.billingMode)
	}
	if spec.GetUnit() != want.unit {
		t.Fatalf("unit = %q, want %q", spec.GetUnit(), want.unit)
	}
	if want.zeroCost {
		if spec.GetRatePerUnit() != 0 {
			t.Fatalf("rate_per_unit = %v, want 0", spec.GetRatePerUnit())
		}
		if len(spec.GetAssumptions()) != 1 {
			t.Fatalf("assumptions = %v, want 1", spec.GetAssumptions())
		}
	} else if spec.GetRatePerUnit() == 0 {
		t.Fatal("rate_per_unit is zero")
	}
	if math.Abs(spec.GetRatePerUnit()-want.rate) > 1e-9 {
		t.Fatalf("rate_per_unit = %v, want meter retail %v", spec.GetRatePerUnit(), want.rate)
	}
	for _, other := range want.reject {
		if math.Abs(other-want.rate) <= 1e-9 {
			t.Fatalf("fixture cannot distinguish retail %v from %v", want.rate, other)
		}
		if math.Abs(spec.GetRatePerUnit()-other) <= 1e-9 {
			t.Fatalf("rate_per_unit = %v, want meter retail %v", spec.GetRatePerUnit(), want.rate)
		}
	}
	assertMetricHints(t, spec.GetMetricHints(), want.hints)
}

func assertMetricHints(t *testing.T, hints []*finfocusv1.UsageMetricHint, want map[string]string) {
	t.Helper()

	if len(hints) != len(want) {
		t.Fatalf("metric_hints = %v, want %v", hints, want)
	}
	got := make(map[string]string, len(hints))
	for _, hint := range hints {
		if _, dup := got[hint.GetMetric()]; dup {
			t.Fatalf("duplicate metric %q", hint.GetMetric())
		}
		got[hint.GetMetric()] = hint.GetUnit()
	}
	for metric, unit := range want {
		if got[metric] != unit {
			t.Fatalf("metric %s unit = %q, want %q (all %v)", metric, got[metric], unit, got)
		}
	}
}

func pricingSpecWants(t *testing.T, fx pricingSpecFX) map[string]pricingSpecWant {
	t.Helper()

	wants := map[string]pricingSpecWant{}
	addComputeStorageWants(t, fx, wants)
	addPlatformWants(t, fx, wants)
	addDataWants(t, fx, wants)
	for _, entry := range zeroCostResources {
		wants[entry.canonical] = pricingSpecWant{
			billingMode: billingModeZeroCost,
			unit:        "",
			rate:        0,
			zeroCost:    true,
		}
	}
	return wants
}

func addComputeStorageWants(t *testing.T, fx pricingSpecFX, wants map[string]pricingSpecWant) {
	t.Helper()

	requireUSD(t, fx.vmItem, fx.diskItem, fx.blobItem, fx.storageItem)
	if fx.vmItem.UnitOfMeasure != "1 Hour" {
		t.Fatalf("vm unit = %q", fx.vmItem.UnitOfMeasure)
	}
	if fx.blobItem.UnitOfMeasure != "1 GB/Month" || fx.storageItem.UnitOfMeasure != "1 GB/Month" {
		t.Fatalf("blob unit = %q storage unit = %q", fx.blobItem.UnitOfMeasure, fx.storageItem.UnitOfMeasure)
	}

	wants["compute/VirtualMachine"] = hourlySpec(fx.vmItem, map[string]string{
		"compute": fx.vmItem.UnitOfMeasure,
	})
	wants["storage/ManagedDisk"] = monthSpec(fx.diskItem, map[string]string{
		"storage": fx.diskItem.UnitOfMeasure,
		"size_gb": "GB",
	})
	wants["storage/BlobStorage"] = gbMonthSpec(fx.blobItem, map[string]string{
		"storage": fx.blobItem.UnitOfMeasure,
		"size_gb": "GB",
	}, fx.blobItem.RetailPrice*100)
	wants["storage/StorageAccount"] = gbMonthSpec(fx.storageItem, map[string]string{
		"storage": fx.storageItem.UnitOfMeasure,
		"size_gb": "GB",
	}, fx.storageItem.RetailPrice*100)
}

func addPlatformWants(t *testing.T, fx pricingSpecFX, wants map[string]pricingSpecWant) {
	t.Helper()

	requireUSD(
		t,
		fx.appItem,
		fx.execItem,
		fx.gbItem,
		fx.aksItem,
		fx.nodeItem,
		fx.lbItem,
		fx.natItem,
		fx.publicIPItem,
		fx.appGatewayItem,
		fx.firewallItem,
		fx.bastionItem,
		fx.vpnGatewayItem,
	)
	if fx.appItem.UnitOfMeasure != "1 Hour" ||
		fx.aksItem.UnitOfMeasure != "1 Hour" ||
		fx.nodeItem.UnitOfMeasure != "1 Hour" {
		t.Fatalf(
			"hour units app=%q aks=%q node=%q",
			fx.appItem.UnitOfMeasure,
			fx.aksItem.UnitOfMeasure,
			fx.nodeItem.UnitOfMeasure,
		)
	}
	if fx.execItem.UnitOfMeasure != "10" || fx.gbItem.UnitOfMeasure != "1 GB Second" {
		t.Fatalf("function units exec=%q gb=%q", fx.execItem.UnitOfMeasure, fx.gbItem.UnitOfMeasure)
	}
	if fx.aksItem.RetailPrice == fx.nodeItem.RetailPrice {
		t.Fatal("aks fixture cannot distinguish control plane from the node")
	}

	wants["web/AppServicePlan"] = hourlySpec(fx.appItem, map[string]string{
		"compute":     fx.appItem.UnitOfMeasure,
		"workerCount": "count",
	})
	wants["web/FunctionApp"] = pricingSpecWant{
		billingMode: specBillingPerSecond,
		unit:        specUnitGBSecond,
		rate:        fx.gbItem.RetailPrice,
		hints: map[string]string{
			"executions": fx.execItem.UnitOfMeasure,
			"gb_seconds": fx.gbItem.UnitOfMeasure,
		},
		reject: []float64{0, fx.execItem.RetailPrice, fx.gbItem.RetailPrice * pluginsdk.HoursPerMonth},
	}
	wants["network/LoadBalancer"] = hourlySpec(fx.lbItem, map[string]string{
		"rules":             fx.lbItem.UnitOfMeasure,
		"rule_count":        "count",
		"data_processed_gb": "GB",
	})
	wants["network/NatGateway"] = hourlySpec(fx.natItem, map[string]string{
		"gateway":           fx.natItem.UnitOfMeasure,
		"data_processed_gb": "GB",
	})
	wants["network/PublicIPAddress"] = hourlySpec(fx.publicIPItem, map[string]string{
		"public_ip": fx.publicIPItem.UnitOfMeasure,
	})
	wants["network/ApplicationGateway"] = hourlySpec(fx.appGatewayItem, map[string]string{
		"fixed":                              fx.appGatewayItem.UnitOfMeasure,
		"sku.capacity":                       "count",
		"autoscaleConfiguration.minCapacity": "count",
	})
	wants["network/AzureFirewall"] = hourlySpec(fx.firewallItem, map[string]string{
		"deployment":        fx.firewallItem.UnitOfMeasure,
		"data_processed_gb": "GB",
	})
	wants["network/BastionHost"] = hourlySpec(fx.bastionItem, map[string]string{
		"gateway":    fx.bastionItem.UnitOfMeasure,
		"scaleUnits": "count",
	})
	wants["network/VirtualNetworkGateway"] = hourlySpec(fx.vpnGatewayItem, map[string]string{
		"gateway": fx.vpnGatewayItem.UnitOfMeasure,
	})
	wants["containerservice/KubernetesCluster"] = pricingSpecWant{
		billingMode: specBillingPerHour,
		unit:        specUnitHour,
		rate:        fx.aksItem.RetailPrice,
		hints: map[string]string{
			"control_plane":     fx.aksItem.UnitOfMeasure,
			"node_pool_pool_1":  fx.nodeItem.UnitOfMeasure,
			"node_pool_pool_2":  fx.nodeItem.UnitOfMeasure,
			"node_pool_N_count": "count",
		},
		reject: []float64{
			fx.nodeItem.RetailPrice,
			fx.aksItem.RetailPrice * pluginsdk.HoursPerMonth,
		},
	}
}

func addDataWants(t *testing.T, fx pricingSpecFX, wants map[string]pricingSpecWant) {
	t.Helper()

	requireUSD(t, fx.sqlComputeItem, fx.sqlStorageItem, fx.sqlLicenseItem, fx.cosmosRU, fx.cosmosStored)
	if fx.sqlComputeItem.UnitOfMeasure != "1 Hour" || fx.sqlStorageItem.UnitOfMeasure != "1 GB/Month" {
		t.Fatalf("sql units compute=%q storage=%q", fx.sqlComputeItem.UnitOfMeasure, fx.sqlStorageItem.UnitOfMeasure)
	}
	if fx.cosmosRU.UnitOfMeasure != "1/Hour" || fx.cosmosStored.UnitOfMeasure != "1 GB/Month" {
		t.Fatalf("cosmos units ru=%q storage=%q", fx.cosmosRU.UnitOfMeasure, fx.cosmosStored.UnitOfMeasure)
	}

	sqlIncludedRate := fx.sqlComputeItem.RetailPrice + fx.sqlLicenseItem.RetailPrice*float64(sqlTestVCores)
	wants["sql/Database"] = pricingSpecWant{
		billingMode: specBillingPerHour,
		unit:        specUnitHour,
		rate:        sqlIncludedRate,
		hints: map[string]string{
			"compute":         fx.sqlComputeItem.UnitOfMeasure,
			"storage":         fx.sqlStorageItem.UnitOfMeasure,
			sqlTestLicenseKey: fx.sqlLicenseItem.UnitOfMeasure,
			"size_gb":         "GB",
		},
		reject: []float64{
			fx.sqlComputeItem.RetailPrice,
			fx.sqlStorageItem.RetailPrice,
			sqlIncludedRate * pluginsdk.HoursPerMonth,
		},
	}
	wants["database/PostgreSQLFlexibleServer"] = pricingSpecWant{
		billingMode: specBillingPerHour,
		unit:        specUnitHour,
		rate:        fx.pgFlexComputeItem.RetailPrice,
		hints: map[string]string{
			"compute": fx.pgFlexComputeItem.UnitOfMeasure,
			"storage": fx.pgFlexStorageItem.UnitOfMeasure,
			"size_gb": "GB",
		},
		reject: []float64{
			fx.pgFlexStorageItem.RetailPrice,
			fx.pgFlexComputeItem.RetailPrice * pluginsdk.HoursPerMonth,
		},
	}
	myFlexRate := fx.myFlexComputeItem.RetailPrice * 4
	wants["database/MySQLFlexibleServer"] = pricingSpecWant{
		billingMode: specBillingPerHour,
		unit:        specUnitHour,
		rate:        myFlexRate,
		hints: map[string]string{
			"compute": fx.myFlexComputeItem.UnitOfMeasure,
			"storage": fx.myFlexStorageItem.UnitOfMeasure,
			"size_gb": "GB",
		},
		reject: []float64{
			fx.myFlexStorageItem.RetailPrice,
			myFlexRate * pluginsdk.HoursPerMonth,
		},
	}
	wants["cache/Redis"] = hourlySpec(fx.redisCacheItem, map[string]string{
		"compute":            fx.redisCacheItem.UnitOfMeasure,
		"shardCount":         "count",
		"replicasPerPrimary": "count",
	})
	managedRedisHARate := managedRedisHANodes * fx.managedRedisItem.RetailPrice
	wants["cache/ManagedRedis"] = pricingSpecWant{
		billingMode: specBillingPerHour,
		unit:        specUnitHour,
		rate:        managedRedisHARate,
		hints: map[string]string{
			"compute":           fx.managedRedisItem.UnitOfMeasure,
			"high_availability": fx.managedRedisItem.UnitOfMeasure,
		},
		reject: []float64{
			fx.managedRedisItem.RetailPrice,
			managedRedisHARate * pluginsdk.HoursPerMonth,
		},
	}
	wants["containerregistry/Registry"] = pricingSpecWant{
		billingMode: billingModePerDay,
		unit:        specUnitDayName,
		rate:        fx.acrItem.RetailPrice,
		hints: map[string]string{
			"registry": fx.acrItem.UnitOfMeasure,
			"size_gb":  "GB",
		},
		reject: []float64{
			fx.acrItem.RetailPrice * pluginsdk.HoursPerMonth,
		},
	}
	aiDeploymentRate := 10 * fx.aiDeploymentItem.RetailPrice
	wants["cognitiveservices/Deployment"] = pricingSpecWant{
		billingMode: specBillingPerHour,
		unit:        specUnitHour,
		rate:        aiDeploymentRate,
		hints: map[string]string{
			aiDeploymentComponentUnits: fx.aiDeploymentItem.UnitOfMeasure,
			skuCapacityTag:             "count",
		},
		reject: []float64{
			fx.aiDeploymentItem.RetailPrice,
			aiDeploymentRate * pluginsdk.HoursPerMonth,
		},
	}
	wants["cosmosdb/Account"] = pricingSpecWant{
		billingMode: billingModePerRU,
		unit:        "100 RU/s per hour",
		rate:        fx.cosmosRU.RetailPrice,
		hints: map[string]string{
			"ru":            fx.cosmosRU.UnitOfMeasure,
			"storage":       fx.cosmosStored.UnitOfMeasure,
			"ru_per_second": "RU/s",
			"size_gb":       "GB",
		},
		reject: []float64{
			fx.cosmosStored.RetailPrice,
			fx.cosmosRU.RetailPrice * pluginsdk.HoursPerMonth,
		},
	}
}

func hourlySpec(item azureclient.PriceItem, hints map[string]string) pricingSpecWant {
	return pricingSpecWant{
		billingMode: specBillingPerHour,
		unit:        specUnitHour,
		rate:        item.RetailPrice,
		hints:       hints,
		reject:      []float64{item.RetailPrice * pluginsdk.HoursPerMonth},
	}
}

func monthSpec(item azureclient.PriceItem, hints map[string]string) pricingSpecWant {
	return pricingSpecWant{
		billingMode: specBillingPerMonth,
		unit:        specUnitMonth,
		rate:        item.RetailPrice,
		hints:       hints,
		reject: []float64{
			item.RetailPrice * pluginsdk.HoursPerMonth,
			item.RetailPrice * 100,
		},
	}
}

func gbMonthSpec(item azureclient.PriceItem, hints map[string]string, other float64) pricingSpecWant {
	return pricingSpecWant{
		billingMode: specBillingPerGBMonth,
		unit:        specUnitGBMonth,
		rate:        item.RetailPrice,
		hints:       hints,
		reject:      []float64{other},
	}
}

func requireUSD(t *testing.T, items ...azureclient.PriceItem) {
	t.Helper()

	for _, item := range items {
		if item.CurrencyCode != "USD" || item.RetailPrice == 0 {
			t.Fatalf(
				"fixture currency=%q retail=%v, want USD and a non-zero retail price",
				item.CurrencyCode,
				item.RetailPrice,
			)
		}
	}
}

func loadPricingSpecFX(t *testing.T) pricingSpecFX {
	t.Helper()

	vm := loadSpotRetailFixture(t)
	storage := loadStorageAccountFixture(t)
	app := loadRetailFixture(t, appServiceFixturePath)
	functions := loadRetailFixture(t, functionsFixturePath)
	aks := loadRetailFixture(t, aksFixturePath)
	sqlCompute, sqlStorage := loadSQLFixtures(t)
	sqlLicense := loadSQLLicenseFixture(t)
	postgresFlex := postgresFlexEastUSFixture()
	mysqlFlex := mysqlFlexEastUSFixture()
	pgFlexCompute, err := selectFlexCompute(postgresFlex, postgresFlexEngine(), flexServerSpec{
		size: "Standard_D4ds_v5", shortSize: "D4ds_v5", series: "Ddsv5", tier: flexTierGeneralPurpose, vcores: 4,
	}, "eastus")
	if err != nil {
		t.Fatalf("selectFlexCompute(postgres): %v", err)
	}
	pgFlexStorage, err := selectFlexStorage(postgresFlex, postgresFlexEngine())
	if err != nil {
		t.Fatalf("selectFlexStorage(postgres): %v", err)
	}
	myFlexCompute, err := selectFlexCompute(mysqlFlex, mysqlFlexEngine(), flexServerSpec{
		size: "Standard_D4ds_v5", shortSize: "D4ds_v5", series: "Ddsv5", tier: flexTierGeneralPurpose, vcores: 4,
	}, "eastus")
	if err != nil {
		t.Fatalf("selectFlexCompute(mysql): %v", err)
	}
	myFlexStorage, err := selectFlexStorage(mysqlFlex, mysqlFlexEngine())
	if err != nil {
		t.Fatalf("selectFlexStorage(mysql): %v", err)
	}
	redis := managedRedisEastUSFixture()
	redisCacheItem, err := selectExactMeter(redis, exactMeterSpec{
		service: redisServiceName, product: redisProductStandard,
		sku: "C1", exactSKU: true, meter: "C1 Cache", unit: appServiceUnitHour,
	})
	if err != nil {
		t.Fatalf("selectExactMeter(redisCache): %v", err)
	}
	managedRedisItem, err := selectExactMeter(redis, exactMeterSpec{
		service: redisServiceName, product: managedRedisProductBalanced,
		sku: "B10", exactSKU: true, meter: "B10 Cache Instance", unit: appServiceUnitHour,
	})
	if err != nil {
		t.Fatalf("selectExactMeter(managedRedis): %v", err)
	}
	acr := containerRegistryEastUSFixture()
	acrItem, err := selectExactMeter(acr, exactMeterSpec{
		service: acrServiceName, product: acrProductName,
		sku: acrTierPremium, exactSKU: true, meter: "Premium Registry Unit", unit: acrUnitPerDay,
	})
	if err != nil {
		t.Fatalf("selectExactMeter(acr): %v", err)
	}
	aiDeployment := aiDeploymentEastUSFixture()
	aiDeploymentItem, err := selectExactMeter(aiDeployment, exactMeterSpec{
		service: aiDeploymentServiceName, product: aiDeploymentProductOpenAI,
		sku: aiDeploymentRetailRegional, exactSKU: true, meter: aiDeploymentMeterRegional, unit: cosmosUnitPerHour,
	})
	if err != nil {
		t.Fatalf("selectExactMeter(aiDeployment): %v", err)
	}
	cosmos := loadRetailFixture(t, cosmosTestFile)
	loadBalancer := loadRetailFixture(t, loadBalancerFixturePath)
	natGateway := natGatewayGlobalFixture()
	publicIP := publicIPFixture("eastus", false)
	natItem, err := selectNATGatewayMeter(natGateway, natGatewayMeterGateway, appServiceUnitHour)
	if err != nil {
		t.Fatalf("selectNATGatewayMeter: %v", err)
	}
	publicIPItem, err := selectPublicIPMeter(publicIP, publicIPSpec{
		retailSKU: publicIPSKUStandard,
		meterName: publicIPMeterStandardStatic,
	})
	if err != nil {
		t.Fatalf("selectPublicIPMeter: %v", err)
	}
	appGateway := appGatewayFixture("eastus")
	appGatewayItem, err := selectExactMeter(appGateway, appGatewayMeterSpec(appGatewaySpec{
		product:   appGatewayProductStandardV2,
		retailSKU: appGatewayRetailSKUStandard,
	}, appGatewayMeterStandardFixed))
	if err != nil {
		t.Fatalf("selectExactMeter(appGateway): %v", err)
	}
	firewall := firewallFixture("eastus")
	firewallItem, err := selectExactMeter(firewall, firewallMeterSpec(firewallSpec{
		retailSKU: firewallTierStandard,
	}, "Standard Deployment", appServiceUnitHour))
	if err != nil {
		t.Fatalf("selectExactMeter(firewall): %v", err)
	}
	bastion := bastionFixture("eastus")
	bastionItem, err := selectExactMeter(bastion, bastionMeterSpec(bastionSKUStandard, bastionMeterStandardGateway))
	if err != nil {
		t.Fatalf("selectExactMeter(bastion): %v", err)
	}
	vpnGateway := vpnGatewayFixture("eastus", true)
	vpnGatewayItem, err := selectExactMeter(vpnGateway, vpnGatewayMeterSpec(vpnGatewaySpec{
		sku:       "VpnGw1",
		meterName: "VpnGw1",
	}))
	if err != nil {
		t.Fatalf("selectExactMeter(vpnGateway): %v", err)
	}

	vmItem := azureclient.PriceItem{
		CurrencyCode:  "USD",
		ArmSkuName:    "Standard_B1s",
		ProductName:   "Virtual Machines B Series",
		MeterName:     "B1s",
		UnitOfMeasure: "1 Hour",
		Type:          "Consumption",
		RetailPrice:   0.0104,
	}
	diskItem := azureclient.PriceItem{
		CurrencyCode:  "USD",
		MeterName:     "P10 LRS Disk",
		UnitOfMeasure: "1/Month",
		RetailPrice:   19.71,
	}
	blobItem := azureclient.PriceItem{
		CurrencyCode:  "USD",
		MeterName:     "Hot LRS Data Stored",
		UnitOfMeasure: "1 GB/Month",
		RetailPrice:   0.0208,
	}

	return pricingSpecFX{
		vmB1s: []azureclient.PriceItem{
			{
				CurrencyCode:  "USD",
				ProductName:   "Virtual Machines B Series Windows",
				MeterName:     "B1s",
				UnitOfMeasure: "1 Hour",
				Type:          "Consumption",
				RetailPrice:   0.0192,
			},
			vmItem,
		},
		vm: vm.Items,
		disk: []azureclient.PriceItem{
			{MeterName: "P4 LRS Disk", RetailPrice: 5.28, CurrencyCode: "USD", UnitOfMeasure: "1/Month"},
			diskItem,
		},
		blob: []azureclient.PriceItem{
			{MeterName: "Hot LRS Write Operations", RetailPrice: 0.0001, CurrencyCode: "USD", UnitOfMeasure: "10K"},
			blobItem,
		},
		storage:      storage.Items,
		app:          app.Items,
		functions:    functions.Items,
		aks:          aks.Items,
		sqlCompute:   sqlCompute.Items,
		sqlStorage:   sqlStorage.Items,
		sqlLicense:   sqlLicense.Items,
		postgresFlex: postgresFlex,
		mysqlFlex:    mysqlFlex,
		redis:        redis,
		acr:          acr,
		aiDeployment: aiDeployment,
		cosmos:       cosmos.Items,
		loadBalancer: loadBalancer.Items,
		natGateway:   natGateway,
		publicIP:     publicIP,
		appGateway:   appGateway,
		firewall:     firewall,
		bastion:      bastion,
		vpnGateway:   vpnGateway,
		vmItem:       vmItem,
		diskItem:     diskItem,
		blobItem:     blobItem,
		storageItem:  fixtureStorageBaseItem(t, storage.Items, "Hot LRS"),
		appItem:      fixtureAppPlan(t, app.Items, "P1v3", false),
		execItem:     fixturePositiveMeter(t, functions.Items, "Functions", "Standard Total Executions", "10"),
		gbItem:       fixturePositiveMeter(t, functions.Items, "Functions", "Standard Execution Time", "1 GB Second"),
		vcpuItem:     fixturePositiveMeter(t, functions.Items, "Premium Functions", "Premium vCPU Duration", "1 Hour"),
		memoryItem: fixturePositiveMeter(
			t, functions.Items, "Premium Functions", "Premium Memory Duration", "1 GiB Hour",
		),
		aksItem:  requireOpenAKSMeter(t, aks.Items, aksStandardMeter),
		nodeItem: fixtureVMItem(t, vm.Items, false),
		sqlComputeItem: requireSQLItem(
			t,
			sqlCompute.Items,
			sqlTestComputeProduct,
			"2 vCore",
			sqlTestMeterVCore,
			sqlTestUnitHour,
		),
		sqlStorageItem: requireSQLItem(
			t,
			sqlStorage.Items,
			sqlTestStorageProduct,
			sqlTestStorageSKU,
			sqlTestMeterStored,
			sqlTestUnitGBMonth,
		),
		sqlLicenseItem:    requireSQLLicenseItem(t, sqlLicense.Items, "Global"),
		pgFlexComputeItem: pgFlexCompute.item,
		pgFlexStorageItem: pgFlexStorage,
		myFlexComputeItem: myFlexCompute.item,
		myFlexStorageItem: myFlexStorage,
		redisCacheItem:    redisCacheItem,
		managedRedisItem:  managedRedisItem,
		acrItem:           acrItem,
		aiDeploymentItem:  aiDeploymentItem,
		cosmosRU: requireCosmosItem(
			t, cosmos.Items, cosmosTestProduct, cosmosTestSKURU, cosmosTestMeterRU, cosmosTestUnitHour,
		),
		cosmosStored: requireCosmosItem(
			t, cosmos.Items, cosmosTestProduct, cosmosTestSKURU, cosmosTestMeterStored, cosmosTestUnitGBMonth,
		),
		lbItem: requireLoadBalancerMeter(
			t, loadBalancer.Items, loadBalancerMeterIncluded, appServiceUnitHour,
		),
		natItem:        natItem,
		publicIPItem:   publicIPItem,
		appGatewayItem: appGatewayItem,
		firewallItem:   firewallItem,
		bastionItem:    bastionItem,
		vpnGatewayItem: vpnGatewayItem,
	}
}

func newPricingSpecCalc(t *testing.T, fx pricingSpecFX) *Calculator {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filter := r.URL.Query().Get("$filter")
		items := pricingSpecItems(filter, fx)
		if items == nil {
			t.Errorf("unexpected price filter %s", filter)
		}
		resp := azureclient.PriceResponse{Items: items, Count: len(items)}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			t.Errorf("encode response: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	cached := newCalculatorTestCachedClient(t, server.URL)
	t.Cleanup(func() { cached.Close() })
	return NewCalculator(zerolog.Nop(), cached)
}

func pricingSpecItems(filter string, fx pricingSpecFX) []azureclient.PriceItem {
	switch {
	case strings.Contains(filter, "Azure Kubernetes Service"):
		return fx.aks
	case strings.Contains(filter, "Virtual Machines") && strings.Contains(filter, "Standard_B1s"):
		return fx.vmB1s
	case strings.Contains(filter, "Virtual Machines"):
		return fx.vm
	case strings.Contains(filter, "Managed Disks"), strings.Contains(filter, "Premium SSD Managed Disks"):
		return fx.disk
	case strings.Contains(filter, generalBlockBlobV2Product) && strings.Contains(filter, "skuName eq "):
		return fx.blob
	case strings.Contains(filter, generalBlockBlobV2Product):
		return fx.storage
	case strings.Contains(filter, "Azure App Service"):
		return fx.app
	case strings.Contains(filter, "serviceName eq 'Functions'"):
		return fx.functions
	default:
		return pricingSpecDataAndNetworkItems(filter, fx)
	}
}

func pricingSpecDataAndNetworkItems(filter string, fx pricingSpecFX) []azureclient.PriceItem {
	switch {
	case strings.Contains(filter, sqlTestComputeProduct):
		return fx.sqlCompute
	case strings.Contains(filter, sqlTestStorageProduct):
		return fx.sqlStorage
	case strings.Contains(filter, sqlTestLicenseProduct):
		return filterSQLLicenseRegion(filter, fx.sqlLicense)
	case strings.Contains(filter, postgresServiceName):
		return fx.postgresFlex
	case strings.Contains(filter, mysqlServiceName):
		return fx.mysqlFlex
	case strings.Contains(filter, redisServiceName):
		return fx.redis
	case strings.Contains(filter, acrServiceName):
		return fx.acr
	case strings.Contains(filter, aiDeploymentServiceName):
		return fx.aiDeployment
	case strings.Contains(filter, "Azure Cosmos DB"):
		return fx.cosmos
	case strings.Contains(filter, "Load Balancer") && strings.Contains(filter, "armRegionName eq 'Global'"):
		return fx.loadBalancer
	case strings.Contains(filter, "Load Balancer"):
		return []azureclient.PriceItem{}
	case strings.Contains(filter, "NAT Gateway") && strings.Contains(filter, "armRegionName eq 'Global'"):
		return fx.natGateway
	case strings.Contains(filter, "NAT Gateway"):
		return []azureclient.PriceItem{}
	case strings.Contains(filter, "IP Addresses"):
		return fx.publicIP
	case strings.Contains(filter, "Application Gateway"):
		return fx.appGateway
	case strings.Contains(filter, "Azure Firewall"):
		return fx.firewall
	case strings.Contains(filter, "Azure Bastion"):
		return fx.bastion
	case strings.Contains(filter, "VPN Gateway"):
		return fx.vpnGateway
	default:
		return nil
	}
}
