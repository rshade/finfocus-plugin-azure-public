# Proposal: Price the AKS default node pool from classic Pulumi and Terraform

## Why

A cluster from the classic `azure` Pulumi provider or from Terraform keeps its first node pool in
`defaultNodePool`, which nothing reads. The quote is the control plane alone, so a Standard cluster
with three `Standard_D4s_v5` nodes in `westeurope` is 73.00 USD a month instead of 576.70, and a
budget check on the total passes. The same cluster from `azure-native` is priced in full.

## What Changes

- A cluster with no `node_pool_N_*` tags and no `agentPoolProfiles` has its `defaultNodePool` priced
  as on-demand virtual machines, from the Pulumi object or the Terraform one-item list.
- The node count follows the rule for `agentPoolProfiles`, using `nodeCount` and
  `autoScalingEnabled`.
- A default pool with no usable VM size is `InvalidArgument`, not a total without nodes.
- The notes about node pools name `defaultNodePool` and both standalone pool types.
- `GetPricingSpec` names `defaultNodePool.nodeCount` as the usage input for these clusters.

Totals rise for every classic Pulumi and Terraform AKS cluster. The prices of `azure-native`
clusters do not change.

## Non-Goals

- Standalone pools (`AgentPool`, `KubernetesClusterNodePool`,
  `azurerm_kubernetes_cluster_node_pool`) stay `Unimplemented`. They are a new resource type with no
  location of their own, and have their own issue, #168.
- Node OS disks are not priced, as for `agentPoolProfiles`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `aks-pricing`: reads `defaultNodePool`, and the notes name it.
- `pricing-spec`: the AKS usage input hint for a default node pool.

## Impact

- `internal/pricing`: `aks.go`, `aks_pools.go`, `cost.go`, `pricingspec.go`.
- The Terraform fixtures gain an autoscaled cluster. No dependency, protocol, or core change.
