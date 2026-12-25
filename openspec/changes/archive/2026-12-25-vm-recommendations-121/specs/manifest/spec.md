## MODIFIED Requirements

### Requirement: Capabilities and methods match what is served

The manifest capabilities SHALL be `PluginInfo().Capabilities` under their manifest names,
followed by `caching`. The service definition SHALL be `CostSourceService` in package
`finfocus.v1` and SHALL list exactly the methods `Calculator` serves: `Name`, `Supports`,
`GetProjectedCost`, `GetActualCost`, `GetPricingSpec`, `EstimateCost`, `GetPluginInfo`,
`DryRun`, `ResolveResourceTypes`, and `GetRecommendations`. A method from
`registry.AllServiceMethods()` SHALL be listed if and only if it does not return the generated
stub error `method <name> not implemented`.

#### Scenario: Stubbed RPC is not listed

- **WHEN** an RPC in `registry.AllServiceMethods()` returns the generated stub error
- **THEN** it is absent from the manifest methods

Tested by: TestExpectedManifest_CommittedFiles_MatchExpected, TestExpectedManifest_Methods_MatchServedRPCs
