# zero-cost Specification

## Purpose

Return a 0 cost quote without querying the Azure Retail Prices API for Azure resources that carry
no direct charge, while continuing to reject paid networking types and free types with a paid
setting (Accelerated Connections, standard service endpoints).

## Requirements

### Requirement: Static table of zero-cost Azure resource types

The plugin SHALL maintain one static table (`internal/pricing/zerocost.go`) of ten Azure resource
types that have no direct Azure charge, each with a canonical name, exact classic `azure:` token,
exact native `azure-native:` token, HTTPS documentation source URL, and billing detail starting
with `no direct charge for <canonical>`:

- `core/ResourceGroup` (`azure:core/resourceGroup:ResourceGroup`, `azure-native:resources:ResourceGroup`)
- `network/VirtualNetwork` (`azure:network/virtualNetwork:VirtualNetwork`, `azure-native:network:VirtualNetwork`)
- `network/Subnet` (`azure:network/subnet:Subnet`, `azure-native:network:Subnet`)
- `network/NetworkInterface` (`azure:network/networkInterface:NetworkInterface`, `azure-native:network:NetworkInterface`)
- `network/NetworkSecurityGroup` (`azure:network/networkSecurityGroup:NetworkSecurityGroup`, `azure-native:network:NetworkSecurityGroup`)
- `network/NetworkSecurityRule` (`azure:network/networkSecurityRule:NetworkSecurityRule`, `azure-native:network:SecurityRule`)
- `network/RouteTable` (`azure:network/routeTable:RouteTable`, `azure-native:network:RouteTable`)
- `network/Route` (`azure:network/route:Route`, `azure-native:network:Route`)
- `managedidentity/UserAssignedIdentity` (`azure:authorization/userAssignedIdentity:UserAssignedIdentity`, `azure-native:managedidentity:UserAssignedIdentity`)
- `authorization/RoleAssignment` (`azure:authorization/assignment:Assignment`, `azure-native:authorization:RoleAssignment`)

Matching SHALL use a case-insensitive exact comparison of the whole trimmed resource type string
against the canonical, classic, or native token only, with no prefix, suffix, segment, or
substring matching. Near-miss tokens (such as
`azure:network/subnetNatGatewayAssociation:SubnetNatGatewayAssociation`) and paid networking types
(public IPs, NAT gateways, private endpoints, virtual network gateways, virtual network peerings,
public IP prefixes, DDoS protection plans, `azure-native:cdn:Route`, and
`azure-native:azurestackhci:NetworkInterface`) SHALL NOT match and SHALL stay `Unimplemented`.

#### Scenario: Exact case-insensitive match

- **WHEN** `GetProjectedCost` receives `CORE/RESOURCEGROUP` or `azure-native:network:VirtualNetwork`
- **THEN** the response has `cost_per_month` 0 and `unit_price` 0 without any HTTP request

#### Scenario: Paid and near-miss tokens stay Unimplemented

- **WHEN** a cost RPC receives `azure-native:network:PublicIPAddress`, `azure-native:cdn:Route`,
  `azure-native:azurestackhci:NetworkInterface`, or
  `azure:network/subnetNatGatewayAssociation:SubnetNatGatewayAssociation`
- **THEN** the RPC returns `Unimplemented` and `Supports` and `DryRun` report unsupported

Tested by: TestZeroCostTable_Entries_HaveHTTPSSourcesAndCanonicalNames, TestLookupZeroCost_PulumiTokens_MatchExpectedList, TestZeroCostRPCs_AllTokens_ReturnZeroWithoutHTTP, TestZeroCostRPCs_CaseInsensitiveAndCurrency_HonourInput, TestZeroCostRPCs_NearMissAndPaidTypes_ReturnUnimplemented

### Requirement: Accelerated Connections network interface exception

When a `network/NetworkInterface` (canonical, classic, or native) sets `auxiliarySku` or
`auxiliaryMode` (read through `pulumiTag` from tags or `attributes`) to any value other than empty
or `None` (any case), the plugin SHALL NOT return a zero-cost quote: cost RPCs SHALL return
`Unimplemented` with a message naming `Accelerated Connections`, `Supports` SHALL return
`supported=false` with a reason naming `Accelerated Connections`, and `DryRun` SHALL return
`resource_type_supported=false`. Because `attributeTags` drops values containing the Pulumi
unknown placeholder and `pulumiTag` skips it, an unknown `auxiliarySku` or `auxiliaryMode` reads
as unset and stays zero-cost.

#### Scenario: Accelerated Connections SKU is rejected

