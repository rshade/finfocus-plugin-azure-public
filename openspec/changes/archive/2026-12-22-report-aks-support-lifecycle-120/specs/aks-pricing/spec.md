## MODIFIED Requirements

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

#### Scenario: No sku defaults to Free

- **WHEN** an AKS cluster omits `sku`, tier tags, and `kubernetesVersion`
- **THEN** `control_plane` is 0, no AKS price query is made, `Supports` and `DryRun` accept it,
  and `billing_detail` contains `tier not set; priced as Azure's default, Free` and `not billed`

Tested by: TestGetProjectedCost_AKSFreeTier_PricesControlPlaneAtZero, TestGetProjectedCost_AKSDefaultTier_PricesAsFreeWithNote, TestSupportsDryRunAndPricingSpec_AKSDefaultTier_AgreesWithProjectedCost, TestAKSSupportLifecycle_QueryCountsPerTier_MatchesExpectedLookups

## ADDED Requirements

### Requirement: AKS support lifecycle from kubernetesVersion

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

#### Scenario: Free cluster with version fetches LTS advisably without changing expires_at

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
