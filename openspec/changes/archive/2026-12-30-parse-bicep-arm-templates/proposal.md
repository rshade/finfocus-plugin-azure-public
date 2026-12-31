# Proposal: Parse Bicep and ARM templates via `CostParseService`

## Why

FinFocus core (`rshade/finfocus#2572`) already auto-detects `.bicep` projects as format `bicep` and routes `finfocus cost projected`, `cost history`, and `--web` requests to plugins advertising `PLUGIN_CAPABILITY_COST_PARSE`, but `azure-public` does not implement `CostParseService`, leaving native Azure Bicep and Azure Resource Manager (ARM) JSON templates without price quotes. Because Microsoft's official Bicep and ARM parsers are written in C# (.NET) and no standalone, maintained Go library exists for offline Bicep or ARM template evaluation, placing a zero-`internal/*`-dependency parser in `pkg/bicepparse` gives both `azure-public` and the wider Go ecosystem a reusable, air-gapped Bicep and ARM template parser.

## What Changes

- Add an exported, standalone `pkg/bicepparse` Go package (with zero `internal/*` imports and zero new external Go module dependencies) implementing `finfocus.v1.CostParseService/Parse` for formats `bicep` (`.bicep` and `.bicepparam`) and `arm` (ARM deployment JSON templates, including `languageVersion` `2.0` symbolic-name templates and `*.parameters.json` files) in both `content` and root-confined `path` (`os.OpenRoot`) input modes with a 1 MiB (`1048576` byte) input cap.
- Statically evaluate Bicep and ARM parameters (defaults, parameter files, and `options.parameters` overrides), `options.location` (`resourceGroup().location` and `deployment().location`), variables, 3-state conditions (`true`, `false`, unknown), common string/logical/collection built-in functions, `for` / `copy` loops with bounded iteration caps, `existing` resource skips, parent/child resource hierarchies (inheriting parent `location`), and relative local `.bicep` modules within `root_path` (emitting structured `ParseWarning` diagnostics for external `br:`/`ts:` registry modules, linked ARM `templateLink` deployments, false/unresolved conditions, and unsupported resource types).
- Translate all supported priced and zero-cost `Microsoft.*` resource types (case-insensitively, stripping `@<api-version>`) into normalized `azure-native:` (and Function App) `ResourceDescriptor` messages with ARM `properties.*` unwrapped into `attributes` and unevaluated runtime expressions (`reference()`, `listKeys()`) omitted from `attributes` and recorded in `unknown_properties`.
- Implement `pluginsdk.CostParseProvider` (`Parse`) on `pricing.Calculator` (inherited automatically by `pricing.SupportPolicyPlugin`), advertise `PLUGIN_CAPABILITY_COST_PARSE` and `pluginsdk.WithParseLimits` metadata (`parse_formats="bicep,arm"`, `parse_input_modes="content,path"`, `parse_max_input_bytes="1048576"`) in `PluginInfo()` and `ServeConfig.PluginInfo`, and regenerate `manifest.json` and `manifest.yaml` (`cost_parse` capability).
- Document `pkg/bicepparse` and `CostParseService` support in `README.md`, `CLAUDE.md`, and `CONTEXT.md`.

## Non-Goals

- Invoking `az`, `bicep`, or `.NET` child processes, or calling authenticated Azure ARM `validate` / `what-if` REST APIs.
- Fetching remote Bicep registry modules (`br:`, `ts:`) or remote HTTP/HTTPS ARM `templateLink` URLs.
- Pricing usage-only `storage/BlobStorage` (which has no standalone priced ARM resource) or non-Function `Microsoft.Web/sites` web apps.
- Adding `SOURCE_FORMAT_ARM` or `SOURCE_FORMAT_BICEP` to `ResolveResourceTypes` (protocol enum additions belong in `finfocus-spec`; `pkg/bicepparse` exports `ARMMappings()` ready for registration once `finfocus-spec` defines the enum).

## Capabilities

### New Capabilities

- `template-parsing`: Parse caller-supplied `bicep` (`.bicep`, `.bicepparam`) and `arm` (ARM JSON, `*.parameters.json`) inputs via `CostParseService/Parse` and the standalone `pkg/bicepparse` package into normalized `ResourceDescriptor` values and structured `ParseWarning` diagnostics.

### Modified Capabilities

- `plugin-info`: Advertise `PLUGIN_CAPABILITY_COST_PARSE` and `parse_formats`, `parse_input_modes`, and `parse_max_input_bytes` metadata in `GetPluginInfo` and `ServeConfig.PluginInfo` across both policy-off and policy-on modes.

## Impact

- New exported package: `pkg/bicepparse` (standalone Bicep + ARM parser, AST/evaluator, root-confined reader, resource translator, and exported `ARMMappings()`).
- Modified packages/files: `internal/pricing/calculator.go`, `internal/pricing/parse.go` (new), `internal/pricing/discovery_test.go`, `internal/pricing/manifest_test.go`, `manifest.json`, `manifest.yaml`, `go.mod` (promote `go.yaml.in/yaml/v3` or `github.com/tailscale/hujson` from indirect to direct only if used; zero new external modules), `README.md`, `CLAUDE.md`, `CONTEXT.md`.
- Upstream compatibility: Plugs directly into `finfocus-spec` `v0.8.8` (`CostParseProvider`, `ValidateParseRequest`, `ValidateParseResponse`, `RunCostParseConformance`) and FinFocus core's existing `bicep` project auto-detection and `--parse-option` flags.
