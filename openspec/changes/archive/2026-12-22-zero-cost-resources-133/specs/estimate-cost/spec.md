## MODIFIED Requirements

### Requirement: Every mapped type is served

`EstimateCost` SHALL serve every type in `SupportedResourceTypes` over gRPC: none SHALL return
`Unimplemented`. A type that is not a VM or managed disk SHALL use the projected-cost quote, so an
`azure-native:web:WebApp` with attribute `kind=FunctionApp` SHALL be priced as a Consumption
Function App from `executions` and `gb_seconds` after the free grant, and a zero-cost type SHALL
return `cost_monthly` 0 without requiring attributes, calling Azure, or filling license or
lifecycle fields.

#### Scenario: Native Function App

- **WHEN** `EstimateCost` receives `azure-native:web:WebApp` with `kind=FunctionApp`,
  `executions`, and `gb_seconds`
- **THEN** `cost_monthly` is the billable executions divided by 10 times the execution price plus
  the billable GB-seconds times the execution-time price

Tested by: TestEstimateCostEveryMappedTypeOverGRPC, TestEstimateCostNativeFunctionWebApp, TestZeroCostRPCs_AllTokens_ReturnZeroWithoutHTTP
