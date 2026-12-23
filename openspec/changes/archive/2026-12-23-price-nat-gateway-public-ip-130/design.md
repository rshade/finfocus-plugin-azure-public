# Design: NAT Gateway and public IP pricing (#130, slice 1)

## Context

Load Balancer already used a regional-then-Global price page lookup and an exact open-row
Consumption meter selector with ambiguity detection. NAT Gateway (published at region `Global`
only) and Public IP addresses (published in regional and `Global` pages) follow the same lookup
and selection pattern.

## Decisions

### Shared lookup and selector (`internal/pricing/network_meter.go`)

- `fetchRegionalOrGlobal` queries the resource region first, then queries `Global` only when the
  regional page returns `NotFound` or lacks a wanted row (unless the requested region is already
  `Global`). Non-`NotFound` upstream errors are returned immediately without a `Global` fallback.
- For NAT Gateway and public IP, `pageHasMeterOrConflict` keeps a regional page with conflicting
  prices, so the ambiguity error is returned. Load Balancer keeps its earlier rule: such a page
  falls back to `Global`.
- `selectExactMeter` filters to open (`EffectiveEndDate == ""`), `Consumption` rows matching exact
  service, optional product, SKU, meter name, and unit, returning `InvalidArgument` on conflicting
  prices or currencies and `ErrNotFound` when absent.

### Mapper kind refactor (`internal/pricing/mapper.go`, `internal/pricing/cost.go`)

- `mappedResource` stores one `kind` constant and `serviceName` instead of per-type booleans.
- `recognizePricedKind` is shared by `resolveMappedResource` and `classifyResource`, keeping one
  source of truth for priced Azure tokens without changing existing status codes or messages.
- `MapDescriptorToQuery` validates NAT Gateway (`validateNATGatewayInput`) and Public IP
  (`resolvePublicIPSpec`) inputs so `Supports` and `DryRun` refuse what the cost RPCs refuse.

### NAT Gateway (`internal/pricing/natgateway.go`)

- Exact case-insensitive match on `network/NatGateway`, `azure:network/natGateway:NatGateway`,
  and `azure-native:network:NatGateway`.
- Reads SKU via `declaredSKU(resource, "skuName", "sku.name")`; empty or unknown defaults to
  `Standard`, `StandardV2` returns `InvalidArgument` saying it has no published hourly rate, and
  other values return `InvalidArgument`.
- Queries service and product `NAT Gateway` (at most two requests: region then `Global`). Bills
  `Standard Gateway` (`1 Hour`, times 730) as `gateway` and optional `data_processed_gb` /
  `dataProcessedGb` on `Standard Data Processed` (`1 GB`) as `data_processed`.

### Public IP address (`internal/pricing/publicip.go`)

- Exact case-insensitive match on `network/PublicIPAddress`, `azure:network/publicIp:PublicIp`,
  and `azure-native:network:PublicIPAddress`.
- Reads SKU (`sku`, `sku.name`), tier (`skuTier`, `sku.tier`), allocation method
  (`allocationMethod`, `publicIPAllocationMethod`), and IP version (`ipVersion`,
  `publicIPAddressVersion`) case-insensitively through `pulumiTag` / `declaredSKU`. Handles
  collapsed one-field native `sku: {tier: ...}` objects as omitted SKU name.
- Missing SKU assumes `Standard` and says so in `billing_detail`. `Standard` + `Global` tier uses
  SKU `Global` / `Global IPv4 Static Public IP`; `Standard` + `Regional` uses `Standard` /
  `Standard IPv4 Static Public IP`; `Basic` defaults to `Dynamic` (`Basic IPv4 Dynamic Public IP`)
  and also supports `Static` (`Basic IPv4 Static Public IP`). Refuses `Standard` + `Dynamic`,
  `Basic` + `Global`, `IPv6`, `StandardV2`, and any other value as `InvalidArgument`.
- Queries service `Virtual Network`, product `IP Addresses`; exact product and meter matching
  excludes `Basic IPv4 Dynamic Public IP - Free` and `Public IP Prefix` rows.

### Unknown values

- An unknown SKU in the descriptor or its attributes reads as not set. `EstimateCost` keeps the
  rule from #120: an unknown value it receives directly is refused, not guessed.

## Verification

- `internal/pricing/natgateway_test.go` and `internal/pricing/publicip_test.go` verify all rows,
  decoy rejections, ambiguity errors, regional and Global pages, query count (`<= 2` for NAT
  Gateway), flat/dotted/attributes input shapes across all six RPCs, FOCUS records, pricing specs,
  and near-miss tokens.
- `examples/network_fixed_fee_integration_test.go` validates live Retail Prices responses for both
  services under `-tags=integration`.
