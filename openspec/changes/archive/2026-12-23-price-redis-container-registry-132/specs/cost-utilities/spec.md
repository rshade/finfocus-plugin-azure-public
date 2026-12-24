## ADDED Requirements

### Requirement: Unrounded days per month constant

`DaysPerMonth` SHALL equal `HoursPerMonth / 24.0` (`730 / 24`) without rounding.

#### Scenario: Exact ratio preserved

- **WHEN** `DaysPerMonth` is multiplied by `24.0`
- **THEN** the product equals `HoursPerMonth` (`730`)

Tested by: TestDaysPerMonth_UnroundedExactRatio
