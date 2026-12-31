## MODIFIED Requirements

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

### Requirement: Serve configuration matches GetPluginInfo

The process SHALL pass the same plugin info to `pluginsdk.ServeConfig` that
`GetPluginInfo` returns in both policy-off and policy-on modes: name, version,
capabilities, metadata, and providers agree.

#### Scenario: One source of plugin info

- **WHEN** the serve configuration is built for a calculator or for a policy-wrapped calculator
- **THEN** its name, version, capabilities, metadata, and providers equal the `GetPluginInfo` response

Tested by: TestServeConfig_PluginInfo_MatchesGetPluginInfo, TestServeConfig_SupportPolicyEnabled_PluginInfoMatchesGetPluginInfo
