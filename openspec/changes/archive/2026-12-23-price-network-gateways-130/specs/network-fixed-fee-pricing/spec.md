## ADDED Requirements

### Requirement: Application Gateway v2 pricing

The plugin SHALL recognize `network/ApplicationGateway`,
`azure:network/applicationGateway:ApplicationGateway`, and
`azure-native:network:ApplicationGateway` by case-insensitive exact match only. Region and SKU
(`Sku`, `sku.name`, then `sku.tier`, ignoring case and treating the Pulumi unknown placeholder as
unset) SHALL be required. Accepted SKUs SHALL be `Standard_v2` (product
`Application Gateway Standard v2`, SKU `Standard`), `WAF_v2` (product
`Application Gateway WAF v2`, SKU `Standard`), and `Basic` (product
`Application Gateway Basic v2`, SKU `Basic`), selecting open `Consumption` rows with unit `1/Hour`
for Fixed Cost and Capacity Units and rejecting decoys (`Application Gateway WAF v2 - Discounted`,
`Application Gateway for Containers`, `Application Gateway for Containers WAF`,
`Basic Application Gateway`). Retired v1 SKUs (`Standard_Small`, `Standard_Medium`,
`Standard_Large`, `WAF_Medium`, `WAF_Large`, tier `Standard` or `WAF`) and unrecognized values
SHALL return `InvalidArgument`. When `autoscaleConfiguration.minCapacity` is set, the quote SHALL
use it (0 is valid: fixed cost only); otherwise it SHALL use `sku.capacity`; `maxCapacity` SHALL
never affect the price. Each reserved instance SHALL bill 10 capacity units per hour times 730 as
component `capacity_units` alongside `fixed` (`fixed * 730`). When neither count is set, the quote
SHALL bill fixed cost only and state in `billing_detail` that capacity units were not provided.
`EstimateCost` returns the same amount without that note, because its response has no
`billing_detail`.
A count that is not an integer from 0 to 125 SHALL return `InvalidArgument`, mixed currencies SHALL return
`InvalidArgument`, and `billing_detail` SHALL state that capacity units used above the reserved
ones are not included and name `Global` when the Global page was used.

#### Scenario: WAF_v2 with autoscale minimum capacity

- **WHEN** `azure-native:network:ApplicationGateway` in `eastus` sets `sku.tier=WAF_v2`,
  `autoscaleConfiguration.minCapacity=3`, and `autoscaleConfiguration.maxCapacity=10`
- **THEN** `fixed` is `0.36 * 730` and `capacity_units` is `0.0144 * 10 * 3 * 730`
- **AND** `billing_detail` states capacity units used above the reserved ones are not included

#### Scenario: Retired v1 SKU is refused

- **WHEN** an Application Gateway sets SKU `Standard_Small` or tier `WAF`
- **THEN** all cost RPCs return `InvalidArgument` naming retired v1 SKU
- **AND** `Supports` returns unsupported and `DryRun` reports an invalid configuration

Tested by: TestGetProjectedCost_AppGateway_PricesEverySKUAndCapacityRule, TestAppGateway_QueryCountAndErrors, TestAppGateway_AllRPCs_AgreeOnValidAndRefusedInputs, TestAppGateway_NearMissTokens_ReturnUnimplemented, TestAppGateway_LegacyActualTags_MatchesProjected

### Requirement: Azure Firewall pricing

The plugin SHALL recognize `network/AzureFirewall`, `azure:network/firewall:Firewall`, and
`azure-native:network:AzureFirewall` by case-insensitive exact match only. Near-miss tokens
(`azure:network/firewallPolicy:FirewallPolicy`, `azure-native:network:FirewallPolicy`) SHALL stay
`Unimplemented`. Region and tier SHALL be required (missing field name: `tier`). Tier SHALL be read
case-insensitively from `skuTier`, `sku.tier`, `tier`, or `Sku`/`sku` only when that value is
`Basic`, `Standard`, or `Premium`. Placement SHALL be read from `skuName`, `sku.name`, or
`Sku`/`sku` when `AZFW_VNet` or `AZFW_Hub`, defaulting to `AZFW_VNet`, which
`billing_detail` SHALL state as assumed. Unrecognized tier or
placement values SHALL return `InvalidArgument` naming accepted values. The quote SHALL query
service and product `Azure Firewall` and select open `Consumption` rows for SKU `Basic`,
`Standard`, `Premium` (VNet) or `Basic Secured Virtual Hub`, `Standard Secure Virtual Hub`,
`Premium Secured Virtual Hub` (Hub), billing `{sku} Deployment` (`1 Hour`, times 730) as component
`deployment` and optional `data_processed_gb` (`dataProcessedGb`) on `{sku} Data Processed`
(`1 GB`) as component `data_processed` while rejecting AI Security, Data Loss Prevention, Malware
Protection, and Capacity Unit decoys. Mixed currencies SHALL return `InvalidArgument`, and
`billing_detail` SHALL state that prescaling capacity units are not included and name `Global` when
the Global page was used.

