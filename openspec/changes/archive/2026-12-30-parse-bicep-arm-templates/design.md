# Design: Parse Bicep and ARM Templates (`pkg/bicepparse`)

## Context

See `proposal.md` for motivation. `finfocus-spec` `v0.8.8` already ships `finfocus.v1.CostParseService`, `pluginsdk.CostParseProvider`, `pluginsdk.WithParseLimits`, `pluginsdk.ValidateParseRequest`, `pluginsdk.ValidateParseResponse`, and `plugintesting.RunCostParseConformance`. FinFocus core (`rshade/finfocus#2572`) already auto-detects `.bicep` files as format `bicep` and passes `--parse-option location=<region>` and `--parse-option parameters.<name>=<value>` to `CostParseService.Parse`. `finfocus-plugin-aws-public` (`#544`) established the reference pattern with `pkg/cfnparse`.

## Goals / Non-Goals

**Goals:**

- Design `pkg/bicepparse` as a standalone, idiomatic Go package under `pkg/` with zero `internal/*` imports and zero new external Go module dependencies so other FinFocus repositories and third-party Go tools can import it directly or extract it into a dedicated module.
- Share one 3-state static evaluator and `azure-native:` descriptor mapper across both native Bicep (`.bicep`, `.bicepparam`) and ARM JSON (`deploymentTemplate.json`, `languageVersion` `2.0`, `*.parameters.json`).
- Keep `internal/pricing` estimators and `SupportPolicyPlugin` (`azure-aks-support`) working unchanged on parsed descriptors.

**Non-Goals:**

- Full Bicep type-checking or deployment-time validation (such as Azure quota, RBAC, or schema version checks).
- Executing external binaries (`bicep`, `az`, `dotnet`) or CGO/WASM parser bindings.

## Decisions

### 1. Standalone exported `pkg/bicepparse` package with zero new dependencies

- **Decision:** Place the entire parser, evaluator, root-confined file loader, and ARM-to-Pulumi resource mapper in `pkg/bicepparse` with zero imports from `internal/*`. Promote `github.com/tailscale/hujson` (already an indirect dependency in `go.mod`) only if needed to strip `//` and `/* */` comments from ARM JSON templates before `encoding/json` decoding, and implement a pure-Go lexer and recursive-descent parser for `.bicep`, `.bicepparam`, and ARM `[...]` template expressions. Expose both the FinFocus RPC entrypoint (`Parse(ctx, *finfocusv1.ParseRequest) (*finfocusv1.ParseResponse, error)`, `Limits()`, `ParseMetadata()`, `ARMMappings()`) and pure-Go helpers so Go callers outside FinFocus RPC handlers can parse Bicep/ARM bytes directly.
- **Rationale:** No standalone, maintained Go library exists for Bicep or offline ARM expression evaluation:
  - Microsoft's `Azure/bicep`, `Azure/template-analyzer`, and `Azure/arm-template-parser` are 100% C# (.NET).
  - `Azure/azure-sdk-for-go` (`armresources`, `armbicep`) requires live Azure AD authentication and network calls, violating `CONTEXT.md`.
  - Security scanners (`aquasecurity/trivy`, `Checkmarx/kics`) embed internal parsers inside monolithic repositories with large transitive dependency trees; `trivy` also requires pre-compiling `.bicep` via the external `bicep` CLI.
  - Tree-sitter / ANTLR grammars (`wazero-tree-sitter`, `antlr4`) provide raw syntax nodes without expression/loop/module evaluation and add CGO (breaking `linux`/`darwin`/`windows` GoReleaser cross-compilation) or WASM runtime overhead.

### 2. Unified intermediate representation and 3-state static evaluator

