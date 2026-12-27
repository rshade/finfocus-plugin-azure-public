package typeregistry_test

import (
	"testing"
	"time"

	finfocusv1 "github.com/rshade/finfocus-spec/sdk/go/proto/finfocus/v1"

	"github.com/rshade/finfocus-plugin-azure-public/pkg/typeregistry"
)

func expectedMappings() map[string]string {
	return map[string]string{
		"azurerm_linux_virtual_machine":                  "azure:compute/linuxVirtualMachine:LinuxVirtualMachine",
		"azurerm_windows_virtual_machine":                "azure:compute/windowsVirtualMachine:WindowsVirtualMachine",
		"azurerm_virtual_machine":                        "azure:compute/virtualMachine:VirtualMachine",
		"azurerm_linux_virtual_machine_scale_set":        "azure:compute/linuxVirtualMachineScaleSet:LinuxVirtualMachineScaleSet",
		"azurerm_windows_virtual_machine_scale_set":      "azure:compute/windowsVirtualMachineScaleSet:WindowsVirtualMachineScaleSet",
		"azurerm_orchestrated_virtual_machine_scale_set": "azure:compute/orchestratedVirtualMachineScaleSet:OrchestratedVirtualMachineScaleSet",
		"azurerm_managed_disk":                           "azure:compute/managedDisk:ManagedDisk",
		"azurerm_service_plan":                           "azure:appservice/servicePlan:ServicePlan",
		"azurerm_lb":                                     "azure:lb/loadBalancer:LoadBalancer",
		"azurerm_kubernetes_cluster":                     "azure:containerservice/kubernetesCluster:KubernetesCluster",
		"azurerm_storage_account":                        "azure:storage/account:Account",
		"azurerm_mssql_database":                         "azure:mssql/database:Database",
		"azurerm_cosmosdb_account":                       "azure:cosmosdb/account:Account",
		"azurerm_nat_gateway":                            "azure:network/natGateway:NatGateway",
		"azurerm_public_ip":                              "azure:network/publicIp:PublicIp",
		"azurerm_application_gateway":                    "azure:network/applicationGateway:ApplicationGateway",
		"azurerm_firewall":                               "azure:network/firewall:Firewall",
		"azurerm_bastion_host":                           "azure:compute/bastionHost:BastionHost",
		"azurerm_virtual_network_gateway":                "azure:network/virtualNetworkGateway:VirtualNetworkGateway",
		"azurerm_container_registry":                     "azure:containerservice/registry:Registry",
		"azurerm_postgresql_flexible_server":             "azure:postgresql/flexibleServer:FlexibleServer",
		"azurerm_mysql_flexible_server":                  "azure:mysql/flexibleServer:FlexibleServer",
		"azurerm_redis_cache":                            "azure:redis/cache:Cache",
		"azurerm_managed_redis":                          "azure:managedredis/managedRedis:ManagedRedis",
		"azurerm_cognitive_deployment":                   "azure:cognitive/deployment:Deployment",
		"azurerm_resource_group":                         "azure:core/resourceGroup:ResourceGroup",
		"azurerm_virtual_network":                        "azure:network/virtualNetwork:VirtualNetwork",
		"azurerm_subnet":                                 "azure:network/subnet:Subnet",
		"azurerm_network_interface":                      "azure:network/networkInterface:NetworkInterface",
		"azurerm_network_security_group":                 "azure:network/networkSecurityGroup:NetworkSecurityGroup",
		"azurerm_network_security_rule":                  "azure:network/networkSecurityRule:NetworkSecurityRule",
		"azurerm_route_table":                            "azure:network/routeTable:RouteTable",
		"azurerm_route":                                  "azure:network/route:Route",
		"azurerm_user_assigned_identity":                 "azure:authorization/userAssignedIdentity:UserAssignedIdentity",
		"azurerm_role_assignment":                        "azure:authorization/assignment:Assignment",
	}
}

func TestNew_TerraformTypes_ResolveToExpectedTokens(t *testing.T) {
	t.Parallel()

	want := expectedMappings()
	sourceTypes := make([]string, 0, len(want))
	for tfType := range want {
		sourceTypes = append(sourceTypes, tfType)
	}

	reg := typeregistry.New()
	before := time.Now()
	resp := reg.Resolve(&finfocusv1.ResolveResourceTypesRequest{
		SourceFormat: finfocusv1.SourceFormat_SOURCE_FORMAT_TERRAFORM,
		SourceTypes:  sourceTypes,
	})
	after := time.Now()

	if len(resp.GetMappings()) != len(want) {
		t.Fatalf("len(mappings) = %d, want %d", len(resp.GetMappings()), len(want))
	}
	for tfType, wantToken := range want {
		got, ok := resp.GetMappings()[tfType]
		if !ok {
			t.Errorf("missing mapping for %q", tfType)
			continue
		}
		if got.GetPulumiToken() != wantToken {
			t.Errorf("mapping[%q] = %q, want %q", tfType, got.GetPulumiToken(), wantToken)
		}
		if !got.GetSupported() {
			t.Errorf("mapping[%q].Supported = false, want true", tfType)
		}
	}

	if resp.GetExpiresAt() == nil {
		t.Fatal("expires_at is nil, want ~24h TTL hint")
	}
	expiresAt := resp.GetExpiresAt().AsTime()
	minExpiry := before.Add(23*time.Hour + 59*time.Minute)
	maxExpiry := after.Add(24*time.Hour + time.Minute)
	if expiresAt.Before(minExpiry) || expiresAt.After(maxExpiry) {
		t.Fatalf("expires_at = %v, want between %v and %v", expiresAt, minExpiry, maxExpiry)
	}
}

func TestNew_UnknownTypesAndFormats_OmittedWithoutError(t *testing.T) {
	t.Parallel()

	reg := typeregistry.New()
	tests := []struct {
		name        string
		format      finfocusv1.SourceFormat
		sourceTypes []string
	}{
		{
			name:        "unknown azurerm types",
			format:      finfocusv1.SourceFormat_SOURCE_FORMAT_TERRAFORM,
			sourceTypes: []string{"azurerm_key_vault", "azurerm_linux_function_app", "aws_instance"},
		},
		{
			name:        "cloudformation format",
			format:      finfocusv1.SourceFormat_SOURCE_FORMAT_CLOUDFORMATION,
			sourceTypes: []string{"azurerm_linux_virtual_machine"},
		},
		{
			name:        "unspecified format",
			format:      finfocusv1.SourceFormat_SOURCE_FORMAT_UNSPECIFIED,
			sourceTypes: []string{"azurerm_linux_virtual_machine"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resp := reg.Resolve(&finfocusv1.ResolveResourceTypesRequest{
				SourceFormat: tt.format,
				SourceTypes:  tt.sourceTypes,
			})
			if len(resp.GetMappings()) != 0 {
				t.Fatalf("mappings = %v, want empty", resp.GetMappings())
			}
		})
	}
}

func TestTerraformMappings_MutatedCopy_LeavesTableUnchanged(t *testing.T) {
	t.Parallel()

	first := typeregistry.TerraformMappings()
	first["azurerm_linux_virtual_machine"] = "azure:fake/type:Fake"
	delete(first, "azurerm_lb")

	second := typeregistry.TerraformMappings()
	if got := second["azurerm_linux_virtual_machine"]; got != "azure:compute/linuxVirtualMachine:LinuxVirtualMachine" {
		t.Fatalf("mutating returned map affected subsequent call: got %q", got)
	}
	if _, ok := second["azurerm_lb"]; !ok {
		t.Fatal("deleting from returned map removed azurerm_lb from subsequent call")
	}
}
