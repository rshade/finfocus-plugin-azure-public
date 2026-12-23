# Design: Zero-cost Azure resources (#133)

## Context

Ten structural, networking, and identity Azure resource types have no direct Azure Retail Prices
meter. Returning `Unimplemented` for them forces callers to treat free scaffolding as unpriced
errors, while returning 0 directly without calling the Retail Prices API gives clean plan totals
and keeps the plugin stateless with zero network overhead.

## Decisions

### Static exact-match table (`internal/pricing/zerocost.go`)

- One static slice `zeroCostResources` stores the ten entries, each with `canonical`, `classic`,
  `native`, HTTPS `source`, and `detail` (`no direct charge for <canonical>...`).
- `lookupZeroCost` trims whitespace and compares with `strings.EqualFold` against the whole
  `canonical`, `classic`, or `native` string. No prefix, suffix, segment, or substring matching is
  performed, preventing accidental matches on paid types such as `azure-native:cdn:Route`,
  `azure-native:azurestackhci:NetworkInterface`, or association resources.

### Paid exception on `network/NetworkInterface`

- Network interfaces with Accelerated Connections (`serviceName eq 'Virtual Network'`, product
  `Accelerated Connections`, meters `A1/A2/A4/A8 Management NIC`) carry hourly charges.
- `zeroCostResource.validate` reads `auxiliarySku` and `auxiliaryMode` via `pulumiTag`. Any
  non-empty value other than `None` (case-insensitive) returns `codes.Unimplemented` naming
  `Accelerated Connections`.
- Because `attributeTags` drops values containing the Pulumi unknown placeholder and `pulumiTag`
  skips it, an unknown auxiliary input reads as unset and remains zero-cost with no special-case
  code.

### Paid exception on subnets and virtual networks

- A standard service endpoint is billed per virtual network per hour (meter `Standard Service
  Endpoint Virtual Network`). Basic service endpoints are free.
- `hasStandardServiceEndpoint` looks for `serviceEndpoints[].networkIdentifier`, on the subnet or
  on a subnet declared inline on its virtual network, and `validate` returns `Unimplemented`.
- An identifier that is still unknown at preview is dropped before pricing, so the quote is 0.
  `billing_detail` says standard service endpoints are billed separately.

### Shared `Supports` and `DryRun` check

- Zero-cost types have no Retail Prices API query, so `MapDescriptorToQuery` continues returning
  `ErrUnsupportedResourceType` for them.
- `Supports` and `HandleDryRun` call `checkZeroCostSupport` after `withAttributeTags` (and inside
  `HandleDryRun`'s over-limit error path so oversize descriptors on zero-cost types still report
  `resource_type_supported=true, configuration_valid=false`).
- `dryRunDescriptor` already infers provider `azure` for `azure:`, `azure-native:`, and bare
  canonical tokens, so `finfocus plugin inspect` works with a resource type alone.

### RPC responses, FOCUS omission, and manifest validation

- `quoteZeroCost` populates `monthlyQuote{zeroCost: true}` with cost 0, unit price 0,
  `descriptorCurrency(resource)`, `entry.detail`, empty breakdown, and no license or lifecycle
  fields.
- `GetProjectedCost` and `EstimateCost` return 0 and pass `ValidateGetProjectedCostResponse` and
  `ValidateEstimateCostResponse`. `EstimateCost` propagates `classifyResource`'s error so the
  Accelerated Connections message is preserved.
- `GetActualCost` skips `buildFocusRecord` when `quote.zeroCost` is true (avoiding the warning log
  path and leaving `FocusRecord` nil even when a billing account id is set) and uses
  `confidenceHigh` (`azure-retail-prices[confidence:HIGH]`).
- `GetPricingSpec` emits `billing_mode: "zero_cost"`, `rate_per_unit: 0`, empty `unit`, one
  assumption stating there is no direct charge, and no `metric_hints`.
- `SupportedResourceTypes()` adds the ten canonical names (total 20, sorted) and updates
  `manifest.json` and `manifest.yaml`. `registry.IsValidManifestBillingMode("zero_cost")` is
  `false` in `finfocus-spec` v0.8.8, so `specBillingModes()` omits `zero_cost` to keep
  `registry.ValidatePluginManifest` passing.

## Verification

- `internal/pricing/zerocost_test.go` verifies all 30 tokens across all six RPCs with a
  fail-on-request HTTP server, case insensitivity, currency overrides, nil client, `plugin inspect`
  `DryRun`, near-miss and paid exclusions, `auxiliarySku`/`auxiliaryMode` (tags, attributes,
  `None`, unknown placeholder), foreign providers, descriptor size limits, `GetActualCost` windows
  including 0 hours and zero FOCUS warning logs, table HTTPS sources, and real gRPC through
  `pluginsdk.NewServer`.