- **Decision:** Parse both `.bicep` files and ARM JSON templates (`"resources": [...]` v1 arrays and `languageVersion: "2.0"` symbolic-name `"resources": { "<sym>": {...} }` maps) into a common template AST (`paramDecl`, `varDecl`, `resourceDecl`, `moduleDecl`) evaluated by a single 3-state engine:
  - Expression states: `evalResolved` (concrete JSON-compatible value, preserving `0`, `false`, and `""`), `evalUnknown` (runtime/unresolvable value), and `evalOmitted` (`null` property omission where applicable).
  - Condition states: `condTrue`, `condFalse` (omit resource and emit `resource_skipped`), and `condUnknown` (include resource and emit `condition_unresolved`).
  - Bicep `existing` resources are reference-only (available to child `parent` and static property lookups such as `.name`) and are never emitted as billable or zero-cost resources.
  - Supported static functions cover Bicep operators (`?:`, `??`, `.?`, string interpolation `'...${expr}...'`, multi-line `'''...'''`, `==`, `!=`, `=~`, `!~`, `<`, `<=`, `>`, `>=`, `&&`, `||`, `!`, `+`, `-`, `*`, `/`, `%`) and ARM/Bicep functions (`parameters`, `variables`, `concat`, `format`, `toLower`, `toUpper`, `trim`, `split`, `join`, `replace`, `substring`, `startsWith`, `endsWith`, `contains`, `empty`, `length`, `min`, `max`, `range`, `union`, `intersection`, `first`, `last`, `take`, `skip`, `bool`, `int`, `string`, `json`, `coalesce`, `equals`, `and`, `or`, `not`, `if`, `resourceGroup`, `deployment`, `subscription`, `resourceId`, and deterministic `uniqueString` when all arguments are resolved).
  - Runtime-only functions (`reference`, `listKeys`, `list*`, `environment`, `az.*` runtime outputs, unresolved `@secure()` parameters) evaluate to `evalUnknown`, omitting the target key from `ResourceDescriptor.attributes` (never `null`) and recording the sorted dot-path in `ParsedResource.unknown_properties`.
- **Alternatives considered:** Translating `.bicep` text to ARM JSON strings first and parsing JSON again. Rejected because lowering directly to the shared Go AST preserves physical `.bicep` line numbers for syntax diagnostics and avoids double serialization.

### 3. Options contract aligned with FinFocus core

- **Decision:** Accept `options.location` (scalar string) and `options.parameters` (object of scalar strings, numbers, or booleans); reject any other option key with `InvalidArgument`. Parameter precedence (highest to lowest): `options.parameters` → paired `.bicepparam` / `*.parameters.json` values → template `param` default values. `options.location` populates `resourceGroup().location` and `deployment().location`. Validate non-empty `region` after condition/existing/type filtering so templates emitting only zero-cost or regionless resources (`GlobalProvisionedManaged` AI deployments) succeed without `options.location`.
- **Rationale:** Matches FinFocus core's `--parse-option location=eastus` and `--parse-option parameters.<k>=<v>` CLI builder (`rshade/finfocus` `internal/ingest/parse_test.go`).

### 4. Local Bicep module graph, entrypoint deduplication, and cycle/depth guards

- **Decision:** Build the local `.bicep` module graph across loaded files before emitting resources:
  - When a `.bicepparam` file declares `using './main.bicep'`, evaluate that target template with those parameter bindings.
  - Otherwise, treat any `.bicep` file that is referenced by a relative `module` declaration from another `.bicep` file in the same request as a module target rather than a separate root entrypoint, preventing double-counting in `path` mode when `main.bicep` and `modules/*.bicep` share a tree.
  - Resolve relative module paths lexically inside `files` or `os.OpenRoot`, pass evaluated `params` (and module `scope` location if overridden), prefix emitted child `source_id`s with `<moduleSymbol>/` (and `<rootFile>:<moduleSymbol>/...` when multiple root entrypoints exist), cap module recursion at `MaxModuleDepth = 8`, and reject cycles with `InvalidArgument`.
  - External registry modules (`br:`, `br/...`, `ts:`) and ARM `Microsoft.Resources/deployments` carrying `templateLink` emit `module_skipped` or `nested_deployment_skipped` warnings with zero network calls; inline ARM nested `Microsoft.Resources/deployments` (`properties.template`) expand under the same depth cap.
