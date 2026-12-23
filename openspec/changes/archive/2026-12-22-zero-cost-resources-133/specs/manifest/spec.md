## MODIFIED Requirements

### Requirement: Billing modes are exactly the modes specRate returns

`specBillingModes()` SHALL be sorted and SHALL list every mode a `specRate` branch returns
(`per_data_transfer_gb`, `per_gb_month`, `per_hour`, `per_month`, `per_ru`, `per_second`,
`per_vcpu_hour`), and SHALL NOT list the `not_implemented` fallback or `zero_cost` (which
`registry.IsValidManifestBillingMode` in `finfocus-spec` v0.8.8 rejects during manifest
validation).

#### Scenario: Unrecognised unit

- **WHEN** `specRate` is given a meter with unit `1M` and no spec unit
- **THEN** it returns `not_implemented`, which `specBillingModes()` does not list

Tested by: TestSpecRate_EveryBranch_ReturnsListedBillingMode
