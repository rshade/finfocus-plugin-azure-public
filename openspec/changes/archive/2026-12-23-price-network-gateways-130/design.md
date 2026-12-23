# Design: Application Gateway v2, Azure Firewall, Azure Bastion, and VPN Gateway (#130, slice 2)

## Context

Slice 1 established `fetchRegionalOrGlobal` and `selectExactMeter` in
`internal/pricing/network_meter.go` for fixed-fee networking resources. The remaining four services
in issue #130 follow the same lookup and exact Consumption meter selection rules, with one file per
service and shared quote-building helpers to avoid duplicate logic.

## Decisions

### Shared fixed-fee helpers (`internal/pricing/network_meter.go`)

- Add `fetchNetworkProductPage`, `buildNetworkHourlyQuote`, `requireRegionAndField`, and
  `parseNonNegativeInt` without modifying any existing shared helper (`fetchRegionalOrGlobal`,
  `selectExactMeter`, `declaredSKU`, etc.).
- `buildNetworkHourlyQuote` selects the primary hourly meter, multiplies by 730, optionally selects
  one addon meter (capacity units, data processed, or additional scale units), enforces single
  currency across meters (`InvalidArgument` on mismatch), and populates `unitPrice`, `components`,
  and `meters`.

### Application Gateway v2 (`internal/pricing/appgateway.go`)

- Exact case-insensitive match on `network/ApplicationGateway`,
  `azure:network/applicationGateway:ApplicationGateway`, and
  `azure-native:network:ApplicationGateway`.
- SKU resolved via `Sku`, `sku.name`, then `sku.tier` (handling one-field `{"sku":{"capacity":N}}`
  collapse as missing SKU). Accepts `Standard_v2`, `WAF_v2`, `Basic`; rejects retired v1 names
  (`Standard_Small`/`Medium`/`Large`, `WAF_Medium`/`Large`, tier `Standard`/`WAF`) and unknown SKUs.
- Queries service `Application Gateway` and the SKU's v2 product (`1/Hour`), billing `fixed` plus
  `capacity_units` (`10 * instances * 730`) from `autoscaleConfiguration.minCapacity` (0 is valid)
  else `sku.capacity` (omitting `capacity_units` if neither is set; `maxCapacity` ignored).

### Azure Firewall (`internal/pricing/firewall.go`)

- Exact case-insensitive match on `network/AzureFirewall`, `azure:network/firewall:Firewall`, and
  `azure-native:network:AzureFirewall`.
- Tier (`Basic`, `Standard`, `Premium`, required as missing field `tier`) read from `skuTier`,
  `sku.tier`, `tier`, or `Sku`/`sku` when that value is a tier. Placement (`AZFW_VNet`, `AZFW_Hub`,
  defaulting to `AZFW_VNet`) read from `skuName`, `sku.name`, or `Sku`/`sku` when it is one of
  those two.
- Hub retail SKUs map to `Basic Secured Virtual Hub`, `Standard Secure Virtual Hub`, and
  `Premium Secured Virtual Hub`. Bills `{sku} Deployment` (`1 Hour`) and optional
  `data_processed_gb` on `{sku} Data Processed` (`1 GB`), noting prescaling capacity units are not
  included.

### Azure Bastion (`internal/pricing/bastion.go`)

- Exact case-insensitive match on `network/BastionHost`, `azure:compute/bastionHost:BastionHost`,
  and `azure-native:network:BastionHost`.
- Missing SKU defaults to `Basic` (noted as assumed) on canonical and classic tokens, and is a
  missing `sku` field on the native token.
- `Developer` quotes 0 with no HTTP request, emitting a zero hourly `gateway` meter so
  `GetPricingSpec`, `GetActualCost`, and FOCUS behave identically to AKS Free.
- `scaleUnits` defaults to 2, accepts integers 2..50 (`Basic` and `Developer` allow only 2), and
  adds `(scaleUnits - 2)` times `{SKU} Additional Gateway` times 730 as `additional_scale_units`.

### VPN Gateway (`internal/pricing/vpngateway.go`)

- Exact case-insensitive match on `network/VirtualNetworkGateway`,
  `azure:network/virtualNetworkGateway:VirtualNetworkGateway`, and
  `azure-native:network:VirtualNetworkGateway`.
- Reads `gatewayType`, then generic tag `type` only for this resource type (skipping it when equal
  to the resource type token on legacy `GetActualCost`). Accepts empty or `Vpn`; rejects
  `ExpressRoute`, `LocalGateway`, ExpressRoute SKUs, and retired `Standard`/`HighPerformance`.
- Prices `Basic` (`Basic Gateway`), `VpnGw1`-`VpnGw5`, and `VpnGw1AZ`-`VpnGw5AZ` on service and
  product `VPN Gateway` (`1 Hour`), ignoring `activeActive`.

## Verification

- Table-driven unit tests in `internal/pricing/{appgateway,firewall,bastion,vpngateway}_test.go`
  cover every live meter, decoy rejection, regional and Global pages, input shapes, refused inputs
  across all six RPCs, mixed currency, query counts, Developer zero flow, and near-miss tokens.
- Live integration tests in `examples/network_fixed_fee_integration_test.go` cover all six services
  under `-tags=integration`.
