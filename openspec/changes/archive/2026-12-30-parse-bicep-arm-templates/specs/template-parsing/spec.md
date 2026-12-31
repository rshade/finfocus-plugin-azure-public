# template-parsing Specification

## Purpose

Parse caller-supplied Azure Bicep (`.bicep`, `.bicepparam`) and ARM deployment JSON templates (`*.json`, `*.parameters.json`) through `CostParseService` into normalized `ResourceDescriptor` entries and structured warnings without Azure authentication or network calls.

## ADDED Requirements

### Requirement: CostParseService formats, input modes, and size limits

`CostParseService.Parse` SHALL accept formats `bicep` and `arm` in `content` (`files`) and `path` (`root_path`) modes up to `1048576` cumulative raw bytes. It SHALL reject other formats with `FailedPrecondition` (`UNSUPPORTED_FORMAT`), missing or conflicting inputs with `InvalidArgument`, and inputs over `1048576` bytes with `ResourceExhausted`. It SHALL pass `RunCostParseConformance`, make zero network or subprocess calls, and never log attributes.

#### Scenario: SDK conformance and unsupported format rejection

- **WHEN** `RunCostParseConformance` runs against the plugin for `bicep` and `arm`, or `Parse` receives format `helm`
- **THEN** all conformance checks pass and format `helm` fails with `FailedPrecondition` and reason `UNSUPPORTED_FORMAT`

#### Scenario: Cumulative byte cap exceeded

- **WHEN** submitted `files` or scanned `root_path` files exceed `1048576` cumulative raw bytes
- **THEN** `Parse` returns `ResourceExhausted` naming `parse_max_input_bytes`

Tested by: TestCostParse_PluginConformance, TestParse_RequestValidation_ReturnsExpectedStatus, TestCostParse_OverGRPC_LogsCountsWithoutAttributes

### Requirement: Root-confined path scanning and template markers

In `path` mode, `Parse` SHALL traverse regular files lexically inside `os.OpenRoot`, rejecting escaping symlinks, path traversal, and non-regular files with `InvalidArgument`. Format `bicep` SHALL read `.bicep` and `.bicepparam` files. Format `arm` SHALL read `.json` files carrying an ARM deployment `$schema` or `Microsoft.*` `resources`, plus `*.parameters.json` files, ignoring unrelated JSON files while counting their bytes toward the cap. A malformed JSON file SHALL be ignored only when it has no ARM marker and is not the only file. The scan SHALL skip `.git` and `node_modules` directories and SHALL count a symlink to another scanned file once.

#### Scenario: Unrelated JSON files ignored during ARM directory scan

- **WHEN** `root_path` under format `arm` contains `template.json`, `template.parameters.json`, and `package.json`
- **THEN** `template.json` is parsed with `template.parameters.json` and `package.json` is ignored without error

#### Scenario: Escaping symlink or non-regular file rejected

- **WHEN** `root_path` contains a symlink resolving outside `root_path` or `files[].path` contains `..`
- **THEN** `Parse` returns `InvalidArgument` without reading outside the root

Tested by: TestParse_PathMode_FiltersMarkersAndCountsBytes, TestParse_UntrustedPathsAndSymlinks_ReturnsInvalidArgument, TestParse_UnrelatedJSON_IgnoredUnlessItLooksLikeATemplate, TestParse_ARMFileHandling_FollowsContent, TestParse_PathModeSymlinks_EscapesRejectedAndAliasesCountedOnce

### Requirement: Parse options and regional location resolution

`Parse` SHALL accept only `options.location` (scalar string) and `options.parameters` (map of scalar strings, numbers, or booleans), rejecting unknown option keys or non-scalar values with `InvalidArgument`. `options.location` SHALL supply `resourceGroup().location` and `deployment().location`, whose names and IDs stay unknown, and `options.parameters` SHALL override parameter files and template defaults, converted to the declared parameter type (a value that does not convert is `InvalidArgument`). A parameter value that is set but cannot be evaluated SHALL be unknown, never the template default. A parameter file or `options.parameters` entry that applies to no template SHALL emit `parameters_skipped`. Emitting any regional priced resource with an empty region SHALL return `InvalidArgument`.

#### Scenario: Options override parameter files and resolve resource group location

- **WHEN** a template sets `location` from `resourceGroup().location` and a SKU parameter overridden by `options.parameters`
- **THEN** the emitted descriptor carries `options.location` as `region` and the overridden SKU

#### Scenario: Missing location rejected only for regional priced resources

- **WHEN** `options.location` is omitted for a template with a regional VM using `resourceGroup().location` versus a template with only zero-cost resources
- **THEN** the VM template returns `InvalidArgument` naming `location` and the zero-cost template succeeds

