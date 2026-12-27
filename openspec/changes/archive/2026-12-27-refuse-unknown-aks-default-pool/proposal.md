# Proposal: Refuse an AKS cluster whose default node pool is unknown

## Why

FinFocus core leaves a Terraform block out of a plan when one value in it is unknown until apply
(`rshade/finfocus#2693`). A new `azurerm_kubernetes_cluster` always has such values, so it was priced
as its control plane alone: 73.00 USD a month instead of 576.70 for three `Standard_D4s_v5` nodes.
Core does name the missing block, in the attribute `terraform:unknownProperties`. The proposal for
#165 said that the plugin could not see this. That was wrong.

## What Changes

- A cluster is `InvalidArgument` when `defaultNodePool` is listed as unknown and no other node pool
  source is present.
- The documentation names the core version that was tested, and says what the plugin can see.

A new cluster in a Terraform plan now shows an error instead of a price until core sends the block.

## Non-Goals

- Pricing the nodes. The size and count do not reach the plugin, so that needs the change in core.
- Other blocks. MySQL storage already fails with an error that names `size_gb`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `aks-pricing`: an unknown default node pool is refused.

## Impact

- `internal/pricing`: `aks_pools.go` and the new `terraform_unknown.go`. No dependency or protocol
  change.
