## MODIFIED Requirements

### Requirement: Supported types map to Azure services

`SupportedResourceTypes` SHALL list thirty-one sorted canonical types, adding `cache/ManagedRedis`,
`cache/Redis`, and `containerregistry/Registry`.

#### Scenario: Supported types list includes Redis and Container Registry

- **WHEN** `SupportedResourceTypes()` is called
- **THEN** it returns 31 sorted canonical types including `cache/ManagedRedis`, `cache/Redis`, and
  `containerregistry/Registry`

Tested by: TestSupportedResourceTypes

### Requirement: Case-insensitive types and Pulumi type tokens

The classifier SHALL accept `azure:redis/cache:Cache`, `azure-native:cache:Redis`,
`azure-native:redis:Redis`, `azure:managedredis/managedRedis:ManagedRedis`,
`azure-native:cache:RedisEnterprise`, `azure-native:redisenterprise:RedisEnterprise`,
`azure:containerservice/registry:Registry`, and `azure-native:containerregistry:Registry`.

#### Scenario: Classic and native Redis and Container Registry tokens accepted

- **WHEN** any classic or native Redis, Managed Redis, or Container Registry token is mapped
- **THEN** it maps to service `Redis Cache` or `Container Registry`

Tested by: TestRedisCache_InputShapes_AllFormsAccepted, TestManagedRedis_InputShapes_AllTokensAndAttributes, TestContainerRegistry_InputShapes_AllTokensAndFOCUS