Tested by: TestParse_OptionsAndParameters_PrecedenceAndValidation, TestParse_MissingRegion_RequiredOnlyForRegionalPricedResources, TestParse_StringOptions_CoerceToDeclaredType, TestParse_DeploymentIdentity_StaysUnknown, TestParse_UnresolvedParameterValues_NeverFallBackToDefaults, TestParse_ParameterFiles_ResolveVariablesAndWarnWhenUnused

### Requirement: Static expression, condition, and loop evaluation

`Parse` SHALL statically evaluate parameters, variables, conditions, bounded `for` and `copy` loops, and pure string, logical, numeric, and collection expressions under AST depth, step, and byte caps. Bicep `existing` resources and `false` conditions SHALL be omitted (`false` conditions emit `resource_skipped`); unknown conditions SHALL include the resource and emit `condition_unresolved`. Runtime calls (`reference`, `listKeys`) SHALL be omitted from `attributes` and listed sorted in `unknown_properties`. An unresolved value inside an object in a list SHALL keep the list and emit `property_unresolved`, because `unknown_properties` cannot name a list element. A loop whose count cannot be evaluated SHALL emit one instance and `loop_unresolved`; a negative count or one over 256 SHALL be `InvalidArgument`.

#### Scenario: Unresolved loop count is reported

- **WHEN** a resource loops over a parameter that has no value
- **THEN** one instance is emitted with a `loop_unresolved` warning

#### Scenario: False condition, unknown condition, and existing resource

- **WHEN** a template declares an `existing` VNet, a resource with a `false` condition, and a resource with an unresolvable condition
- **THEN** the `existing` VNet is omitted silently, the `false` resource is omitted with `resource_skipped`, and the unknown-condition resource is emitted with `condition_unresolved`

#### Scenario: Runtime expression omitted from attributes and recorded as unknown

- **WHEN** a resource property evaluates a runtime `reference(...)` or `listKeys(...)` call
- **THEN** that property key is absent from `resource.attributes` (never `null`) and its dot-path appears in `unknown_properties`

Tested by: TestParse_ConditionsAndExisting_FilterAndWarn, TestParse_UnknownExpressions_OmittedAndListedSorted, TestParse_LoopsAndEvaluationBudgets_BoundedAndDeterministic, TestParse_UnresolvedLoops_WarnInsteadOfCountingOnceSilently, TestParse_InvalidLoopCounts_ReturnInvalidArgument, TestParse_CopyIndexAndCopyBlocks_Expand, TestParse_UnknownsInsideLists_KeepTheListAndWarn, TestParse_NullHandling_SeparatesNullFromUnknown, TestParse_HostileInput_IsBounded, TestParse_OversizedShapes_FinishQuickly, TestParse_LargeOrdinaryTemplate_FitsBudgets, TestParse_SelfReferencingLoop_StopsAtStepBudget, TestParse_SafeAccessChain_ShortCircuitsToFallback, TestParse_UnresolvedSpreadsAndKeys_NeverLeaveStaleValues, TestParse_UnresolvedComputedKey_HidesEarlierProperties, TestParse_BicepOperatorsAndLiterals_MatchTheLanguage, TestParse_SkippedParent_WarnsForEachChild, TestParse_NestedModuleLoops_StopAtStepBudget, TestParse_BicepSyntaxForms_DoNotFailTheFile

### Requirement: Local Bicep module expansion and external deployment warnings

In `bicep` mode, `Parse` SHALL expand relative local `.bicep` modules (from `files` or confined within `root_path`) using evaluated module `params` and scope `location`, expanding module loops once per instance, prefixing child `source_id` values with `<moduleSymbol>/` (`<moduleSymbol>[<index>]/` in a loop), and rejecting module cycles or depth-cap breaches with `InvalidArgument`. Registry modules (`br:`, `ts:`) and ARM `Microsoft.Resources/deployments` with `templateLink` SHALL be skipped with `module_skipped` or `nested_deployment_skipped` warnings and zero network calls. An inline ARM nested deployment SHALL be evaluated in the scope its `expressionEvaluationOptions` names, `outer` by default and `inner` under `languageVersion` `2.0`.

#### Scenario: Local Bicep module expanded and registry module warned

- **WHEN** `main.bicep` invokes `./modules/vm.bicep` with parameters and `br/public:avm/res/key-vault/vault:0.9.0`
- **THEN** the local module's VM is emitted with prefixed `source_id` and evaluated parameters, and the registry module emits a `module_skipped` warning

#### Scenario: Cyclic local modules rejected

