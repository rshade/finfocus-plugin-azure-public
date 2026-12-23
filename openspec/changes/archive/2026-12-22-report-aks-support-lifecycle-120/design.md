# Design: AKS Support Lifecycle from kubernetesVersion (#120)

## Context

`finfocus-spec` v0.8.8 adds `support_lifecycle` (`SupportLifecycle`) to `GetProjectedCostResponse`
and `EstimateCostResponse`, plus `pluginsdk.MergeSupportLifecycle` so FinFocus core can merge dates
from a separate lifecycle source (finfocus-spec#691) into a pricing plugin's phase costs.

Verified live Retail Prices rows (`eastus`, service `Azure Kubernetes Service`, product
`Azure Kubernetes Service`, unit `1 Hour`, 2026-12-23): `Standard Uptime SLA` 0.1,
`Standard Long Term Support` 0.6, `FreeTierInfrastructureCost Uptime SLA` 0.05 (not billed).

## Decisions

### Dateless lifecycle with two phase windows (`internal/pricing/aks_lifecycle.go`)

- The plugin embeds no version calendar and no dates (`CONTEXT.md` Hard No 4). `current_phase`
  stays `SUPPORT_PHASE_UNSPECIFIED`, `as_of`, `start`, and `end` stay unset, and there is no
  `END_OF_LIFE` window. A phase is never inferred from the tier.
- `kubernetesVersion` is read through `pulumiTag` from the descriptor's merged tags. Native
  `ManagedCluster`, classic `KubernetesCluster`, and Terraform `azurerm_kubernetes_cluster` (whose
  `kubernetes_version` reaches the plugin as camelCase `kubernetesVersion`) all use this key. The
  Pulumi unknown placeholder reads as unset.
- Before fetching any advisory page on `Free`, `aksSupportLifecycle` validates the candidate
  `product` (`"azure-kubernetes-service"`) and verbatim `version` with
  `plugintesting.ValidateSupportLifecycle`. A version over 128 bytes or otherwise rejected returns
  `nil` without an extra query, and the quote still succeeds.
- Windows are always emitted in order: `STANDARD`, then `EXTENDED`:
  - `STANDARD` `monthly_cost` is the declared quote total (`controlMonthly + nodePoolsTotal`).
  - `EXTENDED` `monthly_cost` is `Standard Long Term Support` times 730 plus `nodePoolsTotal`.
    When the declared tier already bills that meter (`Premium` or `Standard` with `support=lts`),
    both windows equal the declared quote total directly.
  - On `Standard`, the LTS row is read from the AKS price page already fetched in `quoteAKS` with
    no extra query.
  - On `Free`, `c.fetchAdvisory` queries the AKS page in the cluster's region and currency.
    Because `fetchAdvisory` discards `ExpiresAt` and swallows transport/not-found errors, the
    advisory lookup never alters `expires_at` or fails the quote.
  - `aksExtendedMonthlyCost` requires `selectAKSControlPlane(items, aksMeterLTS)` to succeed,
    `RetailPrice` to be finite and strictly positive (`> 0`), and `itemCurrency` to match the
    cluster currency. Otherwise `EXTENDED` `monthly_cost` stays `nil` (never zero) while keeping
    the `EXTENDED` window.

### RPC scoping via `quoteOptions`

- `quoteResource` delegates to `quoteResourceWithOptions(ctx, resource, taskID, quoteOptions{})`,
  leaving `GetActualCost` and `GetPricingSpec` unchanged and unable to trigger the Free-tier
  advisory AKS lookup. `Supports` and `DryRun` never call `quoteResource`.
- `GetProjectedCost` enables `includeSupportLifecycle: !req.GetDryRun()` and clears
  `quote.supportLifecycle` on dry run. `estimateQuotedCost` enables
  `includeSupportLifecycle: true`.
- `projectedOptions` attaches `pluginsdk.WithProjectedCostSupportLifecycle` and
  `newEstimateResponse` attaches `pluginsdk.WithEstimateSupportLifecycle`, both validated by the
  existing `ValidateGetProjectedCostResponse` and `ValidateEstimateCostResponse` calls.

### Nested attributes in `descriptorFromEstimate`

- `descriptorFromEstimate` now flattens `req.GetAttributes()` via `attributeTags` (preserving
  top-level non-empty maps that collapsed to `"map[]"` so empty `osProfile.windowsConfiguration`
  blocks continue to detect Windows guests). This lets `EstimateCost` accept native AKS nested
  `sku` and `agentPoolProfiles` objects alongside `kubernetesVersion`.

## Verification

- `internal/pricing/aks_lifecycle_test.go` verifies `GetProjectedCost` and `EstimateCost` (with a
  fresh calculator per RPC) across Free (declared and defaulted), Standard, Premium, Standard with
  `support=lts`, Spot and Windows node pools, no version, unknown placeholder, over-long version,
  every advisory failure on Free and Standard, non-USD currency, per-tier query counts, zero extra
  queries from `GetActualCost`/`GetPricingSpec`/`Supports`/`DryRun`, dry-run projected cost,
  native/classic/Terraform inputs, non-AKS exclusions (VMs and AgentPool), SDK validators, and
  `pluginsdk.MergeSupportLifecycle` with a dated source.
