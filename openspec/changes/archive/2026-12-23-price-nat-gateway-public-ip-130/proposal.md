# Proposal: Price NAT Gateway and public IP addresses (#130, slice 1)

## Why

Issue #130 tracks fixed-fee Azure networking resources. NAT Gateways and public IP addresses appear
in almost every Azure network plan and previously returned `Unimplemented`, leaving recurring
networking spend uncounted. This first slice adds NAT Gateway and public IP pricing on top of a
shared regional-then-Global lookup and exact Consumption meter selector, leaving Application
Gateway, Firewall, Bastion, and VPN Gateway for later changes.

## What Changes

- Extract the regional-then-Global lookup and exact Consumption meter selector out of
  `internal/pricing/loadbalancer.go` into shared helpers in `internal/pricing/network_meter.go`,
  used by Load Balancer, NAT Gateway, and Public IP without changing Load Balancer behavior.
- Replace the per-type boolean flags on `mappedResource` in `internal/pricing/mapper.go` with one
  kind string and share priced resource type recognition with `classifyResource`.
- Add NAT Gateway pricing (`internal/pricing/natgateway.go`) for `network/NatGateway`,
  `azure:network/natGateway:NatGateway`, and `azure-native:network:NatGateway` (exact
  case-insensitive match), billing `Standard Gateway` (`1 Hour`, times 730) plus optional
  `data_processed_gb` / `dataProcessedGb` on `Standard Data Processed` (`1 GB`), refusing
  `StandardV2` as `InvalidArgument`, and ignoring `StandardV2 Log Enabled` and other decoys.
- Add Public IP pricing (`internal/pricing/publicip.go`) for `network/PublicIPAddress`,
  `azure:network/publicIp:PublicIp`, and `azure-native:network:PublicIPAddress` (exact
  case-insensitive match), handling `Standard` (Regional and Global tier) and `Basic` (Static and
  Dynamic, defaulting to Dynamic), assuming `Standard` when SKU is omitted with a note in
  `billing_detail`, ignoring `- Free` and `Public IP Prefix` decoys, and rejecting `Standard` with
  `Dynamic`, `Basic` with `Global`, `IPv6`, `StandardV2`, and unknown values as `InvalidArgument`.
- Wire both types consistently across `GetProjectedCost`, `GetActualCost`, `EstimateCost`,
  `GetPricingSpec`, `Supports`, `DryRun`, FOCUS (`Azure NAT Gateway` / `Network Connectivity` and
  `Virtual Network` / `Network Infrastructure`), and regenerated manifests (`manifest.json`,
  `manifest.yaml`).
- Remove public IPs and NAT gateways from the zero-cost `Unimplemented` lists while keeping
  near-miss tokens (`publicIpPrefix`, `PublicIPPrefix`, `natGatewayPublicIpAssociation`,
  `subnetNatGatewayAssociation`) `Unimplemented`.
- Add unit tests in `internal/pricing/natgateway_test.go` and `internal/pricing/publicip_test.go`
  and live integration tests in `examples/network_fixed_fee_integration_test.go`.

## Non-Goals

- Application Gateway, Azure Firewall, Azure Bastion, and VPN Gateway (deferred to later slices of
  #130).
- Terraform `azurerm_*` mappings in `pkg/typeregistry`.
- Editing `CHANGELOG.md`, `testdata/oracle`, or `testdata/pulumi-real`, or marking #130 done in
  `ROADMAP.md`.

## Capabilities

### New Capabilities

- `network-fixed-fee-pricing`: Regional-then-Global fixed-fee networking lookup, exact meter
  selection, NAT Gateway pricing, and public IP address pricing across all RPCs.

### Modified Capabilities

- `resource-mapping`: Expand `SupportedResourceTypes()` to 22 canonical types and accept exact
  canonical, classic, and native NAT Gateway and Public IP tokens.
- `zero-cost`: Remove now-priced public IPs and NAT gateways from the unpriced networking
  exclusions list.
- `focus-record`: Map NAT Gateway to `Azure NAT Gateway` / Network / `Network Connectivity` and
  Public IP to `Virtual Network` / Network / `Network Infrastructure`.
- `pricing-spec`: Document `per_hour` / `hour` specs for NAT Gateway and Public IP and the
  `data_processed_gb` hint for NAT Gateway.

## Impact

- New files: `internal/pricing/network_meter.go`, `internal/pricing/natgateway.go`,
  `internal/pricing/publicip.go`, `internal/pricing/natgateway_test.go`,
  `internal/pricing/publicip_test.go`, `examples/network_fixed_fee_integration_test.go`.
- Modified: `internal/pricing/loadbalancer.go`, `internal/pricing/mapper.go`,
  `internal/pricing/cost.go`, `internal/pricing/pulumi_sku.go`, `internal/pricing/pricingspec.go`,
  `internal/pricing/focus.go`, `internal/pricing/zerocost.go`, `internal/pricing/mapper_test.go`,
  `internal/pricing/dry_run_test.go`, `internal/pricing/pricing_spec_test.go`,
  `internal/pricing/focus_test.go`, `internal/pricing/zerocost_test.go`, `manifest.json`,
  `manifest.yaml`, `docs/focus-mapping.md`, `README.md`, `CLAUDE.md`.
