## MODIFIED Requirements

### Requirement: Billing modes are exactly the modes specRate returns

`specBillingModes()` SHALL include `per_day` alongside `per_data_transfer_gb`, `per_gb_month`,
`per_hour`, `per_month`, `per_ru`, `per_second`, and `per_vcpu_hour`.

#### Scenario: Daily unit maps to per_day

- **WHEN** `specRate` is given a meter with unit `1/Day`
- **THEN** it returns `per_day`, which `specBillingModes()` lists

Tested by: TestSpecRate_EveryBranch_ReturnsListedBillingMode
