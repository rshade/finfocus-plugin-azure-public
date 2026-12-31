# finfocus-plugin-azure-public Strategic Roadmap

## Vision

To provide accurate, real-time Azure cost estimates for FinFocus by
querying the Azure Retail Prices API, ensuring resilience and performance
through intelligent caching and robust transport logic.

This project follows the **OpenSpec** change process (`openspec/specs/`).
See [CONTEXT.md](./CONTEXT.md) for architectural boundaries.

---

## Immediate Focus (v0.1.x - Correct AKS Estimates)

**Goal:** v0.1.0 and v0.1.1 are published with platform archives, and the
FinFocus registry lists the plugin. Native AKS clusters now default an omitted
tier to Free and price inline `agentPoolProfiles` node pools.

- [x] [#118](https://github.com/rshade/finfocus-plugin-azure-public/issues/118)
  Default the AKS tier to Free and price `agentPoolProfiles` node pools [M]

**What v0.1.0 prices:** virtual machines (including Spot and scale sets),
managed disks, blob storage, storage accounts, App Service plans, Function
Apps, AKS, SQL Database `GP_Gen5`, Cosmos DB accounts, and Standard Load
Balancer rules, from the public Retail Prices API. Inputs come from the
descriptor `attributes` first, then tags. `GetActualCost` is the projected
quote times hours over 730, priced from the request descriptor when the host
sends one. It is a running-cost estimate, not billed spend. Verified end to
end against FinFocus core v0.4.2.

---

## Near-Term Vision (v0.2.0)

**Goal:** Price OpenTofu and Terraform plans, and SQL licences the customer
already owns.

- [x] [#138](https://github.com/rshade/finfocus-plugin-azure-public/issues/138)
  Resolve `azurerm` types so OpenTofu and Terraform plans are priced [S]
- [x] [#119](https://github.com/rshade/finfocus-plugin-azure-public/issues/119)
  Price Azure Hybrid Benefit for SQL Database [M]

---

## Future Vision (Long-Term)

**Wider resource coverage:**

- [x] [#130](https://github.com/rshade/finfocus-plugin-azure-public/issues/130)
  Price fixed-fee networking: NAT Gateway, public IP, Application
  Gateway, Firewall, Bastion, and VPN Gateway [L]
- [x] [#131](https://github.com/rshade/finfocus-plugin-azure-public/issues/131)
  Price PostgreSQL and MySQL Flexible Server [L]
- [x] [#132](https://github.com/rshade/finfocus-plugin-azure-public/issues/132)
  Price Azure Redis and Container Registry [M]
- [x] [#133](https://github.com/rshade/finfocus-plugin-azure-public/issues/133)
  Return zero cost for resources with no direct charge [S]
- [x] [#134](https://github.com/rshade/finfocus-plugin-azure-public/issues/134)
  Price provisioned Azure AI model deployments [M]

**Licensing and support lifecycle** (the pinned finfocus-spec v0.8.11 has the
fields and the service these need):

- [x] [#135](https://github.com/rshade/finfocus-plugin-azure-public/issues/135)
  Report Windows VM cost with and without Azure Hybrid Benefit [S]
- [x] [#120](https://github.com/rshade/finfocus-plugin-azure-public/issues/120)
  Report the AKS support lifecycle from the Kubernetes version [M]
- [x] [#126](https://github.com/rshade/finfocus-plugin-azure-public/issues/126)
  Serve an optional AKS support policy rule; depends on #120 [M]

**Pricing data trust:**

- [x] [#136](https://github.com/rshade/finfocus-plugin-azure-public/issues/136)
  Check on a schedule that Azure price meters still match [M]

**Recommendations from public prices** (Boundary Safeguards sets the limit):

- [x] [#121](https://github.com/rshade/finfocus-plugin-azure-public/issues/121)
  Recommend current-generation VM series [M]

**Terraform coverage:**

- [x] [#165](https://github.com/rshade/finfocus-plugin-azure-public/issues/165)
  Resolve the `azurerm` types priced since #138, and read their nested blocks [M]

**AKS node pools:**

- [x] [#164](https://github.com/rshade/finfocus-plugin-azure-public/issues/164)
  Price the default node pool from classic Pulumi and Terraform [M]
- [ ] [#168](https://github.com/rshade/finfocus-plugin-azure-public/issues/168)
  Price standalone node pools [M]

**Known gaps, not yet filed:**

- SQL Database DTU, serverless, Business Critical, Hyperscale, and elastic
  pools return `Unimplemented`.
- SQL Database does not read the Pulumi size (`maxSizeGb`, `maxSizeBytes`),
  and a classic database takes its region from its server.
- A native App Service plan with neither `kind` nor `reserved` is priced as
  Linux, but Azure creates a Windows plan.
- The `azure-native:cosmosdb:DatabaseAccount` token is not matched.

**Carbon footprint:** findings only, in `docs/findings/carbon.md`. Azure
publishes no carbon data through the Retail Prices API, and its Carbon
Optimization API needs authentication. FinFocus core plans the estimate for
Azure virtual machines in `rshade/finfocus#2512`.

---

## Completed Milestones

### 2026-Q4

- [x] [#100](https://github.com/rshade/finfocus-plugin-azure-public/issues/100) `testing`: Adopt finfocus-spec v0.7.5 and run SDK conformance. Closed 2026-10-05. [S]
- [x] [#103](https://github.com/rshade/finfocus-plugin-azure-public/issues/103) `transport`: Return one status code for a non-Azure provider. Closed 2026-10-05. [S]
- [x] [#102](https://github.com/rshade/finfocus-plugin-azure-public/issues/102) `build`: Track the Vale vocabulary so CI prose linting runs. Closed 2026-10-05. [S]
- [x] [#104](https://github.com/rshade/finfocus-plugin-azure-public/issues/104) `testing`: Give process tests free ports and separate binaries. Closed 2026-10-05. [S]
- [x] [#106](https://github.com/rshade/finfocus-plugin-azure-public/issues/106) `build`: Bump the reported plugin version on each release. Closed 2026-10-05. [S]
- [x] [#92](https://github.com/rshade/finfocus-plugin-azure-public/issues/92) `process`: Adopt OpenSpec and freeze Spec Kit history. Closed 2026-10-04. [L]
- [x] [#95](https://github.com/rshade/finfocus-plugin-azure-public/issues/95) `build`: Tag releases as `vX.Y.Z` so GoReleaser publishes assets. Closed 2026-10-04. [S]
- [x] [#93](https://github.com/rshade/finfocus-plugin-azure-public/issues/93) `pricing`: Price GetActualCost from the v0.7.4 request descriptor. Closed 2026-10-04. [S]
- [x] [#90](https://github.com/rshade/finfocus-plugin-azure-public/issues/90) `pricing`: Read Pulumi inputs from v0.7.3 descriptor attributes. Closed 2026-10-04. [M]
- [x] [#87](https://github.com/rshade/finfocus-plugin-azure-public/issues/87) `build`: Adopt finfocus-spec v0.7.2 manifest writer and validator. Closed 2026-10-03. [S]
- [x] [#84](https://github.com/rshade/finfocus-plugin-azure-public/issues/84) `transport`: Advertise only the azure provider. Closed 2026-10-03. [S]
- [x] [#79](https://github.com/rshade/finfocus-plugin-azure-public/issues/79) `pricing`: Quote blob storage from General Block Blob v2. Closed 2026-10-03. [S]
- [x] [#77](https://github.com/rshade/finfocus-plugin-azure-public/issues/77) `pricing`: Bill zone-redundant SQL storage at the zone rate. Closed 2026-10-03. [S]
- [x] [#75](https://github.com/rshade/finfocus-plugin-azure-public/issues/75) `cache`: Cache empty price pages; live VM integration references. Closed 2026-10-03. [S]
- [x] [#69](https://github.com/rshade/finfocus-plugin-azure-public/issues/69) `pricing`: Derive SKU from per-type Pulumi properties and dotted tags. Closed 2026-10-03. [M]
- [x] [#53](https://github.com/rshade/finfocus-plugin-azure-public/issues/53) `testing`: Pricing accuracy check against the Pricing Calculator. Closed 2026-10-03. [S]
- [x] [#46](https://github.com/rshade/finfocus-plugin-azure-public/issues/46) `pricing`: FOCUS 1.3 actual-cost record. Closed 2026-10-03. [L]
- [x] [#44](https://github.com/rshade/finfocus-plugin-azure-public/issues/44) `pricing`: GetPricingSpec per resource for plugin discovery. Closed 2026-10-03. [M]
- [x] [#43](https://github.com/rshade/finfocus-plugin-azure-public/issues/43) `pricing`: DryRun descriptor validation. Closed 2026-10-03. [S]
- [x] [#48](https://github.com/rshade/finfocus-plugin-azure-public/issues/48) `pricing`: App Service plan and Function App estimation. Closed 2026-10-03. [M]
- [x] [#49](https://github.com/rshade/finfocus-plugin-azure-public/issues/49) `pricing`: AKS control plane and node pool estimation. Closed 2026-10-03. [M]
- [x] [#60](https://github.com/rshade/finfocus-plugin-azure-public/issues/60) `pricing`: GetActualCost as the monthly quote times hours over 730. Closed 2026-10-02. [M]
- [x] [#59](https://github.com/rshade/finfocus-plugin-azure-public/issues/59) `pricing`: GetProjectedCost monthly retail quote. Closed 2026-10-02. [M]
- [x] [#57](https://github.com/rshade/finfocus-plugin-azure-public/issues/57) `research`: Savings Plans pricing in the Retail Prices API. Closed 2026-10-02. [S]
- [x] [#56](https://github.com/rshade/finfocus-plugin-azure-public/issues/56) `research`: Carbon footprint data sources (findings only). Closed 2026-10-02. [M]
- [x] [#55](https://github.com/rshade/finfocus-plugin-azure-public/issues/55) `testing`: Chaos tests for Azure API failures. Closed 2026-10-02. [S]
- [x] [#54](https://github.com/rshade/finfocus-plugin-azure-public/issues/54) `testing`: Performance benchmarks and load tests. Closed 2026-10-02. [S]
- [x] [#52](https://github.com/rshade/finfocus-plugin-azure-public/issues/52) `testing`: Regression suite with golden pricing data. Closed 2026-10-02. [M]
- [x] [#51](https://github.com/rshade/finfocus-plugin-azure-public/issues/51) `research`: SQL Database and Cosmos DB pricing mapping. Closed 2026-10-02. [M]
- [x] [#50](https://github.com/rshade/finfocus-plugin-azure-public/issues/50) `pricing`: Storage account capacity estimation. Closed 2026-10-02. [M]
- [x] [#47](https://github.com/rshade/finfocus-plugin-azure-public/issues/47) `pricing`: Cross-region price comparison for VM SKUs. Closed 2026-10-02. [L]
- [x] [#45](https://github.com/rshade/finfocus-plugin-azure-public/issues/45) `pricing`: Consumption, Spot, Savings Plan, and Reservation options. Closed 2026-10-02. [L]
- [x] [#42](https://github.com/rshade/finfocus-plugin-azure-public/issues/42) `pricing`: Spot VM pricing. Closed 2026-10-02. [S]

### 2026-Q2

- [x] [#20](https://github.com/rshade/finfocus-plugin-azure-public/issues/20) `testing`: Integration tests against the live Retail Prices API. Closed 2026-04-04. [L]

### 2026-Q1

- [x] [#61](https://github.com/rshade/finfocus-plugin-azure-public/issues/61) `transport`: Remove boundary-violating RPC stubs. Closed 2026-03-13. [S]
- [x] [#18](https://github.com/rshade/finfocus-plugin-azure-public/issues/18) `pricing`: Managed disk cost estimation. Closed 2026-03-13. [M]
- [x] [#17](https://github.com/rshade/finfocus-plugin-azure-public/issues/17) `pricing`: VM cost estimation (EstimateCost). Closed 2026-03-06. [L]
- [x] [#16](https://github.com/rshade/finfocus-plugin-azure-public/issues/16) `pricing`: ResourceDescriptor to Azure filter mapping. Closed 2026-03-04. [L]
- [x] [#19](https://github.com/rshade/finfocus-plugin-azure-public/issues/19) `estimation`: Hourly to monthly cost utilities. Closed 2026-03-04. [S]
- [x] [#13](https://github.com/rshade/finfocus-plugin-azure-public/issues/13) `cache`: TTL-based cache eviction. Closed 2026-03-04. [S]
- [x] [#15](https://github.com/rshade/finfocus-plugin-azure-public/issues/15) `cache`: Cache hit and miss observability. Closed 2026-03-04. [S]
- [x] [#12](https://github.com/rshade/finfocus-plugin-azure-public/issues/12) `cache`: Thread-safe in-memory cache. Closed 2026-03-03. [M]
- [x] [#14](https://github.com/rshade/finfocus-plugin-azure-public/issues/14) `cache`: Cache key normalization. Closed 2026-03-03. [S]
- [x] [#10](https://github.com/rshade/finfocus-plugin-azure-public/issues/10) `azureclient`: Pagination handler for API responses. Closed 2026-03-03. [M]
- [x] [#9](https://github.com/rshade/finfocus-plugin-azure-public/issues/9) `azureclient`: OData filter query builder. Closed 2026-03-01. [M]
- [x] [#11](https://github.com/rshade/finfocus-plugin-azure-public/issues/11) `azureclient`: Error handling for Azure API failures. Closed 2026-02-28. [S]
- [x] [#7](https://github.com/rshade/finfocus-plugin-azure-public/issues/7) `azureclient`: HTTP client with retry. Closed 2026-02-04. [M]
- [x] [#8](https://github.com/rshade/finfocus-plugin-azure-public/issues/8) `azureclient`: Retail Prices API data models. Closed 2026-02-04. [S]
- [x] [#3](https://github.com/rshade/finfocus-plugin-azure-public/issues/3) `build`: CI pipeline on GitHub Actions. Closed 2026-02-03. [L]
- [x] [#5](https://github.com/rshade/finfocus-plugin-azure-public/issues/5) `transport`: CostSourceService method stubs. Closed 2026-02-03. [M]
- [x] [#6](https://github.com/rshade/finfocus-plugin-azure-public/issues/6) `logging`: zerolog structured logging. Closed 2026-02-03. [S]
- [x] [#4](https://github.com/rshade/finfocus-plugin-azure-public/issues/4) `transport`: gRPC server with port discovery. Closed 2026-02-02. [M]
- [x] [#2](https://github.com/rshade/finfocus-plugin-azure-public/issues/2) `build`: Makefile with build, test, and lint targets. Closed 2026-01-23. [S]
- [x] [#1](https://github.com/rshade/finfocus-plugin-azure-public/issues/1) `build`: Go module and dependencies. Closed 2026-01-22. [S]

---

## Boundary Safeguards

The following features violate architectural constraints defined in
[CONTEXT.md](./CONTEXT.md) and are not planned:

- **No Authenticated Azure APIs**: Do not require Azure Subscription,
  Tenant ID, or `az login`. Strictly consume the unauthenticated
  Retail Prices API.
- **No Persistent Storage**: In-memory TTL cache only. No databases
  or filesystem writes.
- **No Infrastructure Mutation**: Read-only cost calculation from
  `ResourceDescriptor` inputs.
- **No Bulk Data Embedding**: Fetch pricing dynamically, never embed
  the Azure pricing catalog.
- **Recommendations Beyond Public Prices**: The plugin may recommend a change
  to the declared resource only when the descriptor and public Retail Prices
  are enough to justify it, such as a newer VM series (#121). Anything that
  needs usage data or Azure authentication, such as rightsizing or reservation
  purchases, belongs in the planned `finfocus-plugin-azure-costmgmt`.
- **Region Recommendations**: A cheaper region also changes data residency,
  latency, and transfer cost, which the plugin can't check. VM quotes return
  `region_prices` as information, and showing them is core work
  (`rshade/finfocus#2570`). Decided on 2026-12-24 in #137.
- **Budget & Alerting**: Requires persistent storage (FinFocus Core
  responsibility).
- **Historical Cost Analysis**: Requires Azure Cost Management API
  authentication (delegate to the planned `finfocus-plugin-azure-costmgmt`).

---

## Milestone Progress

<!-- markdownlint-disable MD013 -->

| Milestone | Status | Progress |
| --- | --- | --- |
| Pre-release: Scaffold & Transport | Complete | 6/6 (100%) |
| Pre-release: Azure Client | Complete | 5/5 (100%) |
| Pre-release: Caching Layer | Complete | 4/4 (100%) |
| v0.1.0 - Core Estimation | Released | 8/8 (100%) |
| v0.2.0 - Quality & Testing | Complete | 4/4 (100%) |
| v0.3.0 - Extended Services | Complete | 6/6 (100%) |

<!-- markdownlint-enable MD013 -->

The v0.1.0, v0.2.0, and v0.3.0 GitHub milestones have no open issues but
are not closed.

**Known limitations**: `DryRunResponse` has no filter field (#43). Function
Apps reject `EP1` and Flex (#48). The AKS Free control plane is 0, and the
0.05 USD per hour retail meter is not billed (#49).

LOE Key: [S] = Small (1-2 hours), [M] = Medium (half day to 1 day),
[L] = Large (multi-day)
