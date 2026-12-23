# Tasks: Optional AKS Support Policy Rule (#126)

## 1. Tests first

- [x] 1.1 Write failing unit, conformance, and gRPC tests in `internal/pricing/support_policy_test.go` covering every calendar row, UTC and horizon boundaries, strict version parsing without tag fallback, support plan notes, scope/provider rules, batch ordering, validation, zero HTTP, count-only logs, `RunPolicySourceConformance`, and `pluginsdk.Serve` toggle behavior.
- [x] 1.2 Write failing setting parser, `ServeConfig`, and process startup tests in `cmd/finfocus-plugin-azure-public/support_policy_test.go`.

## 2. Implementation

- [x] 2.1 Implement the AKS support calendar in `internal/pricing/aks_calendar.go`.
- [x] 2.2 Implement `SupportPolicyPlugin`, `SupportPolicyPluginInfo`, and rule `azure-aks-support` in `internal/pricing/support_policy.go`.
- [x] 2.3 Implement setting parsing in `cmd/finfocus-plugin-azure-public/support_policy.go` and wire it in `cmd/finfocus-plugin-azure-public/main.go`.

## 3. OpenSpec, documentation, and verification

- [x] 3.1 Add `openspec/specs/policy-source/spec.md`, update `openspec/specs/plugin-info/spec.md`, and archive `openspec/changes/archive/2026-12-23-aks-support-policy-126/`.
- [x] 3.2 Update `README.md`, `CLAUDE.md`, `CONTEXT.md`, and tick #126 in `ROADMAP.md`.
- [x] 3.3 Run `go build ./...`, `go vet ./...`, `go test -race ./...`, `golangci-lint run --timeout=9m ./...`, `make spec-check`, and `markdownlint-cli2` on changed Markdown.
