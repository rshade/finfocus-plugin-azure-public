## ADDED Requirements

### Requirement: Price row in force

`PriceItem.InForce(now)` SHALL be true when `effectiveStartDate` is not after `now` and
`effectiveEndDate` is empty or after `now`. Azure publishes future `effectiveEndDate`
values on prices that still apply, so an end date alone does not close a row. An end date that cannot be read SHALL count as
ended, and an empty or unreadable start date SHALL count as started. The exact meter selector, the
AKS control plane, and Flexible Server compute SHALL select only rows in force when the quote runs.

#### Scenario: Scheduled price change

- **WHEN** a page holds an ended row, a row that ends in the future, and a row that starts in the
  future for one meter
- **THEN** the quote uses the row that ends in the future

#### Scenario: No row in force

- **WHEN** every row of the meter has ended or has not started
- **THEN** the quote returns an error and no price

Tested by: TestPriceItem_InForce_FollowsDates, TestGetProjectedCost_ScheduledPriceChange_UsesRowInForce
