## MODIFIED Requirements

### Requirement: Confidence and default window

The result `source` SHALL be `azure-retail-prices[confidence:HIGH]` when both start and end are
set, `azure-retail-prices[confidence:MEDIUM]` when only start is set, and
`azure-retail-prices[confidence:LOW]` when neither is set. With no window the cost SHALL assume
730 hours (`pluginsdk.HoursPerMonth`). For a zero-cost resource type, `source` SHALL be
`azure-retail-prices[confidence:HIGH]` regardless of whether start or end is set, with cost 0 and
no FOCUS record.

#### Scenario: No window

- **WHEN** `GetActualCost` is called with no start and no end and the hourly price is 0.02
- **THEN** the source is `azure-retail-prices[confidence:LOW]`
- **AND** the cost is `0.02 * 730`

#### Scenario: Start only

- **WHEN** only `start` is set
- **THEN** the source is `azure-retail-prices[confidence:MEDIUM]`

Tested by: TestGetActualCostScalesByRuntimeAndConfidence, TestGetActualCostConfidenceLevels, TestZeroCostGetActualCost_WindowsAndFocus_LogsNoWarningAndHandlesZeroHours
