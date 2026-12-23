## MODIFIED Requirements

### Requirement: Pricing unit and quantity come from the billed meter

`1/Day` SHALL map to `Units/Day` with quantity equal to window hours divided by 24 when a quote is
billed by one positive daily meter.

#### Scenario: Daily Container Registry meter

- **WHEN** a single-meter Container Registry quote is evaluated over 24 hours
- **THEN** `PricingUnit` is `Units/Day`, `PricingQuantity` is 1, and `ListUnitPrice` is the daily
  meter price

Tested by: TestFocusPricingBasis_Quotes_ReturnMeterOrWindowBasis, TestContainerRegistry_InputShapes_AllTokensAndFOCUS

### Requirement: Service name and category follow the Microsoft mapping

Both Redis types SHALL map to `Azure Cache for Redis` / Database / `Caching`, and Container
Registry SHALL map to `Azure Container Registry` / Compute / `Containers`.

#### Scenario: Redis and Container Registry service classes

- **WHEN** FOCUS records are built for `cache/Redis`, `cache/ManagedRedis`, and
  `containerregistry/Registry`
- **THEN** they classify under `Azure Cache for Redis` (Database / `Caching`) and
  `Azure Container Registry` (Compute / `Containers`)

Tested by: TestFocusServiceClass_EverySupportedType_MatchesMicrosoftMapping, TestFocusServiceCategory, TestBuildFocusRecord_EverySupportedType_PassesAggregateValidation
