# Spec Delta

## MODIFIED Requirements

### Requirement: Azure Cache for Redis pricing, shards, and replicas

Azure Cache for Redis SHALL accept classic `skuName` (`Basic`, `Standard`, `Premium`), optional
`family` (`C`, `P`), and `capacity` (`0` to `6` for `C`, `1` to `5` for `P`); native `sku.name`,
`sku.family`, and `sku.capacity`; and descriptor `Sku` or `sku` tag as bare tier or full size
(`Standard_C1`, `Standard C1`, `P1`). Capacity `0` SHALL be valid (`C0`) and never treated as
missing. Bare `C1` SHALL return `InvalidArgument` explaining ambiguity between Basic and Standard.
Missing tier SHALL report missing `sku`; missing capacity SHALL report missing `sku.capacity`.
`family`, when given, SHALL agree with the tier.

The plugin SHALL query service `Redis Cache` in the resource's region only (no Global fallback) and
SHALL select exact open `Consumption` `1 Hour` rows on `Azure Redis Cache Basic|Standard|Premium`
with meter `{size} Cache` (never pricing a Standard or Premium cache from `{size} Cache Instance`).
Premium `shardCount` (`0` or missing means `1`, max `30`) SHALL multiply the pair cost;
`replicasPerPrimary` or `replicasPerMaster` (`0`, missing, or `1` means the pair, max `3`,
disagreeing values are `InvalidArgument`; `0` is what Terraform state holds when unset) above `1`
SHALL add `(N-1)` times `{size} Cache Instance` per shard as component `additional_replicas`, sharing the pair meter currency. `shardCount > 0` or
`replicas > 1` on Basic or Standard SHALL return `InvalidArgument`. `billing_detail` SHALL name
tier, size, shards, nodes per shard, and when default shards or replicas were priced.

#### Scenario: Premium P1 with shards and additional replicas

- **WHEN** `cache/Redis` `P1` has `shardCount=3` and `replicasPerMaster=3`
- **THEN** `compute` is `3 * pair * 730`, `additional_replicas` is `6 * instance * 730`, and
  `GetPricingSpec` returns `per_hour` whose rate times `730` equals the projected monthly cost

#### Scenario: Unset replicas in Terraform state

- **WHEN** `cache/Redis` `P1` has `replicasPerPrimary=0` and `replicasPerMaster=0`
- **THEN** the pair alone is priced, with no `additional_replicas`

#### Scenario: Instance row alone never prices Standard or Premium

- **WHEN** the retail page contains only `{size} Cache Instance` rows and no `{size} Cache` row
- **THEN** `Standard_C1` and `Premium_P1` fail with `NotFound` naming the size and region

Tested by: TestGetProjectedCost_RedisCache_AllTiersAndExactMeterSelection, TestMapDescriptorToQuery_RedisAndRegistry_FiltersByProduct, TestRedisCache_SnakeCaseShardCount_ReadLikeShardCount, TestGetProjectedCost_RedisCache_InstanceRowAloneIsNotFoundForStandardAndPremium, TestGetProjectedCost_RedisCache_ShardsAndReplicas, TestRedisCache_InputShapes_AllFormsAccepted, TestRedisCache_AllRPCs_RefuseInvalidInputsWithoutHTTP, TestRedisCache_DryRun_NamesMissingSkuAndCapacity, TestRedisCache_Errors_NoGlobalFallbackAmbiguityCurrencyNotFound
