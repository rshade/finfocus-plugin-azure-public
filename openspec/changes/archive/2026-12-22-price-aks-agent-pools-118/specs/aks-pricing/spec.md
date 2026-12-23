## ADDED Requirements

### Requirement: Inline agentPoolProfiles node pools

When no `node_pool_N_*` descriptor tags are present, `GetProjectedCost` SHALL read inline
`agentPoolProfiles.<i>.*` pools from the merged tag view (dotted tags or `attributes`) in numeric
index order, including clusters with more than 10 pools. Each pool SHALL be priced through `quoteVM`
using `vmSize` and the node count rule: `count` when present (`0` is valid and prices 0), else
`minCount` when `enableAutoScaling` is `true` and `minCount` is present, else `1` with a note
stating Azure's default count. When `enableAutoScaling` is `true`, `billing_detail` SHALL include
the scaling range and priced count. Each pool SHALL be keyed as `node_pool_<snake name>` (default
`pool_<i+1>`), with duplicate keys rejected as `InvalidArgument`. `osType=Windows` SHALL price the
Windows VM meter (empty or `Linux` is Linux), and `scaleSetPriority=Spot` SHALL price the Spot VM
meter (empty or `Regular` is on-demand). A cluster `priority=Spot` tag SHALL NOT reach inline node
pools. Azure resource `tags` containing `node_pool_*` keys SHALL NOT override `agentPoolProfiles` or
cause double counting. Missing or unknown `vmSize`, negative or non-integer counts, unsupported
`osType` or `scaleSetPriority`, non-contiguous indices, or a collapsed `agentPoolProfiles` value
naming more pools than have dotted entries (`agentPoolProfiles incomplete`) SHALL return
`InvalidArgument`.

#### Scenario: AICR cluster in dotted and attributes forms

- **WHEN** an `azure-native:containerservice:ManagedCluster` in `eastus` has no `sku`, a
  `Standard_D4s_v3` `system` pool of 1 node, and a `Standard_ND96isr_H100_v5` `gpunodes` pool of 2
  nodes, sent either as dotted tags or as `attributes`
- **THEN** `control_plane` is 0, `node_pool_system` is 140.16, `node_pool_gpunodes` is 143,547.20,
  and `cost_per_month` is 143,687.36

#### Scenario: Autoscaling pool without count

- **WHEN** a pool named `gpunodes` omits `count` and sets `enableAutoScaling=true`, `minCount=2`,
  `maxCount=4`
- **THEN** the pool is priced for 2 nodes
- **AND** `billing_detail` contains `pool gpunodes autoscales 2-4 nodes; priced at 2`

#### Scenario: Windows and Spot pool options

- **WHEN** a pool sets `osType=Windows` or `scaleSetPriority=Spot`
- **THEN** the Windows or Spot VM meter is billed instead of the Linux on-demand meter

#### Scenario: Truncated dotted keys

- **WHEN** `agentPoolProfiles` lists `system,gpunodes` and only pool 0 has dotted keys
- **THEN** `GetProjectedCost` fails with `InvalidArgument` containing `agentPoolProfiles incomplete`

Tested by: TestGetProjectedCost_AKSAICRCluster_PricesInlinePools, TestGetProjectedCost_AKSAgentPoolCountRule_PricesExpectedCount, TestGetProjectedCost_AKSAgentPoolOSAndPriority_SelectsMatchingMeter, TestGetProjectedCost_AKSAgentPoolValidation_RejectsInvalidAndTruncated, TestGetProjectedCost_AKSAgentPoolsOverTen_OrdersNumerically, TestRealPulumiPlan

## MODIFIED Requirements

### Requirement: AKS mapping and query

`containerservice/KubernetesCluster` (case-insensitive),
`azure:containerservice/kubernetesCluster:KubernetesCluster`, and
`azure-native:containerservice:ManagedCluster` SHALL map to service `Azure Kubernetes Service` with
empty `ArmSkuName` and `ProductName`, currency `USD` by default. An omitted tier SHALL default to
`Free`; a tier field holding the Pulumi unknown placeholder SHALL be `ErrMissingRequiredFields`
naming `tier`, and a type that only starts with the AKS type SHALL be `ErrUnsupportedResourceType`
(`Unimplemented` from `GetProjectedCost`, unsupported from `Supports`).

#### Scenario: Omitted tier defaults to Free

- **WHEN** a descriptor has type `containerservice/KubernetesCluster`, region `eastus`, and no tier
- **THEN** `MapDescriptorToQuery` succeeds with service `Azure Kubernetes Service` and region
  `eastus`

#### Scenario: Unknown tier placeholder

- **WHEN** a descriptor has `Sku` set to the Pulumi unknown placeholder and no fallback tier
- **THEN** `MapDescriptorToQuery` fails with `ErrMissingRequiredFields` naming `tier`

Tested by: TestMapDescriptorToQueryAKS, TestSupportsAKS, TestGetProjectedCostAKSPrefixIsUnsupported, TestSupportsDryRunAndPricingSpec_AKSDefaultTier_AgreesWithProjectedCost

### Requirement: Standard control plane and node pools

The Standard tier SHALL bill meter `Standard Uptime SLA` (unit `1 Hour`) times 730 as component
`control_plane`. When any `node_pool_N_*` descriptor tag (`node_pool_N_sku`, `node_pool_N_count`,
or `node_pool_N_name`) is present, those tags SHALL be the only node pool source (overriding inline
`agentPoolProfiles`), with optional `node_pool_N_name` (default `pool_N`), each priced as one
on-demand VM times 730 times the count under key `node_pool_<name>` (name lower-cased). A cluster
`priority=Spot` tag SHALL NOT price nodes at the Spot rate. `cost_per_month` SHALL equal the
component sum, and the AKS price filter SHALL carry region, service, `priceType eq 'Consumption'`,
and currency but no `armSkuName` or `productName`.

