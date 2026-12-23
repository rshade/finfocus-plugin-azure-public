## ADDED Requirements

### Requirement: Nested attributes on shared-quote estimates

For every type that uses the `GetProjectedCost` quote, `EstimateCost` SHALL read nested attributes
such as native `sku.name`, `sku.capacity`, `sku.tier`, and `agentPoolProfiles` the way
`GetProjectedCost` reads descriptor `attributes`, and SHALL return the same monthly cost for the
same known inputs. An AKS tier that is the Pulumi unknown placeholder SHALL be `InvalidArgument`,
not the default Free tier. An empty Windows block SHALL stay a Windows guest when another field of
the same object is unknown.

#### Scenario: Native SKU object

- **WHEN** `EstimateCost` receives a native SQL database, load balancer, App Service plan, storage
  account, or scale set whose `sku` is an object
- **THEN** `cost_monthly` equals `cost_per_month` from `GetProjectedCost` for the same attributes

#### Scenario: Unknown AKS tier

- **WHEN** `EstimateCost` receives an AKS cluster whose `skuTier` or `sku.tier` is the unknown
  placeholder
- **THEN** the status is `InvalidArgument`

#### Scenario: Native AKS cluster with nested attributes and kubernetesVersion

- **WHEN** `EstimateCost` receives `azure-native:containerservice:ManagedCluster` with `location`,
  `sku: {name: "Base", tier: "Standard"}`, `agentPoolProfiles`, and `kubernetesVersion: "1.30"`
- **THEN** `cost_monthly` equals the control plane plus node pools and `support_lifecycle` carries
  `STANDARD` and `EXTENDED` monthly costs matching `GetProjectedCost`

Tested by: TestEstimateCost_NativeSKUObject_MatchesProjectedCost, TestEstimateCost_UnknownTierInput_ReturnsInvalidArgument, TestEstimateCost_EmptyWindowsBlock_StaysWindows, TestAKSSupportLifecycle_TiersWithVersion_ReportsStandardAndExtendedWindows, TestAKSSupportLifecycle_NodePools_IncludedInBothWindows, TestAKSSupportLifecycle_ProviderInputsAndNonAKS_MatchesScope