- **WHEN** `azure-native:network:NetworkInterface` sets `auxiliarySku=A1` or
  `auxiliaryMode=AcceleratedConnections`
- **THEN** `GetProjectedCost`, `GetActualCost`, `EstimateCost`, and `GetPricingSpec` return
  `Unimplemented` naming `Accelerated Connections`
- **AND** `Supports` and `DryRun` report the resource unsupported

#### Scenario: None and unknown placeholder stay zero-cost

- **WHEN** `azure-native:network:NetworkInterface` sets `auxiliarySku=None` or the Pulumi unknown
  placeholder
- **THEN** every RPC treats the interface as zero-cost without calling Azure

Tested by: TestZeroCostRPCs_NetworkInterfaceAuxiliarySKU_RejectsAcceleratedConnections

### Requirement: Standard service endpoint exception

When a `network/Subnet`, or a subnet declared inline on a `network/VirtualNetwork`, sets
`serviceEndpoints[].networkIdentifier`, the plugin SHALL NOT return a zero-cost quote, because Azure
bills a standard service endpoint per virtual network per hour. Cost RPCs SHALL return
`Unimplemented` with a message naming the standard service endpoint, and `Supports` and `DryRun`
SHALL report the resource unsupported. A basic service endpoint (no `networkIdentifier`) SHALL stay
zero-cost. A `networkIdentifier` that is still a Pulumi unknown reads as not set, so the quote is 0;
`billing_detail` SHALL say that standard service endpoints are billed separately.

#### Scenario: Subnet with a network identifier

- **WHEN** `azure-native:network:Subnet` has a `serviceEndpoints` entry with `networkIdentifier.id`
- **THEN** `GetProjectedCost` returns `Unimplemented` naming the standard service endpoint

#### Scenario: Basic service endpoint

- **WHEN** a `serviceEndpoints` entry sets only `service` and `locations`
- **THEN** the subnet costs 0

Tested by: TestZeroCostRPCs_StandardServiceEndpoint_IsNotFree

### Requirement: Zero-cost behavior across all RPCs

For any matched zero-cost resource under an accepted Azure provider (`azure` or `azure-native`),
every RPC SHALL succeed without sending any HTTP request and without requiring a region, SKU, or
configured pricing client:

- `GetProjectedCost`: `cost_per_month` 0, `unit_price` 0, currency `USD` (or caller currency
  tag/attribute), `billing_detail` from the table, category `STANDARD`, empty breakdown, and no
  license or lifecycle fields.
- `GetActualCost`: cost 0 across any valid window (including 0 hours), source
  `azure-retail-prices[confidence:HIGH]`, and nil `focus_record` without logging the FOCUS
  validation warning.
- `EstimateCost`: `cost_monthly` 0, currency `USD` (or caller currency attribute), category
  `STANDARD`, and no license or lifecycle fields.
- `GetPricingSpec`: `billing_mode` `zero_cost`, `rate_per_unit` 0, currency `USD` (or caller
  currency), description from the table, one assumption stating there is no direct charge, and no
  `metric_hints`.
- `Supports` and `DryRun`: supported and configuration-valid with no region or SKU (including
  `DryRun` with only `resource_type` for `plugin inspect`), using a shared check while
  `MapDescriptorToQuery` keeps returning `ErrUnsupportedResourceType`.
- Foreign providers SHALL keep returning `InvalidArgument` on descriptor cost RPCs and unsupported
  on `Supports` and `DryRun`; descriptor attribute and tag limits (`withAttributeTags`) SHALL keep
  applying.

#### Scenario: Zero-cost resource over gRPC without HTTP

- **WHEN** `Supports`, `DryRun`, `GetProjectedCost`, `GetActualCost`, `EstimateCost`, and
  `GetPricingSpec` are called over gRPC through `pluginsdk.NewServer` for
  `azure-native:resources:ResourceGroup` with no region or SKU
- **THEN** every RPC succeeds with zero cost and `zero_cost` pricing spec mode
- **AND** the price server receives zero HTTP requests

Tested by: TestZeroCostRPCs_AllTokens_ReturnZeroWithoutHTTP, TestZeroCostRPCs_CaseInsensitiveAndCurrency_HonourInput, TestZeroCostRPCs_ForeignProviderAndLimits_KeepValidationRules, TestZeroCostGetActualCost_WindowsAndFocus_LogsNoWarningAndHandlesZeroHours, TestZeroCostOverGRPC_ThroughPluginSDKServer_ReturnsZeroWithoutHTTP
