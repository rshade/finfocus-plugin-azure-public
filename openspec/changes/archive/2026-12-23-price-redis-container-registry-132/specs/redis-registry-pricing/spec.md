## ADDED Requirements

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

Azure Cache for Redis SHALL accept classic `skuName`, optional `family`, and `capacity` (0–6 for
`C`, 1–5 for `P`); native `sku.name`, `sku.family`, and `sku.capacity`; and full sizes
(`Standard_C1`, `Standard C1`, `P1`). Capacity `0` SHALL be valid (`C0`), bare `C*` SHALL return
`InvalidArgument`, missing tier SHALL report `sku`, and missing capacity SHALL report
`sku.capacity`. Queries SHALL run in the resource's region only, selecting exact `{size} Cache`
and adding `(N-1) * {size} Cache Instance` per shard for Premium replicas above 1.

#### Scenario: Premium P1 with shards and additional replicas

- **WHEN** `cache/Redis` `P1` has `shardCount=3` and `replicasPerMaster=3`
- **THEN** `compute` is `3 * pair * 730`, `additional_replicas` is `6 * instance * 730`, and
  `GetPricingSpec` `per_hour` rate times `730` equals the projected monthly cost

Tested by: TestGetProjectedCost_RedisCache_AllTiersAndExactMeterSelection, TestMapDescriptorToQuery_RedisAndRegistry_FiltersByProduct, TestRedisCache_SnakeCaseShardCount_ReadLikeShardCount, TestGetProjectedCost_RedisCache_InstanceRowAloneIsNotFoundForStandardAndPremium, TestGetProjectedCost_RedisCache_ShardsAndReplicas, TestRedisCache_InputShapes_AllFormsAccepted, TestRedisCache_AllRPCs_RefuseInvalidInputsWithoutHTTP, TestRedisCache_DryRun_NamesMissingSkuAndCapacity, TestRedisCache_Errors_NoGlobalFallbackAmbiguityCurrencyNotFound

### Requirement: Azure Managed Redis pricing and high availability

Azure Managed Redis SHALL accept `Balanced_B*`, `MemoryOptimized_M*`, `ComputeOptimized_X*`, and
`FlashOptimized_A*`, ignore native `sku.capacity`, refuse `Enterprise_E*` and
`EnterpriseFlash_F*` as `InvalidArgument`, require size letter agreement with tier, and return
`NotFound` naming size and region when a size is absent from the regional price page. High
availability SHALL default to 2 nodes (`compute` and `high_availability`) and accept classic
`highAvailabilityEnabled` or native `highAvailability`.

#### Scenario: Default high availability bills two nodes

- **WHEN** `cache/ManagedRedis` `Balanced_B10` has no HA attribute set
- **THEN** `compute` and `high_availability` each equal `nodePrice * 730`, and `GetPricingSpec`
  `per_hour` rate times `730` equals the projected monthly cost

Tested by: TestGetProjectedCost_ManagedRedis_AllFamiliesAndHA, TestManagedRedis_InputShapes_AllTokensAndAttributes, TestManagedRedis_AllRPCs_RefuseEnterpriseMismatchAndBadHA, TestManagedRedis_UnsoldSizeAndNoGlobalFallback_ReturnsNotFoundNamingSizeAndRegion, TestManagedRedis_Errors_AmbiguityNonASCIIAndFocus

### Requirement: Azure Container Registry pricing, included storage, and billing detail

Azure Container Registry SHALL accept `Basic`, `Standard`, or `Premium` (any case), query the
resource's region only for `{Tier} Registry Unit` (`1/Day`), scale by unrounded
`estimation.DaysPerMonth`, and charge optional `size_gb` / `sizeGb` above included storage
(`Basic` 10 GB, `Standard` 100 GB, `Premium` 500 GB) on `Data Stored` (`1 GB/Month`).

#### Scenario: Storage boundary on each tier

- **WHEN** `Basic` has `size_gb=10`, no storage overage is billed
- **AND** when `Basic` has `size_gb=10.5`, `0.5 GB` is billed on `Data Stored`

Tested by: TestGetProjectedCost_ContainerRegistry_TiersStorageBoundariesAndExactDaysPerMonth, TestContainerRegistry_GeoreplicationsNote_ChecksContentNotKeyExistence, TestContainerRegistry_InputShapes_AllTokensAndFOCUS, TestContainerRegistry_AllRPCs_RefuseInvalidInputsWithoutHTTP, TestContainerRegistry_Errors_NoGlobalFallbackAmbiguityCurrencyNotFound, TestContainerRegistry_DecoysOnlyPage_ReturnsNotFound

### Requirement: Cross-RPC agreement, EstimateCost unknowns, PricingSpec, and FOCUS

All six RPCs SHALL agree on accepted and refused inputs. `EstimateCost` SHALL refuse Pulumi
unknowns in priced fields by name. `GetPricingSpec` SHALL return `per_hour` at the running rate
for both Redis types and `per_day` / `day` with `size_gb` in `metric_hints` for Container Registry.
FOCUS records SHALL map both Redis types to `Azure Cache for Redis` / Database / `Caching` and
Container Registry to `Azure Container Registry` / Compute / `Containers`, using `Units/Day` with
quantity `hours / 24` for single-meter registries.

#### Scenario: Single-meter registry FOCUS record uses Units/Day

- **WHEN** `GetActualCost` runs for `containerregistry/Registry` without storage overage
- **THEN** the FOCUS record has `PricingUnit` `Units/Day`, `PricingQuantity` equal to `hours / 24`,
  and `ListUnitPrice` equal to the daily meter price

Tested by: TestEstimateCost_RedisCache_UnknownInputsRefusedByName, TestEstimateCost_ManagedRedis_UnknownInputsRefusedByName, TestEstimateCost_ContainerRegistry_UnknownInputsRefusedByName, TestRedisCache_GetActualCost_FocusAndTagOnlyPath, TestManagedRedis_Errors_AmbiguityNonASCIIAndFocus, TestContainerRegistry_InputShapes_AllTokensAndFOCUS, TestGetPricingSpecEverySupportedType
