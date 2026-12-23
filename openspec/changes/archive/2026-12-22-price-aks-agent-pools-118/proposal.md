# Proposal: Default AKS tier to Free and price `agentPoolProfiles` (#118)

## Why

An `azure-native:containerservice:ManagedCluster` declared in Pulumi often omits `sku` (relying on
Azure's default `Free` tier) and declares its node pools inline under `agentPoolProfiles[]`. Today
the plugin declines any cluster with no `sku` as missing `tier`, reads node pools only from
`node_pool_N_*` descriptor tags (never from `agentPoolProfiles`), and prints a note telling users to
set `node_pool_N_*` tags even though FinFocus core collapses Azure resource `tags` and never
expands them into descriptor keys. Real clusters therefore report 0 USD.

## What Changes

- Default an omitted AKS control-plane tier to `Free` (matching Azure ARM and both Pulumi provider
  schemas) across `GetProjectedCost`, `Supports`, `DryRun`, and `GetPricingSpec`, adding
  `tier not set; priced as Azure's default, Free` to `billing_detail` while keeping the
  `FreeTierInfrastructureCost Uptime SLA` not-billed note.
- Keep returning `InvalidArgument` when `Sku` or a tier tag holds the Pulumi unknown placeholder,
  when native `sku.name` is `Base` with no tier, when `Automatic` is set, or when `support=lts` or
  `supportPlan=AKSLongTermSupport` is combined with a defaulted or explicit `Free` tier.
- Read inline `agentPoolProfiles.<i>.*` pools from the merged tag view (after `withAttributeTags`)
  in numeric index order in `internal/pricing/aks_pools.go`, pricing `vmSize` through `quoteVM` with
  `osType` (`Windows`/`Linux`) and `scaleSetPriority` (`Spot`/`Regular`), applying the count rule
  (`count`, else `minCount` when `enableAutoScaling=true`, else 1 with a note), and rejecting
  missing/unknown `vmSize`, invalid counts, duplicate breakdown keys, index gaps, or truncated
  dotted tag sets (`agentPoolProfiles incomplete`).
- Keep `node_pool_N_*` descriptor tags as an explicit override (never pricing both sources).
- Replace the no-pools guidance note so it names `agentPoolProfiles` and states that standalone
  `AgentPool` resources are not included, and update `GetPricingSpec` metric hints so non-override
  AKS clusters advertise `agentPoolProfiles.N.count`.
- Add the AICR example cluster fixture and live `eastus` retail price rows (queried 2026-12-22),
  and add `azure-native/aks` to `realPlanMustPass` for `dotted` and `attributes`.

## Non-Goals

- Standalone `azure-native:containerservice:AgentPool` and classic
  `azure:containerservice/kubernetesClusterNodePool:KubernetesClusterNodePool` resources.
- Classic `defaultNodePool` on `azure:containerservice/kubernetesCluster:KubernetesCluster`.
- Node OS disks, load balancers, public IPs, and egress.
- Pricing the Free tier's `FreeTierInfrastructureCost Uptime SLA` meter.

## Capabilities

### Modified Capabilities

- `aks-pricing`: Default omitted AKS tier to Free across cost and discovery RPCs, price inline
  `agentPoolProfiles` node pools with OS, Spot priority, count/autoscaling rules, and truncation
  guards, and update no-pool guidance.
- `pricing-spec`: Advertise `agentPoolProfiles.N.count` as the AKS usage input hint unless
  `node_pool_N_*` override tags were used.

## Impact

- New files: `internal/pricing/aks_pools.go`, `internal/pricing/aks_pools_test.go`,
  `internal/pricing/testdata/pulumi-real/aicr-aks-inputs.json`,
  `internal/pricing/testdata/retail/aks/standard_d4s_v3_eastus.json`,
  `internal/pricing/testdata/retail/aks/standard_nd96isr_h100_v5_eastus.json`.
- Modified: `internal/pricing/aks.go`, `internal/pricing/pulumi_sku.go`, `internal/pricing/mapper.go`,
  `internal/pricing/vm_input.go`, `internal/pricing/cost.go`, `internal/pricing/pricingspec.go`,
  `internal/pricing/aks_test.go`, `internal/pricing/real_plan_test.go`,
  `internal/pricing/cost_test.go`, `CLAUDE.md`, `README.md`, `ROADMAP.md`.
- No `finfocus-spec` or FinFocus core change required.