#### Scenario: Standard Hub uses Secure Virtual Hub meter with data processed

- **WHEN** `azure-native:network:AzureFirewall` in `eastus` sets `sku.name=AZFW_Hub`,
  `sku.tier=Standard`, and `data_processed_gb=100`
- **THEN** `deployment` selects `Standard Secure Virtual Hub Deployment` times 730
- **AND** `data_processed` selects `Standard Secure Virtual Hub Data Processed` times 100

#### Scenario: Placement without tier reports missing tier

- **WHEN** `azure-native:network:AzureFirewall` sets `sku: {name: "AZFW_VNet"}` with no tier
- **THEN** all cost RPCs return `InvalidArgument` naming `tier`

Tested by: TestGetProjectedCost_Firewall_PricesEveryTierAndPlacement, TestFirewall_PlacementNotSet_BillingDetailSaysAssumed, TestFirewall_QueryCountAndErrors, TestFirewall_AllRPCs_AgreeOnValidAndRefusedInputs, TestFirewall_NearMissTokens_ReturnUnimplemented, TestFirewall_LegacyActualTags_MatchesProjected

### Requirement: Azure Bastion pricing

The plugin SHALL recognize `network/BastionHost`, `azure:compute/bastionHost:BastionHost`, and
`azure-native:network:BastionHost` by case-insensitive exact match only. Region SHALL be required.
SKU (`sku`, `sku.name`) SHALL accept `Developer`, `Basic`, `Standard`, and `Premium`
case-insensitively; an omitted SKU on canonical and classic tokens SHALL default to `Basic` and
state that assumption in `billing_detail`, while an omitted SKU on the native token SHALL be a
missing `sku` field (`InvalidArgument`). `Developer` SHALL quote 0 with no HTTP request, following
the AKS Free control plane flow across `GetProjectedCost`, `EstimateCost`, `GetPricingSpec`,
`GetActualCost`, and FOCUS. Paid SKUs SHALL query service and product `Azure Bastion` (`1 Hour`),
selecting `{SKU} Gateway` as component `gateway` and ignoring Data Transfer Out, SSH Vision, and RDP
Vision decoys. `scaleUnits` SHALL default to 2 and accept integers 2 to 50 (`Basic` and `Developer`
allow only 2); values outside that range SHALL return `InvalidArgument`. Above 2 on `Standard` or
`Premium`, `(scaleUnits - 2)` times `{SKU} Additional Gateway` times 730 SHALL be added as
component `additional_scale_units`, rejecting mixed currencies with `InvalidArgument`.
`billing_detail` SHALL state that data transfer is not included and name `Global` when the Global
page was used.

#### Scenario: Developer SKU quotes zero without HTTP

- **WHEN** `azure-native:network:BastionHost` in `eastus` sets `sku.name=Developer`, with a billing
  account ID from the request or the process
- **THEN** `GetProjectedCost`, `EstimateCost`, and `GetActualCost` return 0 with zero HTTP requests
- **AND** `GetPricingSpec` returns `per_hour` at rate 0 and `GetActualCost` builds a valid FOCUS
  record for `Azure Bastion` / Network / `Network Security`

#### Scenario: Standard with five scale units adds three additional gateways

- **WHEN** `azure:compute/bastionHost:BastionHost` in `eastus` sets `sku=Standard` and
  `scaleUnits=5`
- **THEN** `gateway` is `0.29 * 730` and `additional_scale_units` is `3 * 0.14 * 730`

Tested by: TestGetProjectedCost_Bastion_PricesEverySKUAndScaleUnits, TestBastion_DeveloperZeroFlow_MatchesAKSFreeAcrossAllRPCs, TestBastion_QueryCountAndErrors, TestBastion_AllRPCs_AgreeOnValidAndRefusedInputs, TestBastion_NearMissTokens_ReturnUnimplemented, TestBastion_LegacyActualTags_MatchesProjected

### Requirement: VPN Gateway pricing

The plugin SHALL recognize `network/VirtualNetworkGateway`,
`azure:network/virtualNetworkGateway:VirtualNetworkGateway`, and
`azure-native:network:VirtualNetworkGateway` by case-insensitive exact match only. Near-miss tokens
(`azure:network/virtualNetworkGatewayConnection:VirtualNetworkGatewayConnection`,
`azure:network/localNetworkGateway:LocalNetworkGateway`,
`azure:network/expressRouteGateway:ExpressRouteGateway`, `azure:network/vpnGateway:VpnGateway`,
`azure-native:network:VpnGateway`) SHALL stay `Unimplemented`. Region and SKU (`sku`, `sku.name`)
SHALL be required. Gateway type (`gatewayType`, or `type` read only for this resource type when not
equal to the resource type token) SHALL accept empty or `Vpn` and reject `ExpressRoute`,
`LocalGateway`, and unrecognized values with `InvalidArgument` naming that only VPN gateways are
priced. Accepted SKUs SHALL be `Basic` (meter `Basic Gateway`) and `VpnGw1` through `VpnGw5` and
`VpnGw1AZ` through `VpnGw5AZ` (meter equal to SKU name) on service and product `VPN Gateway`
(`1 Hour`, times 730), ignoring `S2S Connection`, `P2S Connection`, `Gateway - Free`,
`Advanced Connectivity Add-On`, `VPN Standard Gateway`, and `VPN High Performance Gateway` decoys.
ExpressRoute SKUs (`ErGw1AZ`, `ErGw2AZ`, `ErGw3AZ`, `ErGwScale`, `UltraPerformance`), retired
`Standard` and `HighPerformance`, and unrecognized SKUs SHALL return `InvalidArgument`.
Active-active SHALL NOT change the price, and `billing_detail` SHALL state that tunnels above 10,
point-to-site connections above 128, data transfer, and public IPs are not included and name
`Global` when the Global page was used.

