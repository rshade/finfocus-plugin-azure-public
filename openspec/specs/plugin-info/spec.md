# plugin-info Specification

## Purpose

Report the plugin identity, the SDK spec version, the providers, and the RPCs
the plugin serves, so FinFocus core routes only to implemented methods.

## Requirements

### Requirement: Plugin identity and spec version

`Name` SHALL return `azure-public`. `GetPluginInfo` SHALL report the SDK spec
version (`pluginsdk.SpecVersion`), both when called directly and when served
through the SDK server.

#### Scenario: Served info carries the SDK spec version

- **WHEN** `GetPluginInfo` is called over gRPC through `pluginsdk.NewServer`
- **THEN** `spec_version` equals `pluginsdk.SpecVersion`

Tested by: TestCalculatorName, TestGetPluginInfoReturnsSpecVersion, TestGetPluginInfoServedSpecVersion

### Requirement: Capabilities list only served RPCs

When `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` is off (the default),
`GetPluginInfo` SHALL list exactly the capabilities `PROJECTED_COSTS`,
`ACTUAL_COSTS`, `PRICING_SPEC`, `ESTIMATE_COST`, `DRY_RUN`,
`RESOLVE_RESOURCE_TYPES`, `RECOMMENDATIONS`, and `COST_PARSE`, and SHALL set
metadata `type=public-pricing-fallback`, `parse_formats=bicep,arm`,
`parse_input_modes=content,path`, and `parse_max_input_bytes=1048576`.
When `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` is `advisory` or `mandatory`,
`GetPluginInfo` SHALL append `PLUGIN_CAPABILITY_POLICY_SOURCE` without mutating
`PluginCapabilities()` or the manifests, preserving the same `parse_*` metadata
keys, and `GetPluginInfoResponse.settings` SHALL remain empty in both modes. The
legacy SDK metadata SHALL include `supports_dry_run=true`,
`supports_recommendations=true`, and `supports_cost_parse=true`, and SHALL NOT
advertise batch cost.

#### Scenario: Unserved RPCs are not advertised

- **WHEN** `GetPluginInfo` is called over gRPC with support policy off
- **THEN** the capabilities are those eight values in that order
- **AND** metadata includes `supports_dry_run=true`, `supports_recommendations=true`, `parse_formats=bicep,arm`, `parse_input_modes=content,path`, and `parse_max_input_bytes=1048576`
- **AND** metadata has no `supports_batch_cost`, `max_batch_size`, or `supports_policy_source` key

#### Scenario: Policy source capability is advertised only when enabled

- **WHEN** `GetPluginInfo` is called over gRPC with support policy on
- **THEN** `PLUGIN_CAPABILITY_POLICY_SOURCE` is appended to those eight capabilities
- **AND** `parse_formats`, `parse_input_modes`, and `parse_max_input_bytes` remain set, `settings` remains empty, and `PluginCapabilities()` stays unchanged

Tested by: TestGetPluginInfo_Direct_ListsImplementedCapabilities, TestGetPluginInfo_OverGRPC_SendsExplicitCapabilitiesAndType, TestSupportPolicy_ServedOverGRPC_RespectsToggleAndPreservesCostRPCs

### Requirement: Providers advertise azure

`GetPluginInfo` SHALL advertise the single provider `azure`. Descriptors with
provider `azure-native` are still priced; that is a resource-mapping rule, not
an advertised provider.

#### Scenario: Provider list

- **WHEN** `GetPluginInfo` is called over gRPC
- **THEN** `providers` is exactly `["azure"]`

Tested by: TestGetPluginInfo_OverGRPC_AdvertisesOnlyAzure, TestGetPluginInfoReturnsProviders

### Requirement: Serve configuration matches GetPluginInfo

The process SHALL pass the same plugin info to `pluginsdk.ServeConfig` that
`GetPluginInfo` returns in both policy-off and policy-on modes: name, version,
capabilities, metadata, and providers agree.

#### Scenario: One source of plugin info

- **WHEN** the serve configuration is built for a calculator or for a policy-wrapped calculator
- **THEN** its name, version, capabilities, metadata, and providers equal the `GetPluginInfo` response

Tested by: TestServeConfig_PluginInfo_MatchesGetPluginInfo, TestServeConfig_SupportPolicyEnabled_PluginInfoMatchesGetPluginInfo

### Requirement: Unserved RPCs report Unimplemented

Served through the SDK server, `GetBudgets` and `DismissRecommendation` SHALL
return gRPC `Unimplemented`, not `Internal`, because the plugin does not serve
budgets or recommendation dismissals.

#### Scenario: Budgets are not supported

- **WHEN** `GetBudgets` is called over gRPC
- **THEN** the status code is `Unimplemented`

#### Scenario: Dismiss is not supported

- **WHEN** `DismissRecommendation` is called over gRPC with a recommendation id
- **THEN** the status code is `Unimplemented`

Tested by: TestUnservedRPCs_OverGRPC_ReturnUnimplemented
