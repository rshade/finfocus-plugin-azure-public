# aks-pricing Specification

## Purpose

Price an Azure Kubernetes Service cluster from the Retail Prices API: the control plane by tier
(defaulting to Free when omitted) and its node pools from inline `agentPoolProfiles`, a classic
Pulumi or Terraform `defaultNodePool`, or explicit `node_pool_N_*` tag overrides as virtual
machines.

## Requirements

### Requirement: AKS mapping and query

`containerservice/KubernetesCluster` (case-insensitive),
`azure:containerservice/kubernetesCluster:KubernetesCluster`, and
`azure-native:containerservice:ManagedCluster` SHALL map to service `Azure Kubernetes Service` with
empty `ArmSkuName` and `ProductName`, currency `USD` by default. An omitted tier SHALL default to
`Free`; a tier field holding the Pulumi unknown placeholder SHALL be `ErrMissingRequiredFields`
naming `tier`, and a type that only starts with the AKS type SHALL be `ErrUnsupportedResourceType`
(`Unimplemented` from `GetProjectedCost`, unsupported from `Supports`).

#### Scenario: Tier from tag

- **WHEN** a descriptor has type `ContainerService/KubernetesCluster` and tag `tier=Standard`
- **THEN** the query has service `Azure Kubernetes Service`, region `eastus`, and no SKU or
  product

#### Scenario: Omitted tier defaults to Free

- **WHEN** a descriptor has type `containerservice/KubernetesCluster`, region `eastus`, and no tier
- **THEN** `MapDescriptorToQuery` succeeds with service `Azure Kubernetes Service` and region
  `eastus`

#### Scenario: Unknown tier placeholder

- **WHEN** a descriptor has `Sku` set to the Pulumi unknown placeholder and no fallback tier
- **THEN** `MapDescriptorToQuery` fails with `ErrMissingRequiredFields` naming `tier`

#### Scenario: Prefix type

- **WHEN** the type is `containerservice/kubernetesclusterextra`
- **THEN** `GetProjectedCost` returns `Unimplemented` and `Supports` reports unsupported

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

#### Scenario: Two pools

- **WHEN** SKU `Standard` has pool 1 with count 2 and pool 2 with count 1
- **THEN** the breakdown is `control_plane`, `node_pool_pool_1` (2 nodes), and
  `node_pool_pool_2` (1 node)
- **AND** `pricing_category` is Standard and `billing_detail` mentions `Standard` and `730`

#### Scenario: Named pool

- **WHEN** tag `node_pool_1_name=System` is set
- **THEN** the first pool's key is `node_pool_system`

#### Scenario: Tag override ignores agentPoolProfiles

- **WHEN** a cluster has both `node_pool_1_sku`/`node_pool_1_count` descriptor tags and inline
  `agentPoolProfiles`
- **THEN** only the `node_pool_1_*` pool is priced

Tested by: TestGetProjectedCostAKSStandardTwoPools, TestGetProjectedCostAKSOverGRPC, TestGetProjectedCost_AKSNodePoolTagOverride_IgnoresAgentPoolProfiles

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

### Requirement: Long term support and Premium

Tag `support=lts` (any case) on the Standard tier, and tier `Premium` with or without
`supportPlan`, SHALL bill meter `Standard Long Term Support` instead of `Standard Uptime SLA`.
`supportPlan=AKSLongTermSupport` on the Standard or Free tier (explicit or defaulted), and
`support=lts` on the Free tier (explicit or defaulted), SHALL be `InvalidArgument`.

#### Scenario: LTS tag

- **WHEN** SKU `standard` has tag `support=LTS`
- **THEN** `control_plane` is the `Standard Long Term Support` price times 730
- **AND** `billing_detail` mentions `Long Term`

#### Scenario: Premium tier

- **WHEN** classic `skuTier=Premium` is set without `supportPlan`
- **THEN** the control plane meter is `Standard Long Term Support`

#### Scenario: LTS on defaulted Free tier

- **WHEN** no tier is set and `supportPlan=AKSLongTermSupport` or `support=lts` is present
- **THEN** the call fails with `InvalidArgument`

