# redis-registry-pricing Specification

## Purpose

Price Azure Cache for Redis (`cache/Redis`), Azure Managed Redis (`cache/ManagedRedis`), and Azure
Container Registry (`containerregistry/Registry`) from the public Azure Retail Prices API in the
resource's region without Global fallback, rejecting decoy rows, Enterprise Redis tiers, and
unpriced child resources.

## Requirements

### Requirement: Exact type recognition and near-miss refusal

The plugin SHALL recognize `cache/Redis`, `azure:redis/cache:Cache`, `azure-native:cache:Redis`,
and `azure-native:redis:Redis` as Azure Cache for Redis; `cache/ManagedRedis`,
`azure:managedredis/managedRedis:ManagedRedis`, `azure-native:cache:RedisEnterprise`, and
`azure-native:redisenterprise:RedisEnterprise` as Azure Managed Redis; and
`containerregistry/Registry`, `azure:containerservice/registry:Registry`, and
`azure-native:containerregistry:Registry` as Azure Container Registry by case-insensitive exact
match only. Near-miss tokens `azure:redis/enterpriseCluster:EnterpriseCluster`,
`azure:redis/enterpriseDatabase:EnterpriseDatabase`, `azure:redis/firewallRule:FirewallRule`,
`azure:redis/linkedServer:LinkedServer`, `azure-native:cache:Database`,
`azure-native:cache:FirewallRule`, `azure:managedredis/geoReplication:GeoReplication`,
`azure:containerservice/registryTask:RegistryTask`, and
`azure-native:containerregistry:Replication` SHALL stay `Unimplemented`.

#### Scenario: Exact tokens accepted case-insensitively

- **WHEN** `AZURE-NATIVE:REDIS:REDIS`, `AZURE-NATIVE:REDISENTERPRISE:REDISENTERPRISE`, or
  `AZURE:CONTAINERSERVICE/REGISTRY:REGISTRY` is priced with valid inputs
- **THEN** all six RPCs recognize and price the resource

#### Scenario: Near-miss tokens stay Unimplemented

- **WHEN** any near-miss Redis or Container Registry token is sent to any RPC
- **THEN** cost and spec RPCs return `Unimplemented`, and `Supports` and `DryRun` report the type
  unsupported without calling Azure

Tested by: TestRedisCache_InputShapes_AllFormsAccepted, TestManagedRedis_InputShapes_AllTokensAndAttributes, TestContainerRegistry_InputShapes_AllTokensAndFOCUS, TestRedisAndRegistry_NearMissTokens_StayUnimplemented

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

### Requirement: Azure Managed Redis pricing and high availability

Azure Managed Redis SHALL accept classic `skuName` or native `sku.name` in the form
`Balanced_B*`, `MemoryOptimized_M*`, `ComputeOptimized_X*`, or `FlashOptimized_A*` and SHALL ignore
native `sku.capacity`. The size letter SHALL agree with the tier (else `InvalidArgument`), and
`Enterprise_E*` and `EnterpriseFlash_F*` names SHALL return `InvalidArgument` stating that
Enterprise tiers are not priced (including on native `RedisEnterprise`).

The plugin SHALL query service `Redis Cache` in the resource's region only and SHALL select the
exact open `Consumption` `1 Hour` row `{size} Cache Instance` on product
`Azure Managed Redis - Balanced|Memory Optimized|Compute Optimized|Flash Optimized`. A size not
sold on the page SHALL fail with `NotFound` naming the size and region. Classic
`highAvailabilityEnabled` (bool, default `true`) and native `highAvailability` (`Enabled` or
`Disabled`, default `Enabled`) SHALL price 2 nodes (`compute` and `high_availability`) when enabled
and 1 node (`compute`) when disabled; any other value or disagreement SHALL return
`InvalidArgument`. `billing_detail` SHALL name the node count and state when the default of two
nodes was priced.

#### Scenario: Default high availability bills two nodes

- **WHEN** `cache/ManagedRedis` `Balanced_B10` has no HA attribute set
- **THEN** `compute` and `high_availability` each equal `nodePrice * 730`, `billing_detail` notes
  2 nodes and the default, and `GetPricingSpec` `per_hour` rate times `730` equals the monthly cost

#### Scenario: Enterprise tiers refused without HTTP

- **WHEN** `Enterprise_E10` or `EnterpriseFlash_F300` is passed on classic or native tokens
- **THEN** all six RPCs reject it as `InvalidArgument` stating Enterprise tiers are not priced

Tested by: TestGetProjectedCost_ManagedRedis_AllFamiliesAndHA, TestManagedRedis_InputShapes_AllTokensAndAttributes, TestManagedRedis_AllRPCs_RefuseEnterpriseMismatchAndBadHA, TestManagedRedis_UnsoldSizeAndNoGlobalFallback_ReturnsNotFoundNamingSizeAndRegion, TestManagedRedis_Errors_AmbiguityNonASCIIAndFocus