- **Alternatives considered:** Skipping all Bicep `module` blocks in v1. Rejected because real-world Bicep repositories (`azd`, Azure Verified Modules wrappers) almost always factor compute, database, and networking resources into `./modules/*.bicep`.

### 5. Untrusted-input confinement, evaluation budgets, and secret redaction

- **Decision:** Enforce `os.OpenRoot` lexical traversal with build-tagged `O_NONBLOCK` regular-file opens (`open_unix.go` / `open_windows.go`), `io.LimitReader` bounded at `DefaultMaxInputBytes = 1048576` (1 MiB), `MaxNestingDepth = 64`, `MaxLoopIterations = 256` per `for`/`copy` loop, `MaxEvalSteps = 1_000_000`, and `MaxEvalBytes = 16 << 20`. Exclude `@secure()` parameter values and oversized bootstrap payloads (`osProfile.customData`, `userData`) from `ResourceDescriptor.attributes` so secrets are never echoed and descriptors stay well under `pluginsdk.MaxAttributesBytes` (64 KiB).

### 6. `azure-native:` mapping, `properties.*` unwrapping, and child inheritance

- **Decision:** Export `ARMMappings()` mapping the 31 supported `Microsoft.*` resource types directly to their `azure-native:` Pulumi tokens (such as `Microsoft.Compute/virtualMachines` → `azure-native:compute:VirtualMachine` and `Microsoft.ContainerService/managedClusters` → `azure-native:containerservice:ManagedCluster`, which also enables `SupportPolicyPlugin`'s `azure-aks-support` rule on parsed Bicep/ARM clusters). Handle `Microsoft.Web/sites` conditionally: emit `azure:appservice/functionApp:FunctionApp` when comma-split `kind` tokens include `functionapp` and exclude `workflowapp`, and emit `resource_skipped` otherwise. At translation time:
  - Unwrap ARM `properties.<key>` to top-level `attributes.<key>` while keeping envelope fields (`location`, `sku`, `kind`, `zones`) so `withAttributeTags` and `pulumi_sku.go` see exact `azure-native` shapes.
  - Flatten nested child resources (`resource` blocks inside a parent, `parent: <sym>`, ARM `resources: [...]` children, and inline VNet `properties.subnets`, NSG `properties.securityRules`, and RouteTable `properties.routes`), inheriting the parent's resolved `location` whenever the child omits `location`.

### 7. Plugin and manifest integration

- **Decision:** Implement `Calculator.Parse` in `internal/pricing/parse.go`, append `PLUGIN_CAPABILITY_COST_PARSE` to `PluginCapabilities()`, attach `pluginsdk.WithParseLimits([]string{"bicep", "arm"}, []string{"content", "path"}, 1<<20)` metadata in `PluginInfo()`, and regenerate `manifest.json` and `manifest.yaml`. Because `SupportPolicyPlugin` embeds `*Calculator` and derives `SupportPolicyPluginInfo()` from `PluginInfo()`, `CostParseService` and `parse_*` metadata work identically whether the AKS support policy is `off`, `advisory`, or `mandatory`.

## Risks / Trade-offs

- **[Bicep grammar surface area beyond resource declarations]** (such as user-defined functions, complex `type` unions, or extensible providers like `microsoftGraph`) → Parse top-level unknown declarations (`func`, `extension`, `import`, `metadata`) leniently without failing the file, and degrade unsupported expression forms to `evalUnknown` (`unknown_properties`) instead of aborting the template.
- **[Double-counting local modules during directory scans]** → Module-graph root detection (Decision 4) ensures `.bicep` files imported by another `.bicep` file in the scanned root are expanded only through their `module` call sites.
- **[ARM JSON auto-detection in FinFocus core]** → Core currently auto-detects `.bicep` files as `bicep`, while standalone `.json` ARM templates require `--input-format arm` until Core adds an ARM `$schema` sniff. Advertising `parse_formats="bicep,arm"` makes `.bicep` auto-detection work immediately and supports explicit `--input-format arm` today.
