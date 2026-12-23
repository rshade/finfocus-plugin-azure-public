# Tasks: Price Native Windows Scale Sets

## 1. Tests first

- [x] 1.1 Add unit tests in `internal/pricing/vm_input_test.go` covering `vmOSWindows`, `vmHybridLicense`, `GetProjectedCost`, and `EstimateCost` for native Windows scale sets (dotted tags, attributes, `osType`, `null`, `[]`, Linux, Hybrid Benefit precedence and unknown placeholder, Spot, capacity 3, licence fields, and hostile strings) and confirm they fail before implementation.

## 2. Implementation

- [x] 2.1 Update `vmOSWindows` and `vmHybridLicense` in `internal/pricing/vm_input.go` to read `virtualMachineProfile.osProfile.windowsConfiguration` (dotted tags and attributes), `virtualMachineProfile.storageProfile.osDisk.osType`, and `virtualMachineProfile.licenseType`.
- [x] 2.2 Emit nested empty map leaves in `expandAttributeNode` (`internal/pricing/attributes.go`) so empty `windowsConfiguration: {}` objects in `attributes` work on `GetProjectedCost` as well as `EstimateCost`.

## 3. OpenSpec, docs, and verification

- [x] 3.1 Archive this change under `openspec/changes/archive/2026-12-22-price-native-windows-scale-sets/` and update `openspec/specs/vm-pricing/spec.md`.
- [x] 3.2 Update `CLAUDE.md` where it describes Windows detection (leave `CHANGELOG.md` untouched).
- [x] 3.3 Run `go build ./...`, `go vet ./...`, `go test -race ./internal/pricing/...`, `golangci-lint run --timeout=9m ./internal/pricing/...`, `make spec-check`, and `markdownlint-cli2` on changed markdown files.
