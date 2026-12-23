# Proposal: Return zero cost for Azure resources with no direct charge (#133)

## Why

Azure plans routinely include free structural, networking, and identity resources such as resource
groups, virtual networks, subnets, network interfaces, security groups, route tables, user-assigned
managed identities, and role assignments. Previously `azure-public` declined them with
`Unimplemented`, making every plan report noisy unsupported resources even though Azure bills no
direct charge for them.

## What Changes

- Add `internal/pricing/zerocost.go` holding one static table of ten zero-cost Azure resource
  types, each with canonical name, exact classic `azure:` token, exact native `azure-native:`
  token, HTTPS source URL, and billing detail. Matching uses case-insensitive exact comparison of
  the whole type string only.
- Return `Unimplemented` for a subnet or virtual network with a standard service endpoint, which
  Azure bills per virtual network per hour.
- Enforce the paid Accelerated Connections exception on `network/NetworkInterface`: when
  `auxiliarySku` or `auxiliaryMode` (read through `pulumiTag`) is set to anything other than empty
  or `None` (any case), return `Unimplemented` naming `Accelerated Connections` and report
  unsupported in `Supports` and `DryRun`.
- Return a 0 quote (cost 0, unit price 0, currency USD or caller currency, detail text) with no
  HTTP request and no region or SKU requirement from `GetProjectedCost`, `GetActualCost`,
  `EstimateCost`, and `GetPricingSpec`.
- Share one small helper (`checkZeroCostSupport`) between `Supports` and `DryRun` so both report
  zero-cost types supported and configuration-valid without region or SKU (including `DryRun`
  type-only `plugin inspect` requests), while `MapDescriptorToQuery` keeps returning
  `ErrUnsupportedResourceType`.
- Return `billing_mode` `zero_cost`, `rate_per_unit` 0, one assumption stating there is no direct
  charge, and no `metric_hints` from `GetPricingSpec`.
- Omit `FocusRecord` (without logging the validation warning) and report `HIGH` confidence in
  `GetActualCost`. Leave license and lifecycle fields unset in `EstimateCost` and
  `GetProjectedCost`.
- Add the ten canonical names to `SupportedResourceTypes()` and regenerate `manifest.json` and
  `manifest.yaml`. Keep `specBillingModes()` restricted to modes `registry.ValidatePluginManifest`
  accepts (`finfocus-spec` v0.8.8 does not include `zero_cost` in `AllManifestBillingModes`).
- Add comprehensive tests in `internal/pricing/zerocost_test.go` using a fail-on-request HTTP
  fixture server, plus updates to existing supported-type test tables and docs.

## Non-Goals

- Terraform `azurerm_*` mappings in `pkg/typeregistry`.
- Pricing paid networking resources (public IPs, NAT gateways, private endpoints, gateways,
  peerings, public IP prefixes, DDoS protection plans, CDN routes, Azure Stack HCI NICs) or
  Accelerated Connections auxiliary SKUs.
- Modifying `CHANGELOG.md`, `testdata/oracle`, or `testdata/pulumi-real`.

## Capabilities

### New Capabilities

- `zero-cost`: Return 0 cost without calling Azure for ten Azure resource types with no direct
  charge, with exact token matching and the Accelerated Connections NIC exception.

### Modified Capabilities

- `resource-mapping`: Expand `SupportedResourceTypes()` to 20 canonical types and document that
  `MapDescriptorToQuery` keeps returning `ErrUnsupportedResourceType` for zero-cost types.
- `supports-dry-run`: Report zero-cost types supported and configuration-valid without region or
  SKU (including type-only `DryRun`), while rejecting Accelerated Connections NICs.
- `estimate-cost`: Serve zero-cost types at `cost_monthly` 0 without HTTP requests or license and
  lifecycle fields.
- `pricing-spec`: Return `billing_mode` `zero_cost`, rate 0, empty unit, one assumption, and no
  `metric_hints` for zero-cost types without requiring region or SKU.
- `actual-cost`: Report `HIGH` confidence, cost 0, and nil `focus_record` for zero-cost types.
- `focus-record`: Scope aggregate FOCUS record validation to billable supported types and omit
  FOCUS records without warning logs for zero-cost types.
- `manifest`: Document why `zero_cost` is omitted from `specBillingModes()` under `finfocus-spec`
  v0.8.8 manifest validation while the ten canonical names are listed in `resource_types`.

## Impact

- New files: `internal/pricing/zerocost.go`, `internal/pricing/zerocost_test.go`.
- Modified: `internal/pricing/cost.go`, `internal/pricing/calculator.go`,
  `internal/pricing/mapper.go`, `internal/pricing/pricingspec.go`,
  `internal/pricing/mapper_test.go`, `internal/pricing/dry_run_test.go`,
  `internal/pricing/pricing_spec_test.go`, `internal/pricing/discovery_test.go`,
  `internal/pricing/focus_test.go`, `manifest.json`, `manifest.yaml`, `README.md`, `CLAUDE.md`,
  `docs/focus-mapping.md`, `CONTEXT.md`, `ROADMAP.md`.
