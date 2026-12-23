# Proposal: Optional AKS Support Policy Rule (#126)

## Why

Issue #126 asks for an opt-in `PolicySourceService` rule that flags `azure-native` AKS clusters
whose Kubernetes version has left AKS community support or will leave it within a configured
upgrade horizon. Keeping it off by default preserves byte-for-byte existing plugin behavior when
not requested.

## What Changes

- Add `internal/pricing/aks_calendar.go` with the published AKS community support end dates for
  minor versions `1.29` through `1.37` (leaving TBD `1.38` out).
- Add `internal/pricing/support_policy.go` with `SupportPolicyPlugin` embedding `*Calculator`,
  implementing `pluginsdk.PolicySourceProvider` (`azure-aks-support`) and overriding
  `GetPluginInfo` via `SupportPolicyPluginInfo()` without modifying `Calculator` or
  `PluginCapabilities()`.
- Add `cmd/finfocus-plugin-azure-public/support_policy.go` and wire
  `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` (`off` default, `advisory`, `mandatory`) and
  `FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS` (default `90`, `0`–`36500`, unread when policy is off)
  into `cmd/finfocus-plugin-azure-public/main.go`.
- Add unit, conformance, gRPC, and process tests in `internal/pricing/support_policy_test.go` and
  `cmd/finfocus-plugin-azure-public/support_policy_test.go`.
- Add `openspec/specs/policy-source/spec.md`, update `openspec/specs/plugin-info/spec.md`, update
  `README.md`, `CLAUDE.md`, `CONTEXT.md`, and tick #126 in `ROADMAP.md`.

## Non-Goals

- Adding support dates to `internal/pricing/aks_lifecycle.go` or changing any cost RPC output.
- Advertising `GetPluginInfoResponse.settings` or modifying `manifest.json`, `manifest.yaml`, or
  `CHANGELOG.md`.
- Covering classic `azure:containerservice/kubernetesCluster:KubernetesCluster` or `AgentPool`.
- Making outbound HTTP calls during `EvaluatePolicies`.

## Capabilities

### New Capabilities

- `policy-source`: Opt-in `PolicySourceService` serving rule `azure-aks-support` against the
  embedded AKS community support calendar.

### Modified Capabilities

- `plugin-info`: Advertise `PLUGIN_CAPABILITY_POLICY_SOURCE` only when the support policy setting
  is enabled, matching `ServeConfig.PluginInfo` in both modes.

## Impact

- New files: `internal/pricing/aks_calendar.go`, `internal/pricing/support_policy.go`,
  `internal/pricing/support_policy_test.go`,
  `cmd/finfocus-plugin-azure-public/support_policy.go`,
  `cmd/finfocus-plugin-azure-public/support_policy_test.go`,
  `openspec/specs/policy-source/spec.md`.
- Modified: `cmd/finfocus-plugin-azure-public/main.go`, `openspec/specs/plugin-info/spec.md`,
  `README.md`, `CLAUDE.md`, `CONTEXT.md`, `ROADMAP.md`.
