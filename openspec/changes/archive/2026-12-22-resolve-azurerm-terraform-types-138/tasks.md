# Tasks: Resolve `azurerm_*` Terraform types (#138)

## 1. Tests first

- [x] 1.1 Add `pkg/typeregistry/typeregistry_test.go` covering all 13 mappings, unknown type omission, non-Terraform format omission, `expires_at` TTL hint, and map-copy immutability. Verify: `go test -count=1 ./pkg/typeregistry/...`. Break check: fails to compile until `pkg/typeregistry/typeregistry.go` exists.
- [x] 1.2 Add `ResolveResourceTypes` tests and the registry-to-classifier drift check in `internal/pricing/resolve_types_test.go`, and update `wantCapabilities()` and `servedMethods()` in `internal/pricing/discovery_test.go` and `internal/pricing/manifest_test.go`. Verify: `go test -count=1 -run "TestGetPluginInfo_Direct_ListsImplementedCapabilities|TestGetPluginInfo_OverGRPC_SendsExplicitCapabilitiesAndType|TestResolveResourceTypes|TestExpectedManifest_Methods_MatchServedRPCs" ./internal/pricing/`. Break check: fails until `ResolveResourceTypes` and `PLUGIN_CAPABILITY_RESOLVE_RESOURCE_TYPES` are implemented.

## 2. Implementation

- [x] 2.1 Implement `pkg/typeregistry/typeregistry.go` with `TerraformMappings()` and `New()`. Verify: `go test -count=1 -race ./pkg/typeregistry/...`.
- [x] 2.2 Wire `typeRegistry` into `pricing.NewCalculator`, implement `Calculator.ResolveResourceTypes`, and append `PLUGIN_CAPABILITY_RESOLVE_RESOURCE_TYPES` to `PluginCapabilities()`. Verify: `go test -count=1 -race -run "TestGetPluginInfo|TestResolveResourceTypes|TestExpectedManifest_Methods_MatchServedRPCs" ./internal/pricing/`.
- [x] 2.3 Regenerate `manifest.json` and `manifest.yaml`. Verify: `go test -count=1 -run TestExpectedManifest ./internal/pricing/`. Break check: before regenerating, `TestExpectedManifest_CommittedFiles_MatchExpected` fails on `resolve_resource_types` and `ResolveResourceTypes`.

## 3. Documentation and verification

- [x] 3.1 Update `README.md` and `CLAUDE.md` to document the supported `azurerm_*` Terraform types and `ResolveResourceTypes`. Verify: `markdownlint-cli2 README.md CLAUDE.md`.
- [x] 3.2 Run `make build`, `make test`, `make lint`, and `make spec-check`. Verify: all exit 0.
- [x] 3.3 Check `finfocus cost projected --terraform-plan` and `--terraform-state` if a fixture can be generated with local tools. Verify: report exact results or reason skipped.
  - Result (2026-12-22, FinFocus core `a08b67cc`, `westeurope`, live prices): the plan fixture prices all eight resources of the issue's evidence table at the listed amounts. `--terraform-state` gives the same prices on `internal/pricing/testdata/terraform-real/state/<type>.tfstate`, which `TestGetProjectedCost_TerraformState_MatchesRetailPrices` also prices. Ten types come from a real `azurerm` apply against the floci-az emulator. The three scale set files are built from the plan, because floci-az has no scale sets. A real Azure apply in `swedencentral` confirmed the Linux `azurerm_virtual_machine` and both orchestrated scale sets: the fixed plugin gives the Linux guests the Linux rate, the unfixed one gives them the Windows rate.
- [x] 3.4 Price a Linux `azurerm_virtual_machine` and a Linux orchestrated scale set at the Linux rate, and add the real plan fixture in `internal/pricing/testdata/terraform-real`. Verify: `go test -count=1 -run "TestGetProjectedCost_RealTerraformPlan|TestVMOSWindows" ./internal/pricing/`. Break check: both tests fail on the Windows rate before the `vm_input.go` fix.