#### Scenario: Tag override ignores agentPoolProfiles

- **WHEN** a cluster has both `node_pool_1_sku`/`node_pool_1_count` descriptor tags and inline
  `agentPoolProfiles`
- **THEN** only the `node_pool_1_*` pool is priced

Tested by: TestGetProjectedCostAKSStandardTwoPools, TestGetProjectedCostAKSOverGRPC, TestGetProjectedCost_AKSNodePoolTagOverride_IgnoresAgentPoolProfiles

### Requirement: Long term support and Premium

Tag `support=lts` (any case) on the Standard tier, and tier `Premium` with or without
`supportPlan`, SHALL bill meter `Standard Long Term Support` instead of `Standard Uptime SLA`.
`supportPlan=AKSLongTermSupport` on the Standard or Free tier (explicit or defaulted), and
`support=lts` on the Free tier (explicit or defaulted), SHALL be `InvalidArgument`.

#### Scenario: LTS on defaulted Free tier

- **WHEN** no tier is set and `supportPlan=AKSLongTermSupport` or `support=lts` is present
- **THEN** the call fails with `InvalidArgument`

Tested by: TestGetProjectedCostAKSLongTermSupport, TestAKSControlPlane_RealPulumiProperties_ReadsTier, TestGetProjectedCostAKSRejectsTier

### Requirement: Free control plane is zero

The Free tier (whether set explicitly or defaulted when no tier is supplied) SHALL price the control
plane at 0 without querying the AKS price page, even when an open
`FreeTierInfrastructureCost Uptime SLA` row exists, and `billing_detail` SHALL say that meter is not
billed. When the tier was omitted, `billing_detail` SHALL also state
`tier not set; priced as Azure's default, Free`, and `Supports`, `DryRun`, and `GetPricingSpec`
SHALL accept the cluster. Node pools on a Free cluster SHALL still be priced. Currency SHALL be
`USD`.

#### Scenario: No sku defaults to Free

- **WHEN** an AKS cluster omits `sku` and tier tags
- **THEN** `control_plane` is 0, no AKS price query is made, `Supports` and `DryRun` accept it,
  and `billing_detail` contains `tier not set; priced as Azure's default, Free` and `not billed`

Tested by: TestGetProjectedCost_AKSFreeTier_PricesControlPlaneAtZero, TestGetProjectedCost_AKSDefaultTier_PricesAsFreeWithNote, TestSupportsDryRunAndPricingSpec_AKSDefaultTier_AgreesWithProjectedCost

### Requirement: Tier sources and precedence

The descriptor `Sku` (or tag `sku` or `sku.name`) SHALL win over the generic tag `tier`, unless it
is native `Base` or the Pulumi unknown placeholder; then native `sku.tier`, classic `skuTier`, or
tag `tier` SHALL be read, with the per-type properties winning over `tier`. When no tier is supplied
anywhere, the tier SHALL default to `Free`; if `Sku` or any tier tag holds the Pulumi unknown
placeholder and no concrete tier resolves, the call SHALL fail with `InvalidArgument`. Native `Base`
with no tier SHALL be `InvalidArgument`. Tier `Automatic`, in `Sku` or a tag, SHALL be
`InvalidArgument` even when `sku.tier` is set. `GetActualCost` without a `resource` descriptor
SHALL NOT default the tier: its tags carry no cluster inputs, so a missing tier SHALL be
`InvalidArgument` naming `tier`.

#### Scenario: Unknown placeholder does not default to Free

- **WHEN** `Sku` or tag `tier` holds the Pulumi unknown placeholder and no fallback tier is set
- **THEN** the call fails with `InvalidArgument` naming `tier`

#### Scenario: Actual cost from tags without a tier

- **WHEN** `GetActualCost` has no `resource` and its tags name an AKS type and region but no tier
- **THEN** the call fails with `InvalidArgument` naming `tier`, not a 0 USD result

Tested by: TestGetProjectedCostAKSTierSources, TestAKSControlPlane_RealPulumiProperties_ReadsTier, TestGetProjectedCostAKSRejectsTier, TestGetProjectedCost_AKSUnknownTierPlaceholder_ReturnsInvalidArgument, TestGetActualCost_AKSTagsWithoutTier_ReturnsInvalidArgument

### Requirement: Invalid node pools and missing meters

A `node_pool_N_*` tag set with a missing, zero, or non-integer `node_pool_N_count`, a missing
`node_pool_N_sku`, or a gap (pool 2 without pool 1) SHALL be `InvalidArgument` naming the tag. A
missing control plane meter SHALL be `NotFound` naming the meter, and a node SKU with no VM price
SHALL be `NotFound`. A cluster with neither pool source SHALL say `node pools not included`, name
`agentPoolProfiles`, state that standalone `AgentPool` resources are not included, and SHALL NOT
tell callers to set `node_pool_N_sku` or `node_pool_N_count`.

#### Scenario: No pools guidance

- **WHEN** a cluster has neither `node_pool_N_*` tags nor `agentPoolProfiles`
- **THEN** `billing_detail` contains `node pools not included`, `agentPoolProfiles`, and `AgentPool`
- **AND** `billing_detail` does not mention `node_pool_N_sku` or `node_pool_N_count`

Tested by: TestGetProjectedCostAKSRejectsNodePools, TestGetProjectedCostAKSMissingMeterIsNotFound, TestGetProjectedCostAKSNodeNotFound, TestGetProjectedCost_AKSWithoutNodePools_SaysPoolsNotIncluded, TestGetProjectedCost_AKSDefaultTier_PricesAsFreeWithNote
