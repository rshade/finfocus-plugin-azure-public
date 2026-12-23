## MODIFIED Requirements

### Requirement: Capabilities list only served RPCs

`GetPluginInfo` SHALL list exactly the capabilities `PROJECTED_COSTS`,
`ACTUAL_COSTS`, `PRICING_SPEC`, `ESTIMATE_COST`, `DRY_RUN`, and
`RESOLVE_RESOURCE_TYPES`, and SHALL set metadata `type=public-pricing-fallback`.
The legacy SDK metadata SHALL include `supports_dry_run=true` and SHALL NOT
advertise batch cost or recommendations.

#### Scenario: Unserved RPCs are not advertised

- **WHEN** `GetPluginInfo` is called over gRPC
- **THEN** the capabilities are those six values in that order
- **AND** metadata has no `supports_batch_cost`, `max_batch_size`, or `supports_recommendations` key

Tested by: TestGetPluginInfo_Direct_ListsImplementedCapabilities, TestGetPluginInfo_OverGRPC_SendsExplicitCapabilitiesAndType
