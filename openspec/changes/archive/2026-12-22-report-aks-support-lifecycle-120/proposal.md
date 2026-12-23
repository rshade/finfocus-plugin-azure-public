# Proposal: Report AKS Support Lifecycle from kubernetesVersion (#120)

## Why

AKS clusters previously ignored `kubernetesVersion` and reported only their declared monthly cost.
With `finfocus-spec` v0.8.8 pinned, `GetProjectedCostResponse` and `EstimateCostResponse` carry
`support_lifecycle` (`SupportLifecycle`), and a separate lifecycle source (finfocus-spec#691)
supplies the version support dates that core merges in via `pluginsdk.MergeSupportLifecycle`.
This plugin must not embed a version calendar or dates (`CONTEXT.md` Hard No 4), so it reports the
cluster's `kubernetesVersion` and the monthly cost of the `STANDARD` and `EXTENDED` phases.

## What Changes

- Add `internal/pricing/aks_lifecycle.go` to read `kubernetesVersion` through `pulumiTag` (so the
  Pulumi unknown placeholder reads as unset) on AKS clusters from tags or `attributes` across
  native `ManagedCluster`, classic `KubernetesCluster`, and Terraform `azurerm_kubernetes_cluster`
  inputs (camelCase `kubernetesVersion` as sent by core).
- Populate `support_lifecycle` on `GetProjectedCost` (non-dry-run) and `EstimateCost` with
  `product: "azure-kubernetes-service"`, `version` verbatim, `current_phase: UNSPECIFIED`, unset
  `as_of`, and two dateless windows in order: `STANDARD` (declared quote total) and `EXTENDED`
  (`Standard Long Term Support` meter times 730 plus the same node pool costs, or equal to the
  declared quote total when already on `Premium` or `Standard` with `support=lts`).
- Reuse the already-fetched AKS price page on `Standard` with no extra query. On `Free`, fetch the
  AKS page advisably only when a valid version is set without changing `expires_at`; leave the
  `EXTENDED` `monthly_cost` unset (`nil`, never zero, never an error) on any advisory lookup error
  or missing, closed, ambiguous, non-positive, or other-currency row.
- Leave `support_lifecycle` unset (and still succeed) when no version is set, when the version
  exceeds 128 bytes or fails `ValidateSupportLifecycle`, or on dry-run projected cost requests.
- Gate lifecycle construction through `quoteOptions` so `GetActualCost`, `GetPricingSpec`,
  `Supports`, and `DryRun` stay unchanged and never trigger the Free-tier advisory AKS lookup.
- Flatten nested `attributes` in `descriptorFromEstimate` so `EstimateCost` handles structured
  native AKS `sku` and `agentPoolProfiles` alongside `kubernetesVersion`.
- Add unit tests in `internal/pricing/aks_lifecycle_test.go` covering both RPCs, every tier, node
  pools, advisory failures, currency, query counts, other RPCs, dry run, SDK validators, and
  `pluginsdk.MergeSupportLifecycle`.

## Non-Goals

- Embedding Kubernetes release calendars, support dates, `current_phase`, `as_of`, or `END_OF_LIFE`
  windows.
- Serving `SupportLifecycleSourceService` or AKS support policy rules (tracked in #126).
- Changing `cost_per_month`, `cost_breakdown`, `meters`, `billing_detail`, or `expires_at`.

## Capabilities

### Modified Capabilities

- `aks-pricing`: Report `support_lifecycle` (`STANDARD` and `EXTENDED` phase costs without dates)
  from `kubernetesVersion` on `GetProjectedCost` and `EstimateCost`, with advisory Free-tier LTS
  lookup and zero extra queries for unversioned Free clusters or other RPCs.
- `estimate-cost`: Flatten nested attributes in `descriptorFromEstimate` and attach AKS
  `support_lifecycle` to `EstimateCostResponse`.

## Impact

- New files: `internal/pricing/aks_lifecycle.go`, `internal/pricing/aks_lifecycle_test.go`.
- Modified: `internal/pricing/aks.go`, `internal/pricing/cost.go`,
  `internal/pricing/calculator.go`, `internal/pricing/alternatives.go`,
  `internal/pricing/aks_pools_test.go`, `CLAUDE.md`, `README.md`, `ROADMAP.md`.
- No `finfocus-spec` or manifest change required.
