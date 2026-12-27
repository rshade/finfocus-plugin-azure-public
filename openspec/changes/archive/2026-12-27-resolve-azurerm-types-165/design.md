# Design: nested Terraform blocks

## Context

Every descriptor RPC merges `attributes` into tags in `withAttributeTags`, and `EstimateCost` does
the same in `estimateTags`. The estimators then read dotted tags such as `sku.capacity`. The
fixtures from the `azurerm` 4.81.0 provider confirm that `sku`, `autoscale_configuration`,
`high_availability`, `storage`, and `model` are lists of one object.

## Goals / Non-Goals

**Goals:** one place that knows the Terraform shape, and the same result as classic Pulumi.

**Non-Goals:** see the proposal.

## Decisions

### Add the Pulumi key next to the Terraform key

`addSingleBlockTags` copies `sku.0.capacity` to `sku.capacity`. A second key at each call site would
be missed by the next estimator, as it was here. The indexed key stays, so nothing that reads it
changes.

### A fixed list of block names

`zones`, `agentPoolProfiles`, and `georeplications` are real lists with numeric keys, so the rule
cannot apply to every key. A listed block that also has an entry `1` is left alone.

### Each source is expanded before the merge

Tags are expanded, then attributes, then attributes replace tags. Expanding after the merge would
let a stale `sku.capacity` tag win over the attribute `sku.0.capacity`. A key already present in
the same source wins.

### `defaultNodePool` and `osProfile` keep their own readers

Both already accept the two shapes, and their errors name the key the host sent.

### Coverage is checked by supported type

The test walks `SupportedResourceTypes()`, which every new type must join, and asks for a Terraform
entry or a reason. Zero-cost types are matched by their classic token.

## Risks / Trade-offs

- [The emulator drops PostgreSQL high availability and Redis shards, and has no Managed Redis] →
  Those state files are built from the plan, as the scale sets are.
- [Core drops a block with an unknown value] → Documented. MySQL then fails naming `size_gb`; a
  dropped `high_availability` block leaves the note that it is off or not known.