- **WHEN** two local `.bicep` modules reference each other in a cycle
- **THEN** `Parse` returns `InvalidArgument` identifying the module cycle

Tested by: TestParse_LocalBicepModules_ExpandsWithScopedParameters, TestParse_ExternalModulesAndLinkedDeployments_EmitsWarning, TestParse_ModuleCycleOrDepthExceeded_ReturnsInvalidArgument, TestParse_ModuleLoops_ExpandEveryInstanceWithItsParameters, TestParse_ModuleGraph_DetachedCycleRejectedAndModuleParamsNotDoubled, TestParse_ModuleDepthOverCap_ReturnsInvalidArgument, TestParse_NestedDeployments_UseTheirExpressionScope, TestParse_NestedDeploymentParameters_NeverFallBackToDefaults, TestParse_NestedDeployments_LanguageVersion2DefaultsToInnerScope, TestParse_NestedDeploymentDepthOverCap_ReturnsInvalidArgument, TestParse_UnconditionalModuleFanOut_StopsAtStepBudget, TestParse_ModuleScope_UsesOnlyResourceGroupLocation

### Requirement: Azure resource mapping and child location inheritance

`Parse` SHALL map supported `Microsoft.*` types (case-insensitively, stripping `@<api-version>`) to `azure-native:` tokens (and `Microsoft.Web/sites` with comma-token `functionapp` and without `workflowapp` to `azure:appservice/functionApp:FunctionApp`), unwrap ARM `properties.*` into `attributes` without the ARM `type` and `apiVersion`, inherit parent `location` on child resources when omitted, and skip unsupported types with `resource_skipped`. Children of an `existing` parent SHALL be emitted. When a child's parent cannot be identified, the location that every possible declared parent shares SHALL be used with a `location_assumed` warning. `source_id` values SHALL be unique, with a `#2` suffix for a repeated ARM name. Cloud tags SHALL stay in `attributes.tags` and out of the descriptor `tags`. Credential fields (names containing `password`, `secret`, `token`, `credential`, `connectionString`, or a private, API, access, account, or shared key, ignoring case and separators) and `customData`, `userData`, `additionalUnattendContent`, `protectedSettings`, `appSettings`, and `sslCertificates` SHALL be left out of `attributes` at any depth. Attributes over 64 KiB SHALL be reduced by leaving out the largest properties, listed in `unknown_properties` with an `attributes_truncated` warning. Every supported type other than `storage/BlobStorage` SHALL parse and price through `GetProjectedCost`.

#### Scenario: Supported Bicep and ARM fixtures price end to end

- **WHEN** Bicep and ARM fixtures for every mapped `Microsoft.*` type are passed to `Parse` and then to `GetProjectedCost`
- **THEN** every resource resolves to a recognized token and produces the expected monthly cost or documented missing-usage error

#### Scenario: Child resource inherits parent location and non-function site is skipped

- **WHEN** a nested `Microsoft.Sql/servers/databases` omits `location` under an `eastus` server and a `Microsoft.Web/sites` omits `functionapp` in `kind`
- **THEN** the database receives region `eastus` and the plain web site is skipped with `resource_skipped`

Tested by: TestBicepAndARMFixtures_ParseToProjectedCost_MatchesExpected, TestBicepAndARMFixtures_EveryMappedType_PricedOrNamesMissingInput, TestARMMappings_AllSupportedTypes_HaveFixturesAndMatchClassifier, TestParse_ChildResources_InheritParentLocation, TestParse_ExistingParents_KeepTheirChildren, TestParse_ParentReferences_ResolveLocation, TestParse_ChildLocations_NeverGuessed, TestParse_AssumedParentLocation_Warns, TestParse_IndexedResourceProperty_ResolvesThatInstance, TestParse_ARMParentByName_IgnoresUnrelatedSibling, TestParse_NestedSymbols_ResolveWithinTheirParent, TestParse_NestedChildInResourceLoop_EmitsPerInstance, TestParse_DuplicateARMNames_GetUniqueSourceIDs, TestParse_CloudTags_StayOutOfDescriptorTags, TestParse_CredentialFields_AreRedacted, TestParse_SecureParameters_NeverReachOrdinaryAttributes, TestParse_SharedPropertiesVariable_KeepsResourcesSeparate, TestParse_EnvelopeSpreads_ApplyBeforePropertiesAreUnwrapped, TestParse_Secrets_RedactedThroughVariablesAndLists, TestParse_EmptyBlocks_SurviveForWindowsDetection, TestParse_OversizedAttributes_TrimmedWithWarning, TestParse_ARMEnvelopeType_StaysOutOfAttributes