Tested by: TestGetProjectedCostAKSLongTermSupport, TestAKSControlPlane_RealPulumiProperties_ReadsTier, TestGetProjectedCostAKSRejectsTier

### Requirement: Free control plane is zero

The Free tier (whether set explicitly or defaulted when no tier is supplied) SHALL price the control
plane at 0 without querying the AKS price page when `kubernetesVersion` is not set, even when an
open `FreeTierInfrastructureCost Uptime SLA` row exists, and `billing_detail` SHALL say that meter
is not billed. When `kubernetesVersion` is set on a non-dry-run `GetProjectedCost` or
`EstimateCost`, an advisory AKS page lookup MAY price the `EXTENDED` support lifecycle window
without billing the free meter or changing `expires_at`. When the tier was omitted, `billing_detail`
SHALL also state `tier not set; priced as Azure's default, Free`, and `Supports`, `DryRun`, and
`GetPricingSpec` SHALL accept the cluster without querying the AKS price page. Node pools on a Free
cluster SHALL still be priced. Currency SHALL be `USD` by default.

#### Scenario: Open free meter in the fixture

- **WHEN** SKU `Free` is priced without `kubernetesVersion` and the AKS page has a non-zero
  free-tier meter
- **THEN** `control_plane` is 0, no AKS price query is made
- **AND** `billing_detail` contains `Free`, `FreeTierInfrastructureCost Uptime SLA`, and
  `not billed`

#### Scenario: Free cluster with pools

- **WHEN** SKU `Free` has two node pool tag sets and no `kubernetesVersion`
- **THEN** the pools are priced, `control_plane` is 0, and no AKS price query is made

#### Scenario: No SKU defaults to Free

- **WHEN** an AKS cluster omits `sku`, tier tags, and `kubernetesVersion`
- **THEN** `control_plane` is 0, no AKS price query is made, `Supports` and `DryRun` accept it,
  and `billing_detail` contains `tier not set; priced as Azure's default, Free` and `not billed`

Tested by: TestGetProjectedCost_AKSFreeTier_PricesControlPlaneAtZero, TestGetProjectedCost_AKSDefaultTier_PricesAsFreeWithNote, TestSupportsDryRunAndPricingSpec_AKSDefaultTier_AgreesWithProjectedCost, TestAKSSupportLifecycle_QueryCountsPerTier_MatchesExpectedLookups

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

#### Scenario: SKU beats tier tag

- **WHEN** `Sku` is `Standard` and tag `tier=Free`
- **THEN** the Standard control plane is billed

#### Scenario: Native Base with `sku.tier`

- **WHEN** `Sku` is `Base` and tag `sku.tier=Standard`
- **THEN** the meter is `Standard Uptime SLA`

#### Scenario: Automatic

- **WHEN** `Sku` is `Automatic`, with or without `sku.tier=Standard`
- **THEN** the call fails with `InvalidArgument`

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

### Requirement: AKS support lifecycle from `kubernetesVersion`

For an AKS cluster (`containerservice/KubernetesCluster`,
`azure:containerservice/kubernetesCluster:KubernetesCluster`,
`azure-native:containerservice:ManagedCluster`, or Terraform `azurerm_kubernetes_cluster` after
camelCase key mapping), non-dry-run `GetProjectedCost` and `EstimateCost` SHALL read
`kubernetesVersion` through `pulumiTag` from attributes or tags, skipping the Pulumi unknown
placeholder. When `kubernetesVersion` is set and accepted by
`plugintesting.ValidateSupportLifecycle`, the response SHALL carry `support_lifecycle` with
`product` `"azure-kubernetes-service"`, `version` verbatim, `current_phase`
`SUPPORT_PHASE_UNSPECIFIED`, unset `as_of`, and exactly two dateless windows in order: `STANDARD`
and `EXTENDED`. `STANDARD` `monthly_cost` SHALL equal the declared quote total. `EXTENDED`
`monthly_cost` SHALL equal the `Standard Long Term Support` meter times 730 plus the same node pool
costs, or the declared quote total when the declared tier already bills that meter (`Premium`, or
`Standard` with `support=lts`). On `Standard`, the `Standard Long Term Support` row SHALL be read
from the already-fetched AKS page with no extra query. On `Free`, the AKS page SHALL be fetched
advisably only when a valid version is set, without changing `expires_at`; any lookup failure, or a
missing, closed, ambiguous, non-positive, or other-currency row, SHALL leave `EXTENDED`
`monthly_cost` unset (`nil`, never zero, never an error) while keeping the window. Absence of
`kubernetesVersion`, an unknown placeholder, a version over 128 bytes or refused by
`ValidateSupportLifecycle`, or a dry-run projected cost request SHALL leave `support_lifecycle`
unset and still succeed with no Free-tier AKS query. `GetActualCost`, `GetPricingSpec`, `Supports`,
and `DryRun` SHALL remain unchanged and SHALL NOT trigger the Free-tier AKS query. Non-AKS
resources (including VMs and `AgentPool` resources) SHALL never carry `support_lifecycle`. The
emitted `support_lifecycle` SHALL pass SDK validators and merge cleanly via
`pluginsdk.MergeSupportLifecycle` with a dated lifecycle source holding `STANDARD`, `EXTENDED`, and
`END_OF_LIFE` windows without warning while keeping the plugin's phase costs.

