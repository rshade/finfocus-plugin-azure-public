# Design: AKS default node pool

## Context

`withAttributeTags` already turns both input forms into dotted tags. Pulumi sends
`defaultNodePool.vmSize`. Terraform writes blocks as lists, so it sends `defaultNodePool.0.vmSize`.
`agentPoolProfiles` pools already have a count rule, autoscaling notes, and VM pricing.

## Goals / Non-Goals

**Goals:** one count rule for both pool sources, and no quiet total without nodes.

**Non-Goals:** see the proposal.

## Decisions

### Share the count rule through field names

The two pool shapes differ only in property names, so the count function takes the names as a small
struct. Copying the function would let the two rules drift apart. The autoscaling flag is
`autoScalingEnabled`, or `enableAutoScaling` as `azurerm` 3.x and `pulumi-azure` 5.x name it.

### Zero is "not set" for a default pool

Terraform state writes `0` for an unset number, and Azure requires at least one node in a default
pool. A zero `nodeCount` or `minCount` is therefore read as missing. `agentPoolProfiles` keeps `0`
as a real count, because a user pool can have none.

### A present block without a size is an error

`hasBlockTag` decides whether the block is there. If it is and `vmSize` is missing or unknown, the
call fails and names the key. `agentPoolProfiles` does the same. This also covers a host that sends
only the collapsed `defaultNodePool` name, which used to get a control-plane total.

### Windows from `osSku`

The provider schema lists `Windows2019` and `Windows2022` for the default pool but has no `osType`
there. A value that starts with `Windows` selects the Windows meter. Whether Azure accepts it on a
default pool was not checked. A default pool can't be Spot in the schema, so priority is not read.

### The quote carries its usage input

`monthlyQuote` held a flag for the tag override. With a third source it holds the input's name
instead, chosen where the pools are read, so `GetPricingSpec` has no list of cases to keep in step.

## Risks / Trade-offs

- [Totals rise and a budget check may start to fail] → The pull request says so.
- [An unknown `nodeCount` is dropped before pricing and looks unset] → One node with a note, the
  existing limit for `agentPoolProfiles`.
- [State holds the live count of an autoscaled pool, a plan has none] → The count wins when it is
  there, so state can differ from the plan after the pool scales. The note gives the range.