### Requirement: Azure Container Registry pricing, included storage, and billing detail

Azure Container Registry SHALL accept `Basic`, `Standard`, or `Premium` (any case) from classic
`sku` or native `sku.name`, SHALL query service and product `Container Registry` in the resource's
region only, and SHALL select exact open `Consumption` `1/Day` meter `{Tier} Registry Unit` (never
`- Free`, Connected registry, Replication, or Task rows). Monthly registry cost SHALL equal
`dailyRate * estimation.DaysPerMonth` (`730/24` unrounded).

Optional `size_gb` (or `sizeGb`) SHALL accept non-negative finite numbers (negative, NaN, infinite,
or non-numeric values return `InvalidArgument`). Each tier SHALL include storage (`Basic` 10 GB,
`Standard` 100 GB, `Premium` 500 GB); only GB above the included amount SHALL bill meter
`Data Stored` (`1 GB/Month`, same tier SKU and currency) as component `storage`. When `size_gb` is
omitted, the `storage` component SHALL be omitted and `billing_detail` SHALL say so. When
`georeplications` has content (ignoring empty string or `"[]"`), `billing_detail` SHALL note that
replicated regions are not included, and it SHALL always state that build tasks and data transfer
are not included.

#### Scenario: Storage boundary on each tier

- **WHEN** `Basic` has `size_gb=10`, no storage overage is billed
- **AND** when `Basic` has `size_gb=10.5`, `0.5 GB` is billed on `Data Stored`

#### Scenario: Empty `georeplications` block does not emit replication note

- **WHEN** `georeplications` is absent, `""`, or `"[]"`
- **THEN** `billing_detail` omits the replicated regions note while still noting build tasks and
  data transfer exclusions

Tested by: TestGetProjectedCost_ContainerRegistry_TiersStorageBoundariesAndExactDaysPerMonth, TestContainerRegistry_GeoreplicationsNote_ChecksContentNotKeyExistence, TestContainerRegistry_InputShapes_AllTokensAndFOCUS, TestContainerRegistry_AllRPCs_RefuseInvalidInputsWithoutHTTP, TestContainerRegistry_Errors_NoGlobalFallbackAmbiguityCurrencyNotFound, TestContainerRegistry_DecoysOnlyPage_ReturnsNotFound

### Requirement: Cross-RPC agreement, EstimateCost unknowns, PricingSpec, and FOCUS

`GetProjectedCost`, `GetActualCost`, `EstimateCost`, `GetPricingSpec`, `Supports`, and `DryRun`
SHALL agree on every accepted and refused input across all three types, including `EstimateCost`
numeric and boolean attributes. `EstimateCost` SHALL refuse Pulumi unknowns in priced region, tier,
size, capacity, shard, replica, high availability, or `size_gb` inputs by field name while ignoring
unknowns in unpriced fields (and `sku.capacity` on Managed Redis). `GetPricingSpec` SHALL return
`per_hour` / `hour` at the running rate for both Redis types (`rate * 730 == projected monthly
cost`) and `per_day` / `day` (winning over storage) with `size_gb` in `metric_hints` for Container
Registry. FOCUS records SHALL classify both Redis types as `Azure Cache for Redis` / Database /
`Caching` and Container Registry as `Azure Container Registry` / Compute / `Containers`, using
`Units/Day` with quantity `hours / 24` for single-meter registries and window `Hours` when storage
overage is billed.

#### Scenario: Unknown priced input refused in EstimateCost

- **WHEN** `EstimateCost` receives a Pulumi unknown in `shardCount`, `highAvailability`, or
  `size_gb`
- **THEN** it returns `InvalidArgument` naming that field without calling Azure

#### Scenario: Single-meter registry FOCUS record uses Units/Day

- **WHEN** `GetActualCost` runs for `containerregistry/Registry` without storage overage
- **THEN** the FOCUS record has `PricingUnit` `Units/Day`, `PricingQuantity` equal to `hours / 24`,
  and `ListUnitPrice` equal to the daily meter price

Tested by: TestEstimateCost_RedisCache_UnknownInputsRefusedByName, TestEstimateCost_ManagedRedis_UnknownInputsRefusedByName, TestEstimateCost_ContainerRegistry_UnknownInputsRefusedByName, TestRedisCache_GetActualCost_FocusAndTagOnlyPath, TestManagedRedis_Errors_AmbiguityNonASCIIAndFocus, TestContainerRegistry_InputShapes_AllTokensAndFOCUS, TestGetPricingSpecEverySupportedType
