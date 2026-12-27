# Proposal: Resolve the priced and zero-cost `azurerm` types, and read their nested blocks

## Why

The Terraform type table still has the 13 entries from #138, so the types priced since then work
from Pulumi and count as 0.00 from Terraform. Adding the entries alone would price some of them too
low with no error: Terraform writes a nested block as a list, so `sku { capacity = 2 }` arrives as
`sku.0.capacity`, which nothing reads.

## What Changes

- The table gains 12 priced and 10 zero-cost `azurerm` types, 35 in all.
- The blocks `sku`, `autoscaleConfiguration`, `highAvailability`, `storage`, and `model` are read
  from the Terraform one-item list as they are from the Pulumi object, on every RPC.
- Azure Cache for Redis reads a replica count of `0` as not set. Terraform state holds `0` for every
  cache without replicas, and the quote refused it.
- A test fails when a supported type has no Terraform entry and no listed reason.

Terraform totals rise, so a budget check that passed may fail. Pulumi totals do not change.

## Non-Goals

- `azurerm_cognitive_deployment` has no location. A regional or data zone deployment still fails
  with the error that names `region`.
- FinFocus core drops a whole block from a plan when one value in it is unknown until apply. The
  plugin cannot see that this happened. It needs a change in core.
- Function apps and storage blobs stay without an entry; the coverage test lists the reasons.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `type-resolution`: the wider table and its coverage rule.
- `resource-mapping`: one-item Terraform blocks.
- `redis-registry-pricing`: a replica count of `0`.

## Impact

- `pkg/typeregistry`, and `internal/pricing`: `attributes.go`, `calculator.go`, `rediscache.go`.
- The Terraform fixtures and their generator. No dependency, protocol, or core change.
