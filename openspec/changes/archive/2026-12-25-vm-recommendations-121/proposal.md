# Proposal: Current-generation VM recommendations and series retirement warnings (#121)

## Why

Issue #121 adds `GetRecommendations` to `Calculator` using only the declared `ResourceDescriptor`
and public Azure Retail Prices API data, staying within the architectural boundaries in
`CONTEXT.md` and `ROADMAP.md` (no Azure authentication, no usage data, no persistent storage, and
no embedded price catalog).

## What Changes

- Add `internal/pricing/vm_recommendations_data.go` with the 94-row VM size spec table, the 64
  generation-upgrade size pairs (Dv2/DSv2, Dsv4/Ddsv4, Esv4/Edsv4, Ev3/Esv3 to v5 AMD targets),
  the Azure VM series retirement calendar (read 2026-12-25), and the size-to-series parser.
- Extract `fetchVMPrice` in `internal/pricing/cost.go` so `quoteVM` and generation-upgrade pricing
  share the cached VM price lookup without triggering preview, reservation, or all-region advisory
  queries.
- Add `internal/pricing/recommendations.go` implementing `pluginsdk.RecommendationsProvider` on
  `Calculator` (`GetRecommendations`) with generation-upgrade (`generation_upgrade`) and
  series-retirement (`series_retirement`) recommendations, stable SHA-256 IDs, deduplication, and
  SDK filter, visibility, sort, pagination, and page-summary helpers.
- Append `PLUGIN_CAPABILITY_RECOMMENDATIONS` last in `PluginCapabilities()`, verify
  `SupportPolicyPlugin` preserves it, and regenerate `manifest.json` and `manifest.yaml` (adding
  `recommendations` capability and `GetRecommendations` method).
- Add table-driven unit and gRPC tests in `internal/pricing/recommendations_test.go` and update
  existing capability and manifest test expectations in `internal/pricing/discovery_test.go` and
  `internal/pricing/manifest_test.go`.
- Add `openspec/specs/vm-recommendations/spec.md`, update `openspec/specs/plugin-info/spec.md` and
  `openspec/specs/manifest/spec.md`, and update `README.md`, `CLAUDE.md`, `CONTEXT.md`, and
  `ROADMAP.md`.

## Non-Goals

- Rightsizing, idle detection, reservation/savings-plan purchase recommendations, or region
  recommendations (all outside public-price boundaries).
- Serving `DismissRecommendation` (remains `Unimplemented`).
- Modifying `quoteVM` output or advisory behavior.

## Capabilities

### New Capabilities

- `vm-recommendations`: Generation-upgrade cost recommendations and VM series retirement
  reliability warnings served via `GetRecommendations`.

### Modified Capabilities

- `plugin-info`: Advertise `PLUGIN_CAPABILITY_RECOMMENDATIONS` last in `PluginCapabilities()`,
  reflect `supports_recommendations=true` in legacy metadata, and clarify that dismissals (not
  recommendations) are unserved.
- `manifest`: Include `GetRecommendations` in `service_definition.methods` and `recommendations`
  in `capabilities`.

## Impact

- New files: `internal/pricing/vm_recommendations_data.go`, `internal/pricing/recommendations.go`,
  `internal/pricing/recommendations_test.go`, `openspec/specs/vm-recommendations/spec.md`.
- Modified: `internal/pricing/calculator.go`, `internal/pricing/cost.go`,
  `internal/pricing/support_policy.go`, `internal/pricing/discovery_test.go`,
  `internal/pricing/manifest_test.go`, `manifest.json`, `manifest.yaml`,
  `openspec/specs/plugin-info/spec.md`, `openspec/specs/manifest/spec.md`, `README.md`,
  `CLAUDE.md`, `CONTEXT.md`, `ROADMAP.md`.
