# `pkg/bicepparse` Compatibility Matrix

Pure-Go, offline, zero-external-dependency parser for Azure Bicep (`.bicep`,
`.bicepparam`) and ARM deployment JSON templates (`*.json`,
`*.parameters.json`).

## Public APIs

* **Pure-Go API** (`ParseFiles`, `ParseDir`, `Options`, `Result`, `Resource`,
  `Warning`, sentinel errors `ErrUnsupportedFormat`, `ErrInvalidInput`,
  `ErrLimitExceeded`): preserves raw ARM `Type`, `APIVersion`, `File`, `Line`,
  and mapped `PulumiType`.
* **FinFocus Adapter** (`Parse`, `Limits`, `ParseMetadata`, `ARMMappings`):
  implements the `finfocus.v1.CostParseService` RPC contract.

## Feature Support

| Feature | Bicep | ARM JSON | Notes |
| --- | --- | --- | --- |
| Templates & parameter files | `.bicep`, `.bicepparam` (`using`) | `v1` arrays, `languageVersion: "2.0"` maps, `*.parameters.json` | JSON `//` and `/* */` comments supported |
| Parameters & overrides | Defaults, `.bicepparam`, `options.parameters` | `defaultValue`, `*.parameters.json`, `options.parameters` | Options convert to the declared type. A value that cannot be evaluated is unknown, never the default. `@secure()`, `secureString`, and `secureObject` are unknown |
| Scope location | `resourceGroup().location`, `deployment().location` | Same | Supplied via `options.location` |
| Variables & expressions | Operators, `?:`, `??`, `.?`, `[?i]`, `[^i]`, `...`, `'${interp}'`, `'''...'''` | `[...]` expressions, `[[` escaping | Pure string, logical, numeric, and collection functions |
| Not evaluated | Lambdas, user-defined and imported functions, `extends` in `.bicepparam` | User-defined functions | Parsed; the value is unknown, and `extends` gives `parameters_skipped` |
| Conditions | `if (...)` | `condition` | 3-state: `true`, `false` (`resource_skipped`), unknown (`condition_unresolved`) |
| `existing` resources | Supported | Supported | Omitted from output; available for reference |
| Loops | `for` on resources, modules, and values | `copy` on resources, properties, and variables; `copyIndex()` | Bounded by `MaxLoopIterations = 256`; an unresolved count gives one instance and `loop_unresolved` |
| Child resources | Nested `resource`, `parent:`, inline lists | Nested `resources: [...]`, inline lists | Inherits parent `location` when omitted |
| Local modules / nested deployments | Relative `.bicep` modules | Inline `Microsoft.Resources/deployments`, inner or outer scope | Cycle & depth guarded (`MaxModuleDepth = 8`) |
| External modules / links | `br:`, `ts:` | `templateLink` | Skipped offline with `module_skipped` / `nested_deployment_skipped` |
| Runtime expressions | `reference()`, `listKeys()`, `environment()`, `subscription()`, `uniqueString()`, and the name or ID of `resourceGroup()` and `deployment()` | Same | Omitted from `Attributes`; listed sorted in `UnknownProperties` |
| Secrets / large payloads | Names containing `password`, `secret`, `token`, `credential`, `connectionString`, or a private, API, access, account, or shared key; `customData`, `userData`, `additionalUnattendContent`, `protectedSettings`, `appSettings`, `sslCertificates` | Same | Redacted from `Attributes` |

## Warnings

| Code | Meaning |
| --- | --- |
| `resource_skipped` | False condition, skipped parent, or unsupported type |
| `condition_unresolved` | Condition unknown; the resource or module is included |
| `loop_unresolved` | Instance count unknown; one instance is included |
| `location_assumed` | Parent not identified; the location shared by every candidate is used |
| `property_unresolved` | Unknown value that `UnknownProperties` cannot name, such as a member of an object in a list. The list is kept without it |
| `parameters_skipped` | Parameter file or `options.parameters` entry that applies to no template |
| `attributes_truncated` | Largest properties left out to fit the 64 KiB descriptor limit |
| `module_skipped`, `nested_deployment_skipped` | External module or linked template |
| `empty_template` | No supported resources found |

## Safety Limits

* `DefaultMaxInputBytes`: `1048576` (1 MiB cumulative raw bytes)
* `MaxNestingDepth`: `64`
* `MaxModuleDepth`: `8`
* `MaxLoopIterations`: `256`
* `MaxEvalSteps`: `1_000_000`
* `MaxEvalBytes`: `16 MiB`
* Directory mode uses `os.OpenRoot` with non-blocking regular-file opens on
  Unix and rejects escaping symlinks and traversal paths. It skips `.git` and
  `node_modules`, and reads a symlink to another scanned file once.
