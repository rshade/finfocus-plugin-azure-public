# Spec Delta

## ADDED Requirements

### Requirement: Terraform one-item blocks read as objects

Terraform sends a nested block as a list. For the blocks `sku`, `autoscaleConfiguration`,
`highAvailability`, `storage`, and `model`, every RPC that reads a descriptor, and `EstimateCost`,
SHALL read `<block>.0.<field>` as `<block>.<field>`. When the same source (tags or attributes) also
holds `<block>.<field>`, that value SHALL win. An attribute in either shape SHALL win over a tag in
either shape. A block with an entry `1`, and any other list, SHALL NOT be read this way. The request
descriptor SHALL NOT be modified.

#### Scenario: Application Gateway capacity from Terraform

- **WHEN** a `Standard_v2` Application Gateway in `westeurope` has `sku` as a list of one object with
  `capacity` 2
- **THEN** `cost_per_month` is 306.60, the same as for the Pulumi object

#### Scenario: High availability and storage from Terraform

- **WHEN** a MySQL Flexible Server has `storage` with `sizeGb` 128 and `highAvailability` with mode
  `ZoneRedundant`, each as a list of one object
- **THEN** storage is priced and `high_availability` is in the breakdown

#### Scenario: Stale tag

- **WHEN** tag `sku.capacity` is `9` and attribute `sku` is a list of one object with `capacity` 2
- **THEN** the merged tag `sku.capacity` is `2`

Tested by: TestWithAttributeTags_SingleBlock_ReadAsObject, TestGetProjectedCost_SingleBlockShapes_MatchObject, TestEstimateCost_SingleBlock_MatchesProjected, TestEstimateCost_SingleBlockUnknownValue_IsRefused, TestGetProjectedCost_RealTerraformPlan_MatchesRetailPrices, TestGetProjectedCost_TerraformState_MatchesRetailPrices