#### Scenario: VpnGw4AZ priced from regional page

- **WHEN** `azure-native:network:VirtualNetworkGateway` in `eastus` sets `sku.name=VpnGw4AZ` and
  `gatewayType=Vpn`
- **THEN** the quote selects `VpnGw4AZ` from the regional page at `2.31 * 730` in one HTTP request

#### Scenario: ExpressRoute type or SKU is refused

- **WHEN** a Virtual Network Gateway sets `gatewayType=ExpressRoute` or SKU `ErGw1AZ` or `Standard`
- **THEN** all cost RPCs return `InvalidArgument` naming that only VPN gateways are priced

Tested by: TestGetProjectedCost_VPNGateway_PricesEverySKU, TestVPNGateway_QueryCountAndErrors, TestVPNGateway_AllRPCs_AgreeOnValidAndRefusedInputs, TestVPNGateway_NearMissTokens_ReturnUnimplemented, TestVPNGateway_LegacyActualTags_HandlesTypeTagSafely

## MODIFIED Requirements

### Requirement: Cross-RPC agreement, PricingSpec, and FOCUS mapping

`GetProjectedCost`, `GetActualCost`, `EstimateCost`, `GetPricingSpec`, `Supports`, and `DryRun`
SHALL agree on all valid and refused inputs across descriptor `Sku`, flat tags, dotted tags, and
structured `attributes` objects for NAT Gateway, Public IP, Application Gateway, Azure Firewall,
Azure Bastion, and VPN Gateway, except that `EstimateCost` SHALL return
`InvalidArgument` naming the field when a region, SKU, type or usage input these types read is a
Pulumi unknown, even when another input would take precedence. The SKU covers every
name an estimate reads it from: `sku`, `vmSize`, `armSkuName`, `disk_type`, and `diskType`. Unknown
values that the resource type does not read SHALL be ignored. `GetPricingSpec` SHALL return `per_hour` with unit
`hour`, assumptions naming `730 hours` and exclusions, and usage metric hints (`data_processed_gb`
for NAT Gateway and Azure Firewall; `sku.capacity` and `autoscaleConfiguration.minCapacity` for
Application Gateway; `scaleUnits` for Azure Bastion). `GetActualCost` FOCUS records SHALL classify
NAT Gateway as `Azure NAT Gateway` / Network / `Network Connectivity`, Public IP and VPN Gateway as
`Virtual Network` / Network / `Network Infrastructure`, Application Gateway as
`Application Gateway` / Network / `Application Networking`, Azure Firewall as `Azure Firewall` /
Network / `Network Security`, and Azure Bastion as `Azure Bastion` / Network / `Network Security`.

#### Scenario: All six RPCs agree on native attributes

- **WHEN** a native fixed-fee networking descriptor is sent with structured `attributes`
- **THEN** `GetProjectedCost`, `EstimateCost`, and 730-hour `GetActualCost` agree on the cost
- **AND** `GetPricingSpec` returns `per_hour` with unit `hour`
- **AND** the FOCUS record carries the documented service name, category, and subcategory

Tested by: TestEstimateCost_NetworkUnknownInput_ReturnsInvalidArgument, TestEstimateCost_NetworkUnknownSKUAlias_ReturnsInvalidArgument, TestEstimateCost_NetworkUnknown_RefusedOnlyWhenKindReadsIt, TestEstimateCost_NetworkUnpricedUnknown_StillPrices, TestNATGateway_AllRPCs_AgreeOnValidAndRefusedInputs, TestPublicIP_AllRPCs_AgreeOnValidAndRefusedInputs, TestAppGateway_AllRPCs_AgreeOnValidAndRefusedInputs, TestFirewall_AllRPCs_AgreeOnValidAndRefusedInputs, TestBastion_AllRPCs_AgreeOnValidAndRefusedInputs, TestVPNGateway_AllRPCs_AgreeOnValidAndRefusedInputs, TestGetPricingSpecEverySupportedType, TestFocusServiceClass_EverySupportedType_MatchesMicrosoftMapping, TestHandleDryRunEverySupportedType
