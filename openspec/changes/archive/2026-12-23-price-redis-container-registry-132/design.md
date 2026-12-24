# Design: Azure Cache for Redis, Azure Managed Redis, and Azure Container Registry (#132)

## Context

Azure Cache for Redis and Azure Managed Redis publish hourly meters under Retail API service
`Redis Cache`, alongside Enterprise, Enterprise Flash, and Isolated products. Azure Container
Registry publishes daily registry unit meters (`1/Day`) and monthly overage storage meters
(`1 GB/Month`) under service and product `Container Registry`, alongside Free, Connected registry,
Replication, and Task meters.

## Decisions

### Azure Cache for Redis (`internal/pricing/rediscache.go`)

- Source: <https://azure.microsoft.com/en-us/pricing/details/cache/> ("Price (two-node)" for
  Standard; "Per Shard, Two Node" and "price per additional node" for Premium).
- Query the resource's region only (no Global fallback) with service `Redis Cache` and exact
  product `Azure Redis Cache Basic|Standard|Premium`.
- Select `{size} Cache` (`1 Hour`, open `Consumption`) via `selectExactMeter`, never pricing a
  Standard or Premium cache from `{size} Cache Instance`.
- Accept classic `skuName`, optional `family`, and `capacity` (0–6 for `C`, 1–5 for `P`); native
  `sku.name`, `sku.family`, and `sku.capacity`; and full sizes (`Standard_C1`, `Standard C1`, `P1`).
  Capacity `0` is valid (`C0`). Bare `C*` is `InvalidArgument` (ambiguous between Basic and
  Standard). Missing tier reports missing `sku`; missing capacity reports missing `sku.capacity`.
- Premium `shardCount` (0 or missing = 1, max 30) scales the pair rate. `replicasPerPrimary` or
  `replicasPerMaster` (missing or 1 = pair, max 3; 0 or disagreeing = `InvalidArgument`) above 1
  adds `(N-1)` times `{size} Cache Instance` per shard as component `additional_replicas`, sharing
  the pair currency. `shardCount > 0` or `replicas > 1` on Basic or Standard is `InvalidArgument`.
- `GetPricingSpec` reports `per_hour` / `hour` at the full running hourly rate (shards and extra
  replicas included) so `rate * 730` equals the projected monthly cost.

### Azure Managed Redis (`internal/pricing/managedredis.go`)

- Source: <https://azure.microsoft.com/en-us/pricing/details/cache/> (columns "One Node
  (Non-High Availability)" and "Two Node (High Availability)").
- Accept `Balanced_B*`, `MemoryOptimized_M*`, `ComputeOptimized_X*`, and `FlashOptimized_A*` from
  `skuName` or `sku.name`, ignoring native `sku.capacity`. Reject `Enterprise_E*` and
  `EnterpriseFlash_F*` as `InvalidArgument` stating Enterprise tiers are not priced. Require the
  size letter to match the tier; sizes absent from the regional price page fail with `NotFound`
  naming size and region.
- Select `{size} Cache Instance` (`1 Hour`, open `Consumption`) on the tier's product in the
  resource's region only.
- High availability defaults to enabled (2 nodes: `compute` and `high_availability`) and accepts
  classic `highAvailabilityEnabled` (bool) or native `highAvailability` (`Enabled` or `Disabled`).
  `GetPricingSpec` reports `per_hour` / `hour` at the running node rate (`2 * node` with HA,
  `1 * node` without HA).

### Azure Container Registry (`internal/pricing/containerregistry.go`)

- Source: <https://azure.microsoft.com/en-us/pricing/details/container-registry/>.
- Query service and product `Container Registry` in the resource's region only. Accept `Basic`,
  `Standard`, and `Premium` (any case) and select `{Tier} Registry Unit` (`1/Day`, open
  `Consumption`), never `- Free`, Connected registry, Replication, or Task rows.
- Monthly registry cost uses unrounded `estimation.DaysPerMonth` (`HoursPerMonth / 24.0`).
- Optional `size_gb` / `sizeGb` (non-negative finite) subtracts included tier storage (`Basic`
  10 GB, `Standard` 100 GB, `Premium` 500 GB) and bills positive overage on `Data Stored`
  (`1 GB/Month`, same tier SKU and currency) as component `storage`. When omitted, `storage` is
  omitted and noted in `billing_detail`.
- `georeplications` content is checked via `hasBlockTag` (ignoring empty `""` or `"[]"`);
  `billing_detail` notes replicated regions when set and always notes build tasks and data transfer
  are not included.
- `GetPricingSpec` returns `per_day` / `day` (winning over storage) with `size_gb` in
  `metric_hints`. `per_day` is added to `specBillingModes()` and the regenerated manifests; it is
  not a mode core multiplies (`coreComputesMode` stays unchanged).

### FOCUS and EstimateCost

- `focusPricingBasis` adds `1/Day` -> `Units/Day` with quantity `hours / 24` for single-meter
  registries; registries with storage overage use the window `Hours` basis.
- `focusServiceClass` maps both Redis types to `Azure Cache for Redis` / Database / `Caching` and
  Container Registry to `Azure Container Registry` / Compute / `Containers`.
- `unknownEstimateFields` in `internal/pricing/network_meter.go` adds per-kind field lists for
  `kindRedisCache`, `kindManagedRedis`, and `kindContainerRegistry` without modifying any existing
  kind.

## Verification

- Unit tests in `internal/estimation/cost_test.go`, `internal/pricing/rediscache_test.go`,
  `internal/pricing/managedredis_test.go`, and `internal/pricing/containerregistry_test.go` verify
  every tier on decoy-filled pages, shards/replicas/HA, storage boundaries, `730/24` exact scaling,
  every refusal across all six RPCs, `EstimateCost` unknowns and typed attributes, `DryRun`
  missing fields, `GetPricingSpec`, FOCUS, and near-miss tokens.
- Live integration tests in `examples/redis_registry_integration_test.go` verify Standard C1,
  Premium P1 with 2 shards, Managed Redis B10, and Premium Container Registry under
  `-tags=integration`.
