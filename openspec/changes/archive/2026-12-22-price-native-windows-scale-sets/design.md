# Design: Price Native Windows Scale Sets

## Context

`azure-native:compute:VirtualMachineScaleSet` nests guest OS and Hybrid Benefit fields under
`virtualMachineProfile`. On `GetProjectedCost` (`withAttributeTags`) and `EstimateCost`
(`descriptorFromEstimate` -> `quoteVM`), pricing already multiplies by `sku.capacity`, selects
Spot from `virtualMachineProfile.priority`, formats `billing_detail`, and populates licence cost
fields through `vmLicenseCosts`. Fixing `vmOSWindows` and `vmHybridLicense` makes all of those
work for native Windows scale sets with no other calculator changes.

## Decisions

### Native scale-set Windows detection (`internal/pricing/vm_input.go`)

- `vmOSWindows` adds:
  - `hasBlockTag(tags, "virtualMachineProfile.osProfile.windowsConfiguration")` for dotted tags and
    expanded `attributes`.
  - `strings.EqualFold(pulumiTag(tags, "virtualMachineProfile.storageProfile.osDisk.osType"), "Windows")`
    for disk-based OS declarations (case-insensitive; skips empty, `<nil>`, and the Pulumi unknown
    placeholder).
- `virtualMachineProfile` as one collapsed string is not read. The text has no escaping, so a block
  cannot be told from a user string such as `userData` without a parser that guesses. Hosts that
  send dotted tags or `attributes` carry the block itself; others keep the Linux price they had.

### Empty nested blocks in `attributes` (`internal/pricing/attributes.go`)

- `expandAttributeNode` emits `addAttributeTag(tags, node.path, typed)` for an empty
  `map[string]any{}` at `node.depth > 1` (after `skipAttributeSegment` and
  `skipAttributeContainer`). This preserves `virtualMachineProfile.osProfile.windowsConfiguration`
  (and `osProfile.windowsConfiguration`) as `"map[]"` on `GetProjectedCost` when `attributes`
  contains an empty `{}` block, matching `EstimateCost`. Empty lists `[]` and `nil` are not maps
  and remain Linux.

### Nested Hybrid Benefit (`internal/pricing/vm_input.go`)

- `vmHybridLicense` reads `pulumiTag(resource.GetTags(), "licenseType", "virtualMachineProfile.licenseType")`.
  Top-level `licenseType` wins whenever it is set (including non-AHB values such as `None`), while
  empty, `<nil>`, and the Pulumi unknown placeholder fall through as unset.

## Verification

- `internal/pricing/vm_input_test.go` verifies `vmOSWindows`, `vmHybridLicense`,
  `GetProjectedCost`, and `EstimateCost` across dotted tags, `attributes`,
  empty `{}`, `null`, `[]`, Linux profiles, `osType`, nested and top-level `licenseType`
  precedence, unknown placeholders, Spot, capacity 3 (`411.72` included / `210.24` BYOL), licence
  cost fields, `NotFound` when no Windows row exists, and a hostile `userData` string.
