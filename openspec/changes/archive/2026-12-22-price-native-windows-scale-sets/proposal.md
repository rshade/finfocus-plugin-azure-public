# Proposal: Price Native Windows Scale Sets

## Why

`azure-native:compute:VirtualMachineScaleSet` declares guest OS settings and Azure Hybrid Benefit
under `virtualMachineProfile` (`virtualMachineProfile.osProfile.windowsConfiguration`,
`virtualMachineProfile.storageProfile.osDisk.osType`, and `virtualMachineProfile.licenseType`).
`vmOSWindows` read only top-level `osProfile` and `vmHybridLicense` read only top-level
`licenseType`, so native Windows scale sets were priced as Linux on both `GetProjectedCost` and
`EstimateCost` (for example 210.24 instead of 411.72 for three `Standard_D2s_v5` instances in
`eastus` at 0.188/hr).

## What Changes

- Detect a Windows guest in `vmOSWindows` (`internal/pricing/vm_input.go`) from:
  - `virtualMachineProfile.osProfile.windowsConfiguration` in dotted tags and in `attributes`
    (including empty `{}` objects).
  - `virtualMachineProfile.storageProfile.osDisk.osType` equal to `Windows` (any case).
- Emit nested empty maps (`len == 0` at depth > 1) in `expandAttributeNode`
  (`internal/pricing/attributes.go`) so an empty `windowsConfiguration: {}` object in `attributes`
  is preserved on `GetProjectedCost` as well as `EstimateCost`.
- Read `virtualMachineProfile.licenseType` in `vmHybridLicense` when top-level `licenseType` is
  unset or the Pulumi unknown placeholder; top-level `licenseType` wins when set.
- Add unit tests in `internal/pricing/vm_input_test.go` covering both RPCs, dotted tags,
  attributes, `osType`, Hybrid Benefit precedence and unknown placeholders, Spot,
  capacity 3, licence cost fields, and hostile strings.

## Non-Goals

- Changing pricing for Linux scale sets, classic scale sets, or standalone virtual machines.
- Editing `internal/pricing/testdata/pulumi-real/plan-expected.json` or `testdata/oracle`.
- Reading `virtualMachineProfile` sent only as one collapsed string (left Linux).

## Capabilities

### Modified Capabilities

- `vm-pricing`: Detect native scale-set Windows guests from
  `virtualMachineProfile.osProfile.windowsConfiguration` (dotted tags and attributes) and `virtualMachineProfile.storageProfile.osDisk.osType=Windows`, and
  read `virtualMachineProfile.licenseType` for Azure Hybrid Benefit with top-level precedence and
  unknown-placeholder skipping.

## Impact

- Modified: `internal/pricing/vm_input.go`, `internal/pricing/attributes.go`,
  `internal/pricing/vm_input_test.go`, `openspec/specs/vm-pricing/spec.md`, `CLAUDE.md`.
- Licence cost fields, instance count scaling, Spot pricing, and `billing_detail` follow
  automatically on `GetProjectedCost` and `EstimateCost`.
