# Proposal: Price Application Gateway v2, Azure Firewall, Azure Bastion, and VPN Gateway (#130, slice 2)

## Why

Issue #130 tracks fixed-fee Azure networking resources. Slice 1 added NAT Gateway and public IP
pricing on top of a shared regional-then-Global lookup and exact Consumption meter selector. This
second and final slice prices Application Gateway v2, Azure Firewall, Azure Bastion, and VPN
Gateway, completing issue #130.

## What Changes

- Add shared product-page lookup (`fetchNetworkProductPage`) and hourly-plus-addon quote builder
  (`buildNetworkHourlyQuote`) helpers in `internal/pricing/network_meter.go` without altering
  existing helpers or existing resource behavior.
- Add Application Gateway v2 pricing (`internal/pricing/appgateway.go`) for
  `network/ApplicationGateway`, `azure:network/applicationGateway:ApplicationGateway`, and
  `azure-native:network:ApplicationGateway` (`Standard_v2`, `WAF_v2`, `Basic`; unit `1/Hour`;
  fixed cost plus 10 reserved capacity units per instance from `autoscaleConfiguration.minCapacity`
  or `sku.capacity`; retired v1 SKUs rejected as `InvalidArgument`).
- Add Azure Firewall pricing (`internal/pricing/firewall.go`) for `network/AzureFirewall`,
  `azure:network/firewall:Firewall`, and `azure-native:network:AzureFirewall` (`Basic`, `Standard`,
  `Premium`; VNet `AZFW_VNet` default or Hub `AZFW_Hub` with `Standard Secure Virtual Hub`;
  deployment plus optional `data_processed_gb`; prescaling capacity units noted as excluded).
- Add Azure Bastion pricing (`internal/pricing/bastion.go`) for `network/BastionHost`,
  `azure:compute/bastionHost:BastionHost`, and `azure-native:network:BastionHost` (`Developer`
  quoted at 0 without HTTP like AKS Free; `Basic`, `Standard`, `Premium`; classic/canonical
  defaulting missing SKU to `Basic` while native requires SKU; `scaleUnits` 2-50 with `Basic` and
  `Developer` limited to 2).
- Add VPN Gateway pricing (`internal/pricing/vpngateway.go`) for `network/VirtualNetworkGateway`,
  `azure:network/virtualNetworkGateway:VirtualNetworkGateway`, and
  `azure-native:network:VirtualNetworkGateway` (`Basic`, `VpnGw1`-`VpnGw5`, `VpnGw1AZ`-`VpnGw5AZ`;
  rejecting `ExpressRoute`, `LocalGateway`, ExpressRoute SKUs, and retired `Standard` and
  `HighPerformance` as `InvalidArgument`; reading generic tag `type` only for this resource type).
- Wire all four types across `GetProjectedCost`, `GetActualCost`, `EstimateCost`, `GetPricingSpec`,
  `Supports`, `DryRun`, FOCUS, and regenerated manifests (`manifest.json`, `manifest.yaml`).
- Remove `VirtualNetworkGateway` from the zero-cost unpriced networking list while keeping
  near-miss tokens (`FirewallPolicy`, `VirtualNetworkGatewayConnection`, `LocalNetworkGateway`,
  `ExpressRouteGateway`, `VpnGateway`) `Unimplemented`.
- Add unit tests in `internal/pricing/{appgateway,firewall,bastion,vpngateway}_test.go` and live
  integration tests in `examples/network_fixed_fee_integration_test.go`.
- Tick #130 in `ROADMAP.md`.

## Non-Goals

- Terraform `azurerm_*` mappings in `pkg/typeregistry`.
- Editing `CHANGELOG.md`, `testdata/oracle`, or `testdata/pulumi-real`.
- Changing any existing resource type's output, message, or status code.

## Capabilities

### Modified Capabilities

- `network-fixed-fee-pricing`: Add requirements for Application Gateway v2, Azure Firewall, Azure
  Bastion, and VPN Gateway, and extend cross-RPC, PricingSpec, and FOCUS coverage to all six types.
- `resource-mapping`: Expand `SupportedResourceTypes()` to 26 canonical types and accept exact
  canonical, classic, and native tokens for the four new services.
- `zero-cost`: Remove now-priced virtual network gateways from the unpriced networking exclusions
  list.
- `focus-record`: Map Application Gateway (`Application Gateway` / `Application Networking`),
  Azure Firewall (`Azure Firewall` / `Network Security`), Azure Bastion (`Azure Bastion` /
  `Network Security`), and VPN Gateway (`Virtual Network` / `Network Infrastructure`).
- `pricing-spec`: Document `per_hour` / `hour` specs and usage metric hints for all four services.

## Impact

- New files: `internal/pricing/appgateway.go`, `internal/pricing/firewall.go`,
  `internal/pricing/bastion.go`, `internal/pricing/vpngateway.go`,
  `internal/pricing/appgateway_test.go`, `internal/pricing/firewall_test.go`,
  `internal/pricing/bastion_test.go`, `internal/pricing/vpngateway_test.go`.
- Modified: `internal/pricing/network_meter.go`, `internal/pricing/mapper.go`,
  `internal/pricing/cost.go`, `internal/pricing/pricingspec.go`, `internal/pricing/focus.go`,
  `internal/pricing/zerocost.go`, `internal/pricing/mapper_test.go`,
  `internal/pricing/dry_run_test.go`, `internal/pricing/pricing_spec_test.go`,
  `internal/pricing/focus_test.go`, `internal/pricing/zerocost_test.go`,
  `examples/network_fixed_fee_integration_test.go`, `manifest.json`, `manifest.yaml`,
  `docs/focus-mapping.md`, `README.md`, `CLAUDE.md`, `ROADMAP.md`.
