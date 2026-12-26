# Tasks: Current-generation VM recommendations and series retirement warnings (#121)

## 1. Data tables, parser, and pricing helper

- [x] 1.1 Add `vmSizeSpecs`, `vmGenerationUpgrades`, `vmRetirementCalendar`, `exactRetiredVMSizes`, and `parseVMSeries` in `internal/pricing/vm_recommendations_data.go`.
- [x] 1.2 Extract `fetchVMPrice` from `quoteVM` in `internal/pricing/cost.go` without changing `quoteVM` behavior.

## 2. Recommendation RPC and capability wiring

- [x] 2.1 Implement `Calculator.GetRecommendations` (`pluginsdk.RecommendationsProvider`) in `internal/pricing/recommendations.go` and add the injectable UTC clock on `Calculator`.
- [x] 2.2 Append `PLUGIN_CAPABILITY_RECOMMENDATIONS` last in `PluginCapabilities()`, verify `SupportPolicyPlugin` preserves it, and regenerate `manifest.json` and `manifest.yaml`.

## 3. Tests, OpenSpec, documentation, and checks

- [x] 3.1 Update capability and manifest test expectations in `internal/pricing/discovery_test.go` and `internal/pricing/manifest_test.go`.
- [x] 3.2 Add table-driven unit and gRPC tests in `internal/pricing/recommendations_test.go`.
- [x] 3.3 Add `openspec/specs/vm-recommendations/spec.md`, update `openspec/specs/plugin-info/spec.md` and `openspec/specs/manifest/spec.md`, and archive `openspec/changes/archive/2026-12-25-vm-recommendations-121/`.
- [x] 3.4 Update `README.md`, `CLAUDE.md`, `CONTEXT.md`, and tick #121 in `ROADMAP.md`.
- [x] 3.5 Run `go build ./...`, `go vet ./...`, `go vet -tags=integration ./...`, `go test -race ./...`, `golangci-lint run --timeout=9m ./...`, `make spec-check`, and `markdownlint-cli2` on changed Markdown.
