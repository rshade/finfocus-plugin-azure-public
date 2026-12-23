## MODIFIED Requirements

### Requirement: Pricing unit and quantity come from the billed meter

`1/Hour` SHALL map to `Units/Hour` with quantity `window hours * units` and unit price equal to
the meter price ONLY for provisioned Azure AI model deployments (`provisioned_units`); Cosmos DB
and Application Gateway `1/Hour` records SHALL keep window `Hours` with unit prices unset.

#### Scenario: Provisioned AI deployment uses Units/Hour while Cosmos DB stays Hours

- **WHEN** FOCUS records are built for `cognitiveservices/Deployment` and `cosmosdb/Account`
- **THEN** `cognitiveservices/Deployment` uses `Units/Hour` with quantity `hours * units`
- **AND** `cosmosdb/Account` stays `Hours` with unit price 0

Tested by: TestFocusPricingBasis_Quotes_ReturnMeterOrWindowBasis, TestAIDeployment_InputShapes_AllTokensTagsAndAttributes, TestGetActualCost_CosmosDB1PerHourFOCUS_UnchangedByAIDeployment

### Requirement: Service name and category follow the Microsoft mapping

`cognitiveservices/Deployment` SHALL map to `Azure AI Services` /
`FOCUS_SERVICE_CATEGORY_MACHINE_LEARNING` / `AI Platforms`.

#### Scenario: Provisioned AI deployment service class

- **WHEN** a FOCUS record is built for `cognitiveservices/Deployment`
- **THEN** it classifies under `Azure AI Services` (`FOCUS_SERVICE_CATEGORY_MACHINE_LEARNING` /
  `AI Platforms`)

Tested by: TestFocusServiceClass_EverySupportedType_MatchesMicrosoftMapping, TestFocusServiceCategory, TestBuildFocusRecord_EverySupportedType_PassesAggregateValidation
