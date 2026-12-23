# network-fixed-fee-pricing Specification

## Purpose

Price fixed-fee Azure networking resources from the public Azure Retail Prices API using a shared
regional-then-Global lookup and exact Consumption meter selector, covering NAT Gateway and public
IP addresses across every cost and discovery RPC.

## Requirements

### Requirement: Shared regional-then-Global lookup and exact meter selector

Fixed-fee networking types and Load Balancer SHALL share one regional-then-Global lookup helper
(`fetchRegionalOrGlobal`) that queries the resource region first and queries price region `Global`
only when the regional page returns `NotFound` or lacks a matching open row, returning any other
error immediately and reporting which price region was used. Meter selection SHALL share one exact
selector (`selectExactMeter`) that requires an open row (`EffectiveEndDate` empty) of type
`Consumption` matching the exact service, product (when specified), SKU, meter name, and unit, and
SHALL return `InvalidArgument` naming ambiguity when two matching rows disagree in price or
currency. A regional Load Balancer page with such a conflict SHALL fall back to `Global`, as before.

#### Scenario: Regional miss falls back to Global

- **WHEN** a NAT Gateway in `eastus` is priced and the `eastus` page is empty while `Global` holds
  the `Standard Gateway` row
- **THEN** at most two HTTP requests are sent (`eastus`, then `Global`)
- **AND** `billing_detail` names `Global`

#### Scenario: Upstream non-NotFound regional error stops immediately

- **WHEN** the regional page fails with HTTP 502
- **THEN** the call returns that error after one HTTP request without querying `Global`

#### Scenario: Conflicting open rows fail as ambiguous

- **WHEN** two open `Consumption` rows match the same meter with different retail prices
- **THEN** the call returns `InvalidArgument` mentioning ambiguity

Tested by: TestGetProjectedCostLoadBalancerIncludedRules, TestGetProjectedCostLoadBalancerUsesRegionalPage, TestGetProjectedCostLoadBalancer_ConflictingRegionalRows_UsesGlobal, TestNATGateway_QueryCount_AtMostTwoRequests, TestGetProjectedCost_NATGateway_AmbiguityAndDecoyRejection, TestGetProjectedCost_PublicIP_AmbiguityAndDecoyRejection

### Requirement: NAT Gateway pricing

The plugin SHALL recognize `network/NatGateway`, `azure:network/natGateway:NatGateway`, and
`azure-native:network:NatGateway` by case-insensitive exact match only. Near-miss tokens such as
`azure:network/natGatewayPublicIpAssociation:NatGatewayPublicIpAssociation` and
`azure:network/subnetNatGatewayAssociation:SubnetNatGatewayAssociation` SHALL stay `Unimplemented`.
Region SHALL be required. SKU SHALL be read from `Sku`, classic `skuName`, native `sku.name`, or
tag `sku` (treating the Pulumi unknown placeholder as unset), defaulting to `Standard`.
`StandardV2` (any case) SHALL return `InvalidArgument` stating it has no published hourly rate, and
any other SKU SHALL return `InvalidArgument`. The quote SHALL select `Standard Gateway` (service
`NAT Gateway`, product `NAT Gateway`, SKU `Standard`, unit `1 Hour`) times 730 as component
`gateway`, never selecting `StandardV2 Log Enabled` or other decoys. Optional `data_processed_gb`
(alias `dataProcessedGb`) SHALL add `Standard Data Processed` (unit `1 GB`) times that volume as
component `data_processed` when positive; when omitted, `billing_detail` SHALL note that data
processed was omitted.

#### Scenario: Default Standard NAT Gateway with optional data processed

- **WHEN** `azure-native:network:NatGateway` in `eastus` has `sku.name=Standard` and
  `dataProcessedGb=250` with gateway rate 0.045 and data rate 0.045
- **THEN** `gateway` is `0.045 * 730` and `data_processed` is `250 * 0.045`
- **AND** `billing_detail` names `Global` and `250 GB data processed`

#### Scenario: StandardV2 is refused

- **WHEN** a NAT Gateway sets SKU `StandardV2`
- **THEN** all cost RPCs return `InvalidArgument` stating there is no published hourly rate
- **AND** `Supports` returns unsupported and `DryRun` reports an invalid configuration

Tested by: TestGetProjectedCost_NATGateway_PricesGatewayAndOptionalData, TestNATGateway_QueryCount_AtMostTwoRequests, TestGetProjectedCost_NATGateway_AmbiguityAndDecoyRejection, TestNATGateway_AllRPCs_AgreeOnValidAndRefusedInputs, TestNATGateway_NearMissTokens_ReturnUnimplemented, TestNATGateway_LegacyActualTags_MatchesProjected

### Requirement: Public IP address pricing

