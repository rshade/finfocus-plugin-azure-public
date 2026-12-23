# Design: AKS Default Free Tier and `agentPoolProfiles` Pricing (#118)

## Context

FinFocus core already forwards `agentPoolProfiles` to the plugin both as dotted tags
(`agentPoolProfiles.<i>.<field>`, capped at 50 tags) and as unflattened `ResourceDescriptor.attributes`,
which `withAttributeTags` merges into the descriptor tag map before quoting or validation.

## Decisions

### Defaulting the tier without hiding unknown preview values

`aksTier` reads `Sku`, then `sku` and `sku.name` (skipping `Base`), then `sku.tier`, `skuTier`, and
`tier`. `aksTierUnknown` checks whether `Sku` or any of those tags holds `pulumiUnknownValue`.
`aksControlPlane` defaults to `Free` (and returns `tierDefaulted=true`) only when `aksTier` is
empty and `aksTierUnknown` is false. An unknown placeholder still returns `missingFieldsError("tier")`.
`Base` without a tier and `Automatic` still fall through to `InvalidArgument`. `mappedAKSTier` uses
the same check so `GetProjectedCost`, `Supports`, `DryRun`, and `GetPricingSpec` agree.

Neither `node_pool_N_*` nor `agentPoolProfiles` pool validation runs in `Supports` or `DryRun`,
keeping `agentPoolProfiles` consistent with existing `node_pool_N_*` behavior where `DryRun` reports
identity fields only.

### Modular `agentPoolProfiles` reader (`internal/pricing/aks_pools.go`)

`aksNodePools` keeps `node_pool_N_*` descriptor tags as the explicit override whenever any valid
`node_pool_N_*` tag is present. Otherwise it delegates to `aksAgentPoolProfiles`:

- Discovers all canonical non-negative integer indices under `agentPoolProfiles.<i>.*` and sorts
  them numerically (`sort.Ints`), handling more than 10 pools in numeric order.
- Rejects non-contiguous index sequences and checks `countCollapsedPoolEntries(tags["agentPoolProfiles"])`
  against the parsed pool count so truncated dotted tag sets return `InvalidArgument`
  (`agentPoolProfiles incomplete`) instead of under-pricing.
- Reads `vmSize` (required, unknown placeholder rejected), `name` (default `pool_<i+1>`), `osType`
  (`Windows` or empty/`Linux`), `scaleSetPriority` (`Spot` or empty/`Regular`), and the node count
  (`count` including `0`; else `minCount` when `enableAutoScaling=true`; else `1` with a note).
- Builds autoscaling notes (`pool <name> autoscales <min>-<max> nodes; priced at <count>`) and
  default-count notes.

### Passing pool OS and Spot priority to `quoteVM`

`aksNodeResource` forwards only `currency`, the Windows VM type (when `pool.windows`), and `priority` (only
from `pool.scaleSetPriority`). An `os` tag on an ordinary VM changes nothing. The
cluster's own `priority` tag is never copied onto node descriptors.

### Real-plan fake server filtering and note check

`retailFakeItems` filters by `serviceName` and `armSkuName` when present on real fixture rows
(leaving empty fields on synthetic test rows untouched) so multi-service fixture rows in
`plan-expected.json` (AKS control plane plus VM node rows) route cleanly to their selectors.
`judgeRealPlanOK` checks every note verbatim, except the AKS fixture's description of its node
pools, for which it requires the note that standalone `AgentPool` resources are not included.

## Verification

- Unit tests in `internal/pricing/aks_pools_test.go` and `internal/pricing/aks_test.go` cover default
  Free tier, unknown tier placeholders, the AICR cluster in dotted/attributes/Azure-tags forms,
  `node_pool_N_*` override precedence, the count/autoscaling rules, OS and Spot priority, invalid and
  truncated pools, numeric ordering past 10 pools, and RPC agreement (`Supports`, `DryRun`,
  `GetPricingSpec`, `GetProjectedCost`).
- `TestRealPulumiPlan` ratchets `azure-native/aks` for both `dotted` and `attributes`.

## Known limits

- `GetActualCost` without `resource` (FinFocus core before v0.4.2) sends no cluster inputs, so a
  missing tier stays `InvalidArgument` there instead of defaulting to Free.
- An unknown `sku` or `count` inside `attributes` is dropped by the attribute merge before pricing,
  so it looks the same as one that was not set: the cluster is quoted as Free, or the pool as 1 node,
  with the note that the value was not set.
