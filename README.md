# finfocus-plugin-azure-public

![FinFocus](assets/finfocus-logo-horizontal-light.svg#gh-light-mode-only)
![FinFocus](assets/finfocus-logo-horizontal-dark.svg#gh-dark-mode-only)

[![Test](https://github.com/rshade/finfocus-plugin-azure-public/actions/workflows/test.yml/badge.svg)](https://github.com/rshade/finfocus-plugin-azure-public/actions/workflows/test.yml)

A Live/Runtime gRPC plugin for FinFocus that estimates Azure infrastructure
costs by querying the Azure Retail Prices API.

This plugin integrates the
[Azure Retail Prices API](https://learn.microsoft.com/en-us/rest/api/cost-management/retail-prices/azure-retail-prices)
from [Microsoft Azure](https://azure.microsoft.com/en-us) and is a plugin for
[FinFocus](https://finfocus.dev/), the Pulumi cost CLI.
See the [FinFocus docs page for this plugin](https://finfocus.dev/docs/plugins/azure-public/).

## Purpose

This plugin enables FinFocus to provide accurate, on-demand pricing for Azure
resources without requiring Azure credentials. It operates by fetching public
pricing data from the Azure Retail Prices API and caching it for performance.

`GetProjectedCost` returns the monthly retail quote. `GetActualCost` scales
that quote by the requested hours over 730. The default window is 730 hours,
so the default result matches the monthly quote when the request carries the
resource descriptor (finfocus-spec v0.7.4). Actual cost then reads the same
inputs as projected cost, and the request's cloud tags are labels only.
Without it, `GetActualCost` sees only cloud tags plus SKU and region, so inputs
such as disk size or instance count are missing. Both calls read the public
Retail Prices API. Neither call reads billed spend, and neither call needs
credentials. Confidence is recorded in `Source`. A FOCUS record is attached
when the request sets `billing_account_id`, or, when that field is empty,
when `FINFOCUS_BILLING_ACCOUNT_ID` is set. Dry run ignores the request id.
An empty id leaves the record unset.

A virtual machine quote also returns `price_options` and `region_prices`.
`price_options` lists Consumption, Spot, Savings Plan, and Reservation
rates. `region_prices` lists the same SKU in other regions. Both lists are
advisory and are not added to the monthly cost.

The provider is the cloud, `azure`. Classic `azure` and `azure-native` are
Pulumi packages, read from the resource type prefix. The plugin advertises
only `azure`. FinFocus normalizes the package prefix to the cloud from the
first release after v0.4.0 (rshade/finfocus#1645), so Azure Native resources
match the plugin by provider. FinFocus v0.4.0 and older send `azure-native`.
No plugin matches that provider, so core falls back to every installed
plugin, and this plugin still accepts and prices those resources. A plan fixture with one
resource for each priced type is in `testdata/pulumi/azure-plan.json`.

### Bicep & ARM Template Parsing

This plugin implements `finfocus.v1.CostParseService/Parse` for formats `bicep`
(`.bicep`, `.bicepparam`) and `arm` (ARM deployment JSON and
`*.parameters.json`) in both `content` and root-confined `path` modes (up to
1 MiB cumulative input), backed by the standalone exported `pkg/bicepparse`
package. It evaluates parameters, variables, conditions, bounded loops, local
relative `.bicep` modules, and child resource location inheritance offline
without requiring `az`, the `bicep` CLI, or Azure credentials. Anything it
cannot evaluate is reported as a warning or an unknown property, never priced
from a guessed value without one. See
[`pkg/bicepparse/COMPATIBILITY.md`](pkg/bicepparse/COMPATIBILITY.md) for the
supported syntax and warning codes.

Supported `Parse` options:

- `options.location`: supplies `resourceGroup().location` and
  `deployment().location` (required only when emitting regional priced
  resources without a literal `location`).
- `options.parameters`: scalar overrides taking precedence over parameter files
  and template defaults.

## Getting Started

### Prerequisites

- Go 1.27.1 or higher
- Internet connection (to fetch pricing data)

### Installation

1. Clone the repository:

   ```bash
   git clone https://github.com/rshade/finfocus-plugin-azure-public.git
   cd finfocus-plugin-azure-public
   ```

2. Install tools and build the plugin:

   ```bash
   make ensure
   make build
   ```

### Usage

Run the binary directly. It starts a gRPC server and outputs the port to stdout:

```bash
./bin/finfocus-plugin-azure-public
# Output: PORT=12345
```

## Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `FINFOCUS_PLUGIN_PORT` | Ephemeral | Fixed port number for the gRPC server |
| `FINFOCUS_LOG_LEVEL` | info | Log level: trace, debug, info, warn, error |
| `FINFOCUS_CACHE_TTL` | 24h | Cache TTL (e.g., "10s", "1h", "0s" to disable) |
| `FINFOCUS_BILLING_ACCOUNT_ID` | empty | FOCUS billing account id used when the request id is empty. Empty leaves the record unset. |
| `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` | off | Optional AKS support policy rule (`off`, `advisory`, or `mandatory`, case-insensitive). Invalid values fail startup before `PORT=`. |
| `FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS` | 90 | Upgrade horizon in whole UTC days (`0`–`36500`) used when the support policy is enabled. Ignored when the policy is `off`. |

### Examples

**Run with default settings (ephemeral port):**

```bash
./bin/finfocus-plugin-azure-public
# stdout: PORT=54321
# stderr: {"level":"info","plugin":"azure-public",...}
```

**Run with a specific port:**

```bash
FINFOCUS_PLUGIN_PORT=8080 ./bin/finfocus-plugin-azure-public
# stdout: PORT=8080
```

**Run with debug logging:**

```bash
FINFOCUS_LOG_LEVEL=debug ./bin/finfocus-plugin-azure-public
```

### Output Separation

- **stdout**: Contains only the `PORT=XXXXX` line for discovery
- **stderr**: Contains JSON-formatted structured logs

### Log Format

All logs are written to stderr in JSON format with the following fields:

```json
{
  "level": "info",
  "plugin_name": "azure-public",
  "plugin_version": "1.0.0",
  "time": "2026-02-02T10:00:00Z",
  "message": "plugin started",
  "trace_id": "abc-123"
}
```

| Field | Description |
| --- | --- |
| `level` | Severity: trace, debug, info, warn, error, fatal |
| `plugin_name` | Always "azure-public" |
| `plugin_version` | Plugin version, or "dev" for a dev build |
| `time` | RFC3339 timestamp |
| `message` | Log message |
| `trace_id` | Trace ID when FinFocus Core sends one |

### Parsing Logs

```bash
# Parse with jq
./bin/finfocus-plugin-azure-public 2>&1 | jq '.'

# Filter by level
./bin/finfocus-plugin-azure-public 2>&1 | jq 'select(.level == "error")'

# Filter by trace ID
./bin/finfocus-plugin-azure-public 2>&1 | jq 'select(.trace_id == "abc-123")'
```

### Graceful Shutdown

The plugin responds to SIGTERM and SIGINT signals for graceful shutdown:

```bash
./bin/finfocus-plugin-azure-public &
PID=$!
kill -SIGTERM $PID  # Graceful shutdown, exit code 0
```

## Available Commands

| Command        | Description                          |
|----------------|--------------------------------------|
| `make build`   | Compile binary with version info     |
| `make test`    | Run unit tests with race detection   |
| `make lint`    | Run code quality checks              |
| `make clean`   | Remove build artifacts               |
| `make ensure`  | Install development dependencies     |
| `make help`    | Show available targets               |

## Supported Azure Resource Types

<!-- markdownlint-disable MD013 -->

| Resource Type | Azure Service Name | Example SKU |
| --- | --- | --- |
| `compute/VirtualMachine` | Virtual Machines | `Standard_B1s` |
| `storage/ManagedDisk` | Managed Disks | `Premium_LRS` |
| `storage/BlobStorage` | Storage | `Hot LRS` |
| `storage/StorageAccount` | Storage | `Hot LRS` |
| `web/AppServicePlan` | Azure App Service | `P1v3` |
| `web/FunctionApp` | Functions | `Y1` |
| `containerservice/KubernetesCluster` | Azure Kubernetes Service | `Standard` |
| `sql/Database` | SQL Database | `GP_Gen5_2` |
| `database/PostgreSQLFlexibleServer` | Azure Database for PostgreSQL | `GP_Standard_D4ds_v5` |
| `database/MySQLFlexibleServer` | Azure Database for MySQL | `GP_Standard_D4ds_v5` |
| `cache/Redis` | Redis Cache | `Standard_C1` |
| `cache/ManagedRedis` | Redis Cache | `Balanced_B10` |
| `containerregistry/Registry` | Container Registry | `Premium` |
| `cognitiveservices/Deployment` | Foundry Models | `GlobalProvisionedManaged` |
| `cosmosdb/Account` | Azure Cosmos DB | `400 RU` |
| `network/LoadBalancer` | Load Balancer | `Standard` |
| `network/NatGateway` | NAT Gateway | `Standard` |
| `network/PublicIPAddress` | Virtual Network | `Standard` |
| `network/ApplicationGateway` | Application Gateway | `Standard_v2` |
| `network/AzureFirewall` | Azure Firewall | `Standard` |
| `network/BastionHost` | Azure Bastion | `Standard` |
| `network/VirtualNetworkGateway` | VPN Gateway | `VpnGw1` |

<!-- markdownlint-enable MD013 -->

Resource type matching is case-insensitive. Spot is a Virtual Machine with
tag `priority=Spot`, or the same `priority` attribute on `EstimateCost`.
When priority is empty, `pricing_model=spot` selects the same row and
`pricing_model=consumption` stays on demand. The response category is
Dynamic. `priority=Regular` is on-demand. Any other priority or
pricing_model value is rejected. A storage
account accepts `capacity_gb` as an alias of `size_gb`. The quote is
capacity only. Transaction meters are not included.
Standard Load Balancer bills the included rules meter. A regional page with
no rows is read again at price region `Global`. Omitted `rule_count` uses
that meter once. Gateway and cross-region meters are not quoted. NAT Gateway
bills the `Standard` hourly gateway meter (with `Global` fallback) and optional
`data_processed_gb`; `StandardV2` is rejected. Public IP addresses bill IPv4
`Standard` (`Regional` or `Global` tier) and `Basic` (`Static` or `Dynamic`)
hourly meters; `IPv6` and `StandardV2` are rejected. Application Gateway v2
bills `Standard_v2`, `WAF_v2`, and `Basic` fixed cost plus 10 reserved capacity
units per instance from `autoscaleConfiguration.minCapacity` or `sku.capacity`;
retired v1 SKUs are rejected. Azure Firewall bills `Basic`, `Standard`, and
`Premium` deployment for VNet (`AZFW_VNet`) or Secured Virtual Hub (`AZFW_Hub`)
plus optional `data_processed_gb`. Azure Bastion bills `Basic`, `Standard`, and
`Premium` gateways plus additional `scaleUnits` above 2, and quotes `Developer`
at 0 without an HTTP call. VPN Gateway bills `Basic`, `VpnGw1`–`VpnGw5`, and
`VpnGw1AZ`–`VpnGw5AZ` gateways; ExpressRoute, `LocalGateway`, and retired SKUs
are rejected. PostgreSQL Flexible Server and MySQL Flexible Server bill
compute (whole-size, per-vCore, Burstable BS/v2, M-series, and Confidential
Compute rows) plus `Premium_LRS` storage (`size_gb`, `storageMb`,
`storage.sizeGb`, or `storage.storageSizeGB`), doubling compute and storage
when `highAvailability.mode` is `SameZone` or `ZoneRedundant` (Burstable with
HA, `PremiumV2_LRS`, and `UltraSSD_LRS` are rejected; Single Server and child
database resources stay `Unimplemented`). Azure Cache for Redis bills Basic,
Standard, and Premium caches (`{size} Cache`, with Premium `shardCount` up to
30 and `replicasPerPrimary`/`replicasPerMaster` above 1 adding `{size} Cache
Instance` nodes). Azure Managed Redis bills `Balanced`, `MemoryOptimized`,
`ComputeOptimized`, and `FlashOptimized` nodes (default 2 nodes for high
availability, or 1 node when disabled; Enterprise and Enterprise Flash tiers
are rejected). Azure Container Registry bills Basic, Standard, and Premium
daily registry units (`730/24` days per month) plus optional `size_gb` storage
above each tier's included amount (10 GB, 100 GB, 500 GB); build tasks,
geo-replication, and data transfer are not included. Provisioned Azure AI model
deployments (`cognitiveservices/Deployment`, classic
`azure:cognitive/deployment:Deployment`, native
`azure-native:cognitiveservices:Deployment`) bill `GlobalProvisionedManaged`,
`DataZoneProvisionedManaged`, and `ProvisionedManaged` units (`sku.capacity`)
for `OpenAI`, `DeepSeek`, `Meta`, `Mistral AI`, `xAI`, and `Microsoft` `MAI-*`
models under service `Foundry Models` (`units * rate * 730`). Because a
deployment has no Pulumi `location` property, `GlobalProvisionedManaged` prices
without a region when Azure publishes the same rate in every region, while data
zone and regional deployments need the account's region set in the request;
pay-per-token tiers
(`Standard`, `GlobalStandard`, `DataZoneStandard`, `GlobalBatch`,
`DataZoneBatch`, `DeveloperTier`) are rejected as `InvalidArgument`.
Virtual machine scale sets use the VM meter times `instances`
or `sku.capacity`. Projected cost and pricing specs read each input from
the descriptor `attributes` first, when the host sends them, then from tags.
`priority=Regular` is on-demand. A Windows VM with
`licenseType` `Windows_Server` or `Windows_Client` uses the base rate and
says so. Any other Windows VM uses the Windows meter. For Windows VMs and
Windows scale sets, `GetProjectedCost` and `EstimateCost` report
`license_model`, `license_included_monthly_cost`, and
`bring_your_own_monthly_cost` from the same price page (Linux VMs leave them
unset). SQL Database General
Purpose Gen5 provisioned vCore resources include the per-vCore SQL licence
meter by default and for `licenseType=LicenseIncluded`; `licenseType=BasePrice`
applies Azure Hybrid Benefit, omits the SQL licence meter, and notes that the
licence is already paid (any other `licenseType` value is rejected). AKS
clusters with no tier default to `Free` with a note and price inline
`agentPoolProfiles` node pools (including `osType`, `scaleSetPriority`, and
autoscaling count rules). Classic Pulumi and Terraform clusters have their
`defaultNodePool` priced the same way, on demand. Standalone node pools
(`AgentPool`, `KubernetesClusterNodePool`, and
`azurerm_kubernetes_cluster_node_pool`) are not included.
When `kubernetesVersion` is set on an AKS cluster, `GetProjectedCost` and
`EstimateCost` also report `support_lifecycle` (`azure-kubernetes-service`) with
the `STANDARD` and `EXTENDED` (Premium Long Term Support) monthly costs and no
embedded support dates.

### Zero-Cost Azure Resource Types

These ten resource types have no direct Azure charge and return 0 without
querying the Azure Retail Prices API or requiring a region or SKU (case-insensitive
exact token match only):

<!-- markdownlint-disable MD013 -->

| Canonical type | Classic Pulumi token | Azure Native token |
| --- | --- | --- |
| `core/ResourceGroup` | `azure:core/resourceGroup:ResourceGroup` | `azure-native:resources:ResourceGroup` |
| `network/VirtualNetwork` | `azure:network/virtualNetwork:VirtualNetwork` | `azure-native:network:VirtualNetwork` |
| `network/Subnet` | `azure:network/subnet:Subnet` | `azure-native:network:Subnet` |
| `network/NetworkInterface` | `azure:network/networkInterface:NetworkInterface` | `azure-native:network:NetworkInterface` |
| `network/NetworkSecurityGroup` | `azure:network/networkSecurityGroup:NetworkSecurityGroup` | `azure-native:network:NetworkSecurityGroup` |
| `network/NetworkSecurityRule` | `azure:network/networkSecurityRule:NetworkSecurityRule` | `azure-native:network:SecurityRule` |
| `network/RouteTable` | `azure:network/routeTable:RouteTable` | `azure-native:network:RouteTable` |
| `network/Route` | `azure:network/route:Route` | `azure-native:network:Route` |
| `managedidentity/UserAssignedIdentity` | `azure:authorization/userAssignedIdentity:UserAssignedIdentity` | `azure-native:managedidentity:UserAssignedIdentity` |
| `authorization/RoleAssignment` | `azure:authorization/assignment:Assignment` | `azure-native:authorization:RoleAssignment` |

<!-- markdownlint-enable MD013 -->

A `network/NetworkInterface` with `auxiliarySku` or `auxiliaryMode` set to
anything other than empty or `None` (Accelerated Connections) is billed
separately and returns `Unimplemented`, and so does a subnet or virtual
network with a standard service endpoint
(`serviceEndpoints[].networkIdentifier`). Unpriced paid networking types
(private endpoints, peerings, public IP prefixes,
DDoS protection plans, `azure-native:cdn:Route`, and
`azure-native:azurestackhci:NetworkInterface`) remain `Unimplemented`.
`GetPricingSpec` reports `billing_mode` `zero_cost` at rate 0, and
`GetActualCost` reports `HIGH` confidence with no FOCUS record.

### Supported Terraform Resource Types (`azurerm_*`)

Through `ResolveResourceTypes` (`resolve_resource_types` capability), the plugin
maps these 35 Terraform `azurerm_*` types to classic `azure:` Pulumi tokens:

<!-- markdownlint-disable MD013 -->

| Terraform type | Pulumi token |
| --- | --- |
| `azurerm_linux_virtual_machine` | `azure:compute/linuxVirtualMachine:LinuxVirtualMachine` |
| `azurerm_windows_virtual_machine` | `azure:compute/windowsVirtualMachine:WindowsVirtualMachine` |
| `azurerm_virtual_machine` | `azure:compute/virtualMachine:VirtualMachine` |
| `azurerm_linux_virtual_machine_scale_set` | `azure:compute/linuxVirtualMachineScaleSet:LinuxVirtualMachineScaleSet` |
| `azurerm_windows_virtual_machine_scale_set` | `azure:compute/windowsVirtualMachineScaleSet:WindowsVirtualMachineScaleSet` |
| `azurerm_orchestrated_virtual_machine_scale_set` | `azure:compute/orchestratedVirtualMachineScaleSet:OrchestratedVirtualMachineScaleSet` |
| `azurerm_managed_disk` | `azure:compute/managedDisk:ManagedDisk` |
| `azurerm_service_plan` | `azure:appservice/servicePlan:ServicePlan` |
| `azurerm_lb` | `azure:lb/loadBalancer:LoadBalancer` |
| `azurerm_kubernetes_cluster` | `azure:containerservice/kubernetesCluster:KubernetesCluster` |
| `azurerm_storage_account` | `azure:storage/account:Account` |
| `azurerm_mssql_database` | `azure:mssql/database:Database` |
| `azurerm_cosmosdb_account` | `azure:cosmosdb/account:Account` |
| `azurerm_nat_gateway` | `azure:network/natGateway:NatGateway` |
| `azurerm_public_ip` | `azure:network/publicIp:PublicIp` |
| `azurerm_application_gateway` | `azure:network/applicationGateway:ApplicationGateway` |
| `azurerm_firewall` | `azure:network/firewall:Firewall` |
| `azurerm_bastion_host` | `azure:compute/bastionHost:BastionHost` |
| `azurerm_virtual_network_gateway` | `azure:network/virtualNetworkGateway:VirtualNetworkGateway` |
| `azurerm_container_registry` | `azure:containerservice/registry:Registry` |
| `azurerm_postgresql_flexible_server` | `azure:postgresql/flexibleServer:FlexibleServer` |
| `azurerm_mysql_flexible_server` | `azure:mysql/flexibleServer:FlexibleServer` |
| `azurerm_redis_cache` | `azure:redis/cache:Cache` |
| `azurerm_managed_redis` | `azure:managedredis/managedRedis:ManagedRedis` |
| `azurerm_cognitive_deployment` | `azure:cognitive/deployment:Deployment` |
| `azurerm_resource_group` | `azure:core/resourceGroup:ResourceGroup` |
| `azurerm_virtual_network` | `azure:network/virtualNetwork:VirtualNetwork` |
| `azurerm_subnet` | `azure:network/subnet:Subnet` |
| `azurerm_network_interface` | `azure:network/networkInterface:NetworkInterface` |
| `azurerm_network_security_group` | `azure:network/networkSecurityGroup:NetworkSecurityGroup` |
| `azurerm_network_security_rule` | `azure:network/networkSecurityRule:NetworkSecurityRule` |
| `azurerm_route_table` | `azure:network/routeTable:RouteTable` |
| `azurerm_route` | `azure:network/route:Route` |
| `azurerm_user_assigned_identity` | `azure:authorization/userAssignedIdentity:UserAssignedIdentity` |
| `azurerm_role_assignment` | `azure:authorization/assignment:Assignment` |

<!-- markdownlint-enable MD013 -->

Unknown Terraform types are omitted from the response without an error. The last
ten types have no direct charge. Four types resolve but are not always priced,
because an input is missing:

- `azurerm_storage_account` needs `size_gb`
- `azurerm_cosmosdb_account` needs `ru_per_second`
- `azurerm_mssql_database` needs `region` and `size_gb` (`max_size_gb` is not read)
- `azurerm_cognitive_deployment` needs `region` for regional and data zone
  deployments, because Terraform gives a deployment no location

Terraform writes a nested block as a list of one. The plugin reads `sku`,
`autoscale_configuration`, `high_availability`, `storage`, and `model` the same
way as the Pulumi object.

FinFocus core (checked after v0.5.18) leaves a whole block out of a plan when one
value in it is unknown until apply (`rshade/finfocus#2693`). For a new resource,
that has these effects:

- `azurerm_kubernetes_cluster` fails naming `defaultNodePool`, because a price
  without the nodes would be too low.
- `azurerm_mysql_flexible_server` fails naming `size_gb`, unless `storage` also
  sets `iops`.

Both are priced in full from Terraform state.

## VM recommendations

`GetRecommendations` (`PLUGIN_CAPABILITY_RECOMMENDATIONS`) evaluates Azure
virtual machines and VM scale sets from the request's `target_resources` using
only declared inputs and public Azure Retail Prices API data. It produces two
independent recommendation kinds:

- **Newer VM series (`generation_upgrade`, category `COST`, action `MODIFY`)**:
  compares the current VM size against its newer AMD v5 counterpart using live
  cached on-demand list prices in the same region, currency, and guest OS (with
  Azure Hybrid Benefit using the base rate for both sizes, multiplied by the
  scale-set instance count). A recommendation is returned only when the v5
  target is at least 3 percent cheaper per hour. Reasoning notes the Intel-to-AMD
  CPU change, any drop in maximum data disks, network interfaces, or temporary
  disk GiB, and a per-vCPU performance caveat for `Dv2`/`DSv2` sources.
- **Series retirement warnings (`series_retirement`, category `RELIABILITY`,
  action `MIGRATE`)**: flags VMs on retiring or retired Azure series using
  Microsoft's published lifecycle dates (read 2026-12-25). Warnings require no
  price API call, work for Spot VMs and missing regions, claim no saving
  (`estimated_savings` is `0`), and set priority by time to retirement in UTC
  (`CRITICAL` on or after retirement, `HIGH` within 365 days, `MEDIUM` within
  730 days, otherwise `LOW`). The `Dv3`, `Dsv3`, `Ev3`, and `Esv3` retirement does
  not apply to Azure Government, 21Vianet, or sovereign clouds, so VMs there get
  no warning for it.

### Supported generation moves

<!-- markdownlint-disable MD013 -->

| Current sizes | Recommended target sizes |
| --- | --- |
| `Standard_D{2,3,4,5}_v2`, `Standard_DS{2,3,4,5}_v2` | `Standard_D{2,4,8,16}ads_v5` |
| `Standard_D{11,12,13,14,15}_v2`, `Standard_DS{11..15}_v2` | `Standard_E{2,4,8,16,20}ads_v5` |
| `Standard_D{2,4,8,16,32,48,64}s_v4` | `Standard_D{n}as_v5` |
| `Standard_D{2,4,8,16,32,48,64}ds_v4` | `Standard_D{n}ads_v5` |
| `Standard_E{2,4,8,16,20,32,48,64}s_v4` | `Standard_E{n}as_v5` |
| `Standard_E{2,4,8,16,20,32,48,64}ds_v4` | `Standard_E{n}ads_v5` |
| `Standard_E{2,4,8,16,20,32,48,64}_v3`, `Standard_E{n}s_v3` | `Standard_E{n}ads_v5` |

<!-- markdownlint-enable MD013 -->

### Recommendation limits

- At most 100 `target_resources` per request; `projection_period` accepts
  `""`/`monthly` (730 h), `daily` (24 h), or `annual` (8760 h).
- Spot VMs, `_Promo` sizes, zero-count scale sets, sizes outside the table above,
  and non-VM resources receive no `generation_upgrade` recommendation (retiring
  series still receive `series_retirement` warnings).
- If the price API fails or is slow, the remaining VMs in that request get no
  `generation_upgrade` recommendation. Retirement warnings are still returned.
- Comparisons use public on-demand list prices only and do not reflect
  reservations, savings plans, negotiated discounts, or runtime utilization.
- `DismissRecommendation` is not served (`Unimplemented`); callers pass
  `excluded_recommendation_ids` to hide dismissed items.

## Optional AKS Support Policy

By default, the plugin does not serve `PolicySourceService`. Set
`FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` to `advisory` or `mandatory` to
enable rule `azure-aks-support` and advertise `PLUGIN_CAPABILITY_POLICY_SOURCE`.
Set `FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS` (`0`–`36500`, default `90`) to
control how many whole UTC days before community support ends a cluster fails;
`0` fails only versions already past support.

- **Supported type**: `azure-native:containerservice:ManagedCluster`
  (case-insensitive) under provider `azure` or `azure-native`.
- **Outcomes**:
  - `FAIL` (configured `ADVISORY` or `MANDATORY` severity) when the cluster's
    `kubernetesVersion` has left AKS community support (at or after `00:00 UTC`
    on the day after its last supported day) or leaves it at or before
    `now + horizon`. The message names the version as given, the last supported
    date, and whether the cluster is on the Long Term Support plan, not on it,
    or not known at preview (`supportPlan` unknown). Being on Long Term Support
    does not turn a `FAIL` into a `PASS`.
  - `PASS` when community support lasts beyond the horizon.
  - `NOT_APPLICABLE` for every other resource type (including classic
    `azure:containerservice/kubernetesCluster:KubernetesCluster` and
    `AgentPool`) and every other provider.
  - Empty `PolicyResult{}` (unknown, never `PASS` and never an error) when
    `kubernetesVersion` is missing, unknown, malformed, not a string, or missing
    from the support calendar.
- **Calendar source**: Microsoft's
  [Supported Kubernetes versions in Azure Kubernetes Service (AKS)](https://learn.microsoft.com/azure/aks/supported-kubernetes-versions)
  table (read 2026-12-23; a bare month means its last calendar day). Versions
  with no published end date (such as `1.38`) are omitted from the table and
  give no result.

## Integration Tests

Integration tests query the live Azure Retail Prices API to validate the
full EstimateCost pipeline end-to-end:

```bash
go test -v -tags=integration -timeout=5m ./examples/...
```

Refresh the four live golden snapshots (two virtual machines and two
managed disks) and review the diff before committing it:

```bash
go test -tags=integration -update-golden -count=1 -timeout 8m ./... -run TestUpdateGoldenFromLiveAPI
```

`TestGoldenLiveSnapshots` replays those snapshots. A monthly cost that
moves by more than 0.01 fails the test. The procedure is also in
`internal/pricing/testdata/golden/README.md`.

Each live test waits 12 seconds when it finishes, to stay under the Retail
Prices API rate limit. One test can make several API calls. The virtual
machine and managed disk tests in `examples/estimate_cost_integration_test.go`
read their reference price from the Retail Prices API at test time, with
selection rules written in the test, so Azure price changes do not fail
them. The reference request retries HTTP 429 and 503 up to four times and
honours `Retry-After`. Tests that still use recorded reference constants
allow ±25%: the App Service, Functions, and AKS control-plane checks in
`examples/projected_cost_integration_test.go`. The AKS node pool checks read
the virtual machine price live. If a constant-based check fails due to price
drift, update its constant. Run with `-v` to see the actual prices.

To skip integration tests (e.g., in offline environments):

```bash
SKIP_INTEGRATION=true go test -tags=integration ./examples/...
```

Live meter checks are opt-in and are not part of CI:

```bash
./scripts/live-check.sh
```

## Meter Drift Check

`cmd/meter-drift` queries the public Azure Retail Prices API sequentially
through the plugin's cache to check that every meter selected by the plugin
still exists as an open `Consumption` row, is unambiguous, and quotes cleanly
through `pricing.Calculator`. It never compares prices against stored values.

Run it locally:

```bash
go run ./cmd/meter-drift
```

Use `-report <path>` to write the Markdown report to a file instead of stdout
and `-timeout <duration>` to adjust the overall deadline. A weekly GitHub
Actions workflow (`.github/workflows/meter-drift.yml`) runs this check and
tracks drift in one open `meter-drift` issue.

`TestCalculatorAccuracy` checks the plugin against Azure Pricing Calculator
values, within 5 percent. The values come from the calculator's own backend,
not from the Retail Prices API. To refresh them, see "Updating calculator
values" in `internal/pricing/testdata/oracle/README.md`.

## Development

See [CLAUDE.md](CLAUDE.md) for development commands and guidelines.
