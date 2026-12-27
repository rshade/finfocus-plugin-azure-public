## MODIFIED Requirements

### Requirement: Invalid default node pool

A `defaultNodePool` that is present with a missing or unknown `vmSize`, or with a negative or
non-integer `nodeCount`, `minCount`, or `maxCount`, SHALL be `InvalidArgument` naming the key. When
no node pool source is present and the attribute `terraform:unknownProperties` lists
`defaultNodePool`, the call SHALL be `InvalidArgument` naming `defaultNodePool`. It SHALL NOT return
a total without nodes. A listed field inside the pool, or another listed property, SHALL NOT cause
this error.

#### Scenario: Only the collapsed name arrives

- **WHEN** the cluster has tag `defaultNodePool=system` and no dotted keys
- **THEN** the call fails with `InvalidArgument` naming `defaultNodePool.vmSize`

#### Scenario: Terraform plan does not know the pool

- **WHEN** a cluster has no node pool and `terraform:unknownProperties` lists `defaultNodePool`
- **THEN** `GetProjectedCost`, `GetPricingSpec`, and `EstimateCost` fail with `InvalidArgument`
  naming `defaultNodePool`

#### Scenario: Other unknown properties

- **WHEN** `terraform:unknownProperties` lists `identity` but not `defaultNodePool`
- **THEN** the cluster is priced

Tested by: TestGetProjectedCost_AKSDefaultNodePoolInvalid_ReturnsInvalidArgument, TestDescriptorRPCs_AKSDefaultNodePoolUnknown_IsRefused, TestGetProjectedCost_AKSOtherUnknowns_StillPriced
