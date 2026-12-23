## MODIFIED Requirements

### Requirement: Capabilities list only served RPCs

When `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` is off (the default),
`GetPluginInfo` SHALL list exactly the capabilities `PROJECTED_COSTS`,
`ACTUAL_COSTS`, `PRICING_SPEC`, `ESTIMATE_COST`, `DRY_RUN`, and
`RESOLVE_RESOURCE_TYPES`, and SHALL set metadata `type=public-pricing-fallback`.
When `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` is `advisory` or `mandatory`,
`GetPluginInfo` SHALL append `PLUGIN_CAPABILITY_POLICY_SOURCE` without mutating
`PluginCapabilities()` or the manifests, and `GetPluginInfoResponse.settings`
SHALL remain empty in both modes. The legacy SDK metadata SHALL include
`supports_dry_run=true` and SHALL NOT advertise batch cost or recommendations.

#### Scenario: Unserved RPCs are not advertised

- **WHEN** `GetPluginInfo` is called over gRPC with support policy off
- **THEN** the capabilities are those six values in that order
- **AND** metadata has no `supports_batch_cost`, `max_batch_size`, `supports_recommendations`, or `supports_policy_source` key

#### Scenario: Policy source capability is advertised only when enabled

- **WHEN** `GetPluginInfo` is called over gRPC with support policy on
- **THEN** `PLUGIN_CAPABILITY_POLICY_SOURCE` is appended to those six capabilities
- **AND** `settings` remains empty and `PluginCapabilities()` stays unchanged

Tested by: TestGetPluginInfo_Direct_ListsImplementedCapabilities, TestGetPluginInfo_OverGRPC_SendsExplicitCapabilitiesAndType, TestSupportPolicy_ServedOverGRPC_RespectsToggleAndPreservesCostRPCs

### Requirement: Serve configuration matches GetPluginInfo

The process SHALL pass the same plugin info to `pluginsdk.ServeConfig` that
`GetPluginInfo` returns in both policy-off and policy-on modes: name, version,
capabilities, and providers agree.

#### Scenario: One source of plugin info

- **WHEN** the serve configuration is built for a calculator or for a policy-wrapped calculator
- **THEN** its name, version, capabilities, and providers equal the `GetPluginInfo` response

Tested by: TestServeConfig_PluginInfo_MatchesGetPluginInfo, TestServeConfig_SupportPolicyEnabled_PluginInfoMatchesGetPluginInfo
