## MODIFIED Requirements

### Requirement: Capabilities list only served RPCs

When `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` is off (the default),
`GetPluginInfo` SHALL list exactly the capabilities `PROJECTED_COSTS`,
`ACTUAL_COSTS`, `PRICING_SPEC`, `ESTIMATE_COST`, `DRY_RUN`,
`RESOLVE_RESOURCE_TYPES`, and `RECOMMENDATIONS`, and SHALL set metadata
`type=public-pricing-fallback`.
When `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` is `advisory` or `mandatory`,
`GetPluginInfo` SHALL append `PLUGIN_CAPABILITY_POLICY_SOURCE` without mutating
`PluginCapabilities()` or the manifests, and `GetPluginInfoResponse.settings`
SHALL remain empty in both modes. The legacy SDK metadata SHALL include
`supports_dry_run=true` and `supports_recommendations=true`, and SHALL NOT
advertise batch cost.

#### Scenario: Unserved RPCs are not advertised

- **WHEN** `GetPluginInfo` is called over gRPC with support policy off
- **THEN** the capabilities are those seven values in that order
- **AND** metadata includes `supports_dry_run=true` and `supports_recommendations=true`
- **AND** metadata has no `supports_batch_cost`, `max_batch_size`, or `supports_policy_source` key

#### Scenario: Policy source capability is advertised only when enabled

- **WHEN** `GetPluginInfo` is called over gRPC with support policy on
- **THEN** `PLUGIN_CAPABILITY_POLICY_SOURCE` is appended to those seven capabilities
- **AND** `settings` remains empty and `PluginCapabilities()` stays unchanged

Tested by: TestGetPluginInfo_Direct_ListsImplementedCapabilities, TestGetPluginInfo_OverGRPC_SendsExplicitCapabilitiesAndType, TestSupportPolicy_ServedOverGRPC_RespectsToggleAndPreservesCostRPCs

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
