## MODIFIED Requirements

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
`azure:network/subnetNatGatewayAssociation:SubnetNatGatewayAssociation`) and unpriced paid
networking types (private endpoints, virtual network gateways, virtual network peerings, public IP
prefixes, DDoS protection plans, `azure-native:cdn:Route`, and
`azure-native:azurestackhci:NetworkInterface`) SHALL NOT match and SHALL stay `Unimplemented`.

#### Scenario: Exact case-insensitive match

- **WHEN** `GetProjectedCost` receives `CORE/RESOURCEGROUP` or `azure-native:network:VirtualNetwork`
- **THEN** the response has `cost_per_month` 0 and `unit_price` 0 without any HTTP request

#### Scenario: Paid and near-miss tokens stay Unimplemented

- **WHEN** a cost RPC receives `azure-native:network:PublicIPPrefix`, `azure-native:cdn:Route`,
  `azure-native:azurestackhci:NetworkInterface`, or
  `azure:network/subnetNatGatewayAssociation:SubnetNatGatewayAssociation`
- **THEN** the RPC returns `Unimplemented` and `Supports` and `DryRun` report unsupported

Tested by: TestZeroCostTable_Entries_HaveHTTPSSourcesAndCanonicalNames, TestLookupZeroCost_PulumiTokens_MatchExpectedList, TestZeroCostRPCs_AllTokens_ReturnZeroWithoutHTTP, TestZeroCostRPCs_CaseInsensitiveAndCurrency_HonourInput, TestZeroCostRPCs_NearMissAndPaidTypes_ReturnUnimplemented