#### Scenario: Standard cluster with version reuses the AKS page

- **WHEN** a `Standard` AKS cluster in `eastus` sets `kubernetesVersion=1.30` with `Standard Uptime SLA`
  0.1 and `Standard Long Term Support` 0.6
- **THEN** `GetProjectedCost` and `EstimateCost` each make 1 AKS query
- **AND** `support_lifecycle` has product `"azure-kubernetes-service"`, version `"1.30"`,
  `current_phase` `UNSPECIFIED`, unset `as_of`, `STANDARD` `monthly_cost` 73.0, and `EXTENDED`
  `monthly_cost` 438.0 with no dates

#### Scenario: Free cluster with version fetches LTS advisably without changing `expires_at`

- **WHEN** a declared or defaulted `Free` AKS cluster sets `kubernetesVersion=1.30`
- **THEN** `control_plane` stays 0, `expires_at` is unchanged, `STANDARD` `monthly_cost` equals the
  node pool total (0 without pools), and `EXTENDED` `monthly_cost` is 438.0 plus the node pool total
- **AND** when the advisory lookup fails or the LTS row is missing, closed, ambiguous, non-positive,
  or in another currency, the quote succeeds and `EXTENDED` `monthly_cost` is unset

#### Scenario: Dry run, other RPCs, invalid version, and non-AKS resources

- **WHEN** `GetProjectedCost` runs with `dry_run=true`, or `GetActualCost`, `GetPricingSpec`,
  `Supports`, or `DryRun` runs on a `Free` cluster with `kubernetesVersion=1.30`, or a version
  exceeds 128 bytes
- **THEN** no Free-tier AKS query is made and no `support_lifecycle` is returned

#### Scenario: Merging with a dated lifecycle source

- **WHEN** `pluginsdk.MergeSupportLifecycle` merges this plugin's `support_lifecycle` with a source
  holding dates for `STANDARD`, `EXTENDED`, and `END_OF_LIFE`
- **THEN** the merge succeeds without warning, keeps this plugin's `STANDARD` and `EXTENDED` costs,
  appends the costless `END_OF_LIFE` window, and passes `ValidateSupportLifecycle`

Tested by: TestAKSSupportLifecycle_TiersWithVersion_ReportsStandardAndExtendedWindows, TestAKSSupportLifecycle_NodePools_IncludedInBothWindows, TestAKSSupportLifecycle_NoVersionUnknownOrOverlong_LeavesLifecycleUnset, TestAKSSupportLifecycle_AdvisoryFailures_KeepsWindowWithUnsetExtendedCost, TestAKSSupportLifecycle_Currency_MatchesClusterCurrency, TestAKSSupportLifecycle_QueryCountsPerTier_MatchesExpectedLookups, TestAKSSupportLifecycle_OtherRPCsAndDryRun_DoNotQueryFreeOrAttachLifecycle, TestAKSSupportLifecycle_ProviderInputsAndNonAKS_MatchesScope, TestAKSSupportLifecycle_MergeWithDatedSource_KeepsPluginCostsWithoutWarning, TestGetProjectedCost_AKSAICRCluster_PricesInlinePools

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
