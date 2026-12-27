# Spec Delta

## ADDED Requirements

### Requirement: Default node pool from classic Pulumi and Terraform

When a cluster has no `node_pool_N_*` tags and no `agentPoolProfiles` pools, `GetProjectedCost`
SHALL price `defaultNodePool` as on-demand virtual machines in the cluster region, under key
`node_pool_<snake name>` (`default` when unnamed). It SHALL read the Pulumi object
(`defaultNodePool.vmSize`) and the Terraform list (`defaultNodePool.0.vmSize`). An `osSku` that
starts with `Windows` SHALL select the Windows meter; any other value is Linux.

#### Scenario: Terraform and classic Pulumi clusters

- **WHEN** a Standard cluster in `westeurope` has a default pool of 3 `Standard_D4s_v5` nodes, from
  a Terraform plan, Terraform state, or a classic Pulumi preview
- **THEN** `cost_per_month` is 576.70: 73.00 for `control_plane` and 503.70 for the pool

#### Scenario: Another pool source is present

- **WHEN** a cluster has `defaultNodePool` and also `node_pool_N_*` tags or `agentPoolProfiles`
- **THEN** `defaultNodePool` is not priced

#### Scenario: Cluster priority does not reach the nodes

- **WHEN** the cluster has tag `priority=Spot`
- **THEN** the default pool is priced on demand

Tested by: TestGetProjectedCost_AKSDefaultNodePool_PricesNodes, TestGetProjectedCost_AKSDefaultNodePoolWithOtherSource_IsIgnored, TestRealPulumiPlan, TestGetProjectedCost_RealTerraformPlan_MatchesRetailPrices, TestGetProjectedCost_TerraformState_MatchesRetailPrices

### Requirement: Default node pool count

The default pool SHALL be priced at `nodeCount` when set, else at `minCount` when
`autoScalingEnabled` (or its older name `enableAutoScaling`) is `true`, else at 1 node with a note.
A `0` in `nodeCount`, `minCount`, or `maxCount` SHALL be read as not set. With autoscaling on,
`billing_detail` SHALL give the scaling range and the priced count.

#### Scenario: Autoscaled Terraform pool without a count

- **WHEN** a pool named `default` has no `nodeCount`, `autoScalingEnabled=true`, `minCount=2`, and
  `maxCount=5`
- **THEN** 2 nodes are priced
- **AND** `billing_detail` contains `pool default autoscales 2-5 nodes; priced at 2`

#### Scenario: Unset values in Terraform state

- **WHEN** `nodeCount` is 0, autoscaling is on, and `minCount` is 2
- **THEN** 2 nodes are priced

Tested by: TestGetProjectedCost_AKSDefaultNodePool_PricesNodes, TestGetProjectedCost_RealTerraformPlan_MatchesRetailPrices, TestGetProjectedCost_TerraformState_MatchesRetailPrices

### Requirement: Invalid default node pool

A `defaultNodePool` that is present with a missing or unknown `vmSize`, or with a negative or
non-integer `nodeCount`, `minCount`, or `maxCount`, SHALL be `InvalidArgument` naming the key. It
SHALL NOT return a total without nodes.

#### Scenario: Only the collapsed name arrives

- **WHEN** the cluster has tag `defaultNodePool=system` and no dotted keys
- **THEN** the call fails with `InvalidArgument` naming `defaultNodePool.vmSize`

Tested by: TestGetProjectedCost_AKSDefaultNodePoolInvalid_ReturnsInvalidArgument

## MODIFIED Requirements

### Requirement: Invalid node pools and missing meters

A `node_pool_N_*` tag set with a missing, zero, or non-integer `node_pool_N_count`, a missing
`node_pool_N_sku`, or a gap (pool 2 without pool 1) SHALL be `InvalidArgument` naming the tag. A
missing control plane meter SHALL be `NotFound` naming the meter, and a node SKU with no VM price
SHALL be `NotFound`. A cluster with no pool source SHALL say `node pools not included`, name
`agentPoolProfiles` and `defaultNodePool`, state that standalone `AgentPool` and
`KubernetesClusterNodePool` resources are not included, and SHALL NOT tell callers to set
`node_pool_N_sku` or `node_pool_N_count`.

#### Scenario: Fractional count

- **WHEN** `node_pool_1_count=1.5`
- **THEN** the call fails with `InvalidArgument` naming `node_pool_1_count`

#### Scenario: Missing Standard meter

- **WHEN** the AKS page has no `Standard Uptime SLA` row
- **THEN** the call fails with `NotFound` naming `Standard Uptime SLA`

#### Scenario: No pools

- **WHEN** a Standard cluster has no `node_pool_N_*` tags, `agentPoolProfiles`, or
  `defaultNodePool`
- **THEN** `billing_detail` contains `node pools not included`, `agentPoolProfiles`,
  `defaultNodePool`, `AgentPool`, and `KubernetesClusterNodePool`
- **AND** `billing_detail` does not mention `node_pool_N_sku` or `node_pool_N_count`

Tested by: TestGetProjectedCostAKSRejectsNodePools, TestGetProjectedCostAKSMissingMeterIsNotFound, TestGetProjectedCostAKSNodeNotFound, TestGetProjectedCost_AKSWithoutNodePools_SaysPoolsNotIncluded, TestGetProjectedCost_AKSDefaultTier_PricesAsFreeWithNote