The plugin SHALL recognize `network/PublicIPAddress`, `azure:network/publicIp:PublicIp`, and
`azure-native:network:PublicIPAddress` by case-insensitive exact match only. Near-miss tokens such
as `azure:network/publicIpPrefix:PublicIpPrefix` and `azure-native:network:PublicIPPrefix` SHALL
stay `Unimplemented`. Region SHALL be required. SKU (`sku`, `sku.name`), tier (`skuTier`,
`sku.tier`), allocation method (`allocationMethod`, `publicIPAllocationMethod`), and IP version
(`ipVersion`, `publicIPAddressVersion`) SHALL compare case-insensitively and treat the Pulumi
unknown placeholder as unset:

- Omitted SKU SHALL default to `Standard` and `billing_detail` SHALL state that `Standard` was
  assumed.
- `Standard` with tier `Regional` (or omitted) and method `Static` (or omitted) SHALL select SKU
  `Standard` meter `Standard IPv4 Static Public IP` (`1 Hour`, product `IP Addresses`, service
  `Virtual Network`).
- `Standard` with tier `Global` and method `Static` (or omitted) SHALL select SKU `Global` meter
  `Global IPv4 Static Public IP`.
- `Basic` with method `Static` SHALL select SKU `Basic` meter `Basic IPv4 Static Public IP`.
- `Basic` with omitted method (Azure default) or `Dynamic` SHALL select SKU `Basic` meter
  `Basic IPv4 Dynamic Public IP`, never selecting `Basic IPv4 Dynamic Public IP - Free` or
  `Public IP Prefix` rows.
- `Standard` with `Dynamic`, `Basic` with `Global` tier, `IPv6`, `StandardV2`, and any other
  unrecognized value SHALL return `InvalidArgument` (stating that `IPv6` and `StandardV2` have no
  published meter).
- Monthly cost SHALL be the hourly rate times 730, and `billing_detail` SHALL state that DDoS
  protection and data transfer are not included and SHALL name `Global` when the Global price page
  was used.

#### Scenario: Missing SKU assumes Standard and Global tier uses Global meter

- **WHEN** `azure-native:network:PublicIPAddress` in `eastus` sets `sku.tier=Global` with no
  `sku.name`
- **THEN** the quote selects `Global IPv4 Static Public IP` times 730
- **AND** `billing_detail` states `Standard` was assumed and that DDoS protection and data transfer
  are not included

#### Scenario: Basic defaults to Dynamic and ignores Free decoy

- **WHEN** `network/PublicIPAddress` in `eastus` sets `sku=Basic` with no allocation method and
  the Global page contains `Basic IPv4 Dynamic Public IP - Free` at 0.0 and
  `Basic IPv4 Dynamic Public IP` at 0.004
- **THEN** `cost_per_month` is `0.004 * 730`

#### Scenario: Invalid combinations fail as InvalidArgument

- **WHEN** a public IP specifies `Standard` with `Dynamic`, `Basic` with `Global` tier, `IPv6`, or
  `StandardV2`
- **THEN** all cost RPCs return `InvalidArgument`, `Supports` reports unsupported, and `DryRun`
  reports an invalid configuration

Tested by: TestGetProjectedCost_PublicIP_SelectsMeterForEveryValidCombination, TestGetProjectedCost_PublicIP_AmbiguityAndDecoyRejection, TestPublicIP_AllRPCs_AgreeOnValidAndRefusedInputs, TestPublicIP_NearMissTokens_ReturnUnimplemented, TestPublicIP_LegacyActualTags_MatchesProjected

### Requirement: Cross-RPC agreement, PricingSpec, and FOCUS mapping

`GetProjectedCost`, `GetActualCost`, `EstimateCost`, `GetPricingSpec`, `Supports`, and `DryRun`
SHALL agree on all valid and refused inputs across flat tags, dotted tags, and structured
`attributes` objects for both NAT Gateway and Public IP, except that `EstimateCost` SHALL refuse a
Pulumi unknown it receives directly, as it does for Load Balancer. `GetPricingSpec` SHALL return `per_hour`
with unit `hour`, assumptions naming `730 hours`, and metric hint `data_processed_gb` for NAT
Gateway. `GetActualCost` FOCUS records SHALL classify NAT Gateway as `Azure NAT Gateway` /
Network / `Network Connectivity`, and Public IP as `Virtual Network` / Network /
`Network Infrastructure`.

#### Scenario: All six RPCs agree on native attributes

- **WHEN** a native NAT Gateway or Public IP descriptor is sent with structured `attributes`
- **THEN** `GetProjectedCost`, `EstimateCost`, and 730-hour `GetActualCost` agree on the cost
- **AND** `GetPricingSpec` returns `per_hour` with unit `hour`
- **AND** the FOCUS record carries the documented service name, category, and subcategory

Tested by: TestNATGateway_AllRPCs_AgreeOnValidAndRefusedInputs, TestPublicIP_AllRPCs_AgreeOnValidAndRefusedInputs, TestGetPricingSpecEverySupportedType, TestFocusServiceClass_EverySupportedType_MatchesMicrosoftMapping, TestHandleDryRunEverySupportedType
