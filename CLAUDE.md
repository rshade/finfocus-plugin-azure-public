# CLAUDE.md - Project Context

## Commands
- **Build**: `make build`
- **Test**: `make test`
- **Lint**: `make lint`
- **Clean**: `make clean`
- **Setup**: `make ensure`
- **Help**: `make help`
- **Run Plugin**: `go run cmd/finfocus-plugin-azure-public/main.go`
- **Integration Tests**: `go test -v -tags=integration -timeout=5m ./examples/...`

## Development
- **Go Version**: 1.25.7
- **Dependencies**:
  - `finfocus-spec`: Plugin SDK
  - `golang-lru/v2`: In-memory LRU+TTL cache
  - `go-retryablehttp`: HTTP Client
  - `zerolog`: Logging
  - `grpc`: RPC Framework
- **Architecture**:
  - `cmd/finfocus-plugin-azure-public`: Entry point
  - `internal/pricing`: Core logic
  - **No Auth**: Do not use Azure SDK auth libraries
  - **No DB**: Stateless operation only

## Code Style
- Use `gofmt` and `goimports`
- Errors: specific, wrapped, no silent failures
- Logging: `zerolog` (structured JSON) to stderr
- Output: `PORT=XXXX` to stdout ONLY

## Workflows
- **Check Status**: Check `ROADMAP.md`
- **Work a Roadmap Issue**: `/pick-issue [N]` (`.claude/commands/pick-issue.md`;
  Codex wrapper in `.agents/skills/pick-issue/`). Claims via the
  `processing:roadmap` label, commits, opens the PR, then releases the claim

## OpenSpec

OpenSpec is the change process (issue #92). The CLI is pinned in `mise.toml`
as `npm:@fission-ai/openspec`; run it as `mise exec -- openspec ...`.

- `openspec/specs/<capability>/spec.md` is current behavior only. Each
  requirement ends with one `Tested by: TestA, TestB` line naming the Go
  tests that prove it, or `Tested by: none (reason)`.
- `scripts/check-spec-tests.sh` fails when a requirement has no `Tested by:`
  line, more than one, or an entry that is not a Go test name, and when a
  named test is missing, fails, skips (a skipped subtest counts), or runs
  only under the `integration` tag. It also fails on a spec whose
  `Purpose` is empty or still the `TBD` placeholder `openspec archive` writes
  for a new capability. `make spec-check` runs it after
  `openspec validate --all --strict`; CI runs both in the `OpenSpec` job.
- A behavior change goes through propose, apply, verify, and archive
  (`/opsx:propose` and the `openspec-*` skills). Archive lands in the same
  commit as the code. A contained fix that changes no requirement skips
  OpenSpec. `/pick-issue` routes between the two.
- `openspec/config.yaml` holds the project context and spec rules every
  artifact reads. The constitution is `.specify/memory/constitution.md`.
- `specs/001-*` to `specs/023-*` are frozen Spec Kit history
  (`specs/README.md`). Do not edit them or add numbered directories.
- `openspec init` generated `.claude/skills/openspec-*`,
  `.claude/commands/opsx/`, `.gemini/`, and `.opencode/`. Refresh them with
  `openspec update`, not by hand. markdownlint (`.markdownlint-cli2.jsonc`)
  and Vale (`--glob`) skip those paths.

## Release Please

The manifest is `{ ".": "0.1.0" }`: the 0.1.0 release pull request (#68)
merged on 2026-10-04 and wrote it. Do not edit the manifest by hand.
Do not edit `CHANGELOG.md`. Release Please owns it. Do not tag a release
from the task list. AZ-5.1 stays skipped.

Before 1.0, `feat` and `fix` commits bump the patch version, and only a
breaking change bumps the minor version (`bump-patch-for-minor-pre-major` and
`bump-minor-pre-major`), as in FinFocus core. Releases 0.2.0 and 0.3.0 came
from an earlier setting that bumped the minor version for every `feat`.

Release tags must be `vX.Y.Z`. `release-please-config.json` sets
`include-component-in-tag` to `false`. Without it, `package-name` makes
the tag `finfocus-plugin-azure-public-vX.Y.Z`, GoReleaser rejects that as
not a semantic version, and the release gets no assets. That happened to 0.1.0 (#95).
FinFocus core's registry also expects plain tags, as aws-public uses.

`.github/workflows/release.yml` runs on `release: created` and on
`workflow_dispatch` with a `tag` input. It fails early when the tag is not
`vX.Y.Z`, and it passes the tag to GoReleaser as `GORELEASER_CURRENT_TAG`,
because the 0.1.0 commit carries both tags. A `release` event runs the
workflow file from the tagged commit, not from `main`, so re-running an old
release goes through `workflow_dispatch`.

Release Please finds the previous release by its tag. With
`include-component-in-tag` false, it reads only tags with no component, so
it needs `v0.1.0`. It ignores the prefixed tag, and without a `v0.1.0` tag
the next release pull request would rebuild the whole history.
Push `v0.1.0` before merging the configuration change: the merge is a push to
`main`, so Release Please runs at once with the new setting and opens a
0.2.0 pull request carrying all history if the tag is not there yet.

The v0.1.0 assets came from `gh release create v0.1.0 --verify-tag`, which
fires `release: created`. Use that when the token cannot dispatch workflows
(`HTTP 403: Resource not accessible by personal access token`); creating a
release needs only contents write. GoReleaser uploads to the existing
release and keeps its notes.

A squash merge makes the pull request description the commit body, and Release
Please parses every commit body as a conventional commit. A body it cannot parse
drops the whole commit from the release notes and the version bump. #98's
description had a shell runbook with a wrapped `run_id=$(...` line, and the
log said `Error: unexpected token ... valid tokens [)]`. Keep shell blocks out
of PR descriptions, or end the description with a
`BEGIN_COMMIT_OVERRIDE` / `END_COMMIT_OVERRIDE` block holding the commit
message. Release Please reads that block from the merged PR, so editing a
merged PR repairs it: #98 got one on 2026-10-04, and the next run listed its
`fix(release)`. Write the marker words only in the block itself. Release Please
takes everything from the first `BEGIN_COMMIT_OVERRIDE` to the next
`END_COMMIT_OVERRIDE`, so naming the marker in prose earlier in the description
turns that prose into the commit message. #101 failed that way
(`unexpected token ' ' at 1:2`) until its description was fixed.
Use the override only on a pull request merged with "Squash and merge".
Release Please applies it to every commit associated with the pull request,
so after "Rebase and merge" each commit becomes the same entry: #107 landed as
four commits and release PR #97 listed its fix four times until the block was
removed from #107's description.

A release bumps the version the plugin reports. `extra-files` in
`release-please-config.json` updates `pluginVersion` in
`internal/pricing/calculator.go` (generic updater, through the
`// x-release-please-version` comment), and `$.metadata.version` in
`manifest.json` (json updater) and `manifest.yaml` (yaml updater). Those
updaters change only the version line, so the release pull request still
passes the byte comparison in `TestExpectedManifest_CommittedFiles_MatchExpected`
(checked with release-please 17.6.0 updaters on 2026-10-04).
`TestReleasePleaseConfig_ExtraFiles_BumpPluginVersion` fails if an entry or the
comment goes missing. Before #106, v0.1.0 binaries reported 0.1.0 only because
nothing had been released after it; GoReleaser's `main.version` sets log fields
only.

CI Vale (`.github/workflows/lint-prose.yml`) needs the tracked vocabulary
`.vale/styles/config/vocabularies/FinFocus/accept.txt`. Before #102 it was
gitignored, so `vale` stopped with E100 on every CI run and the job passed
anyway. The step now runs under `pipefail` with `vale --no-exit`: a Vale
runtime error (exit 2) fails the job, and prose findings stay non-blocking
review comments. Vocabulary entries set casing for `Vale.Terms`: proper names
keep their exact casing (`Azure`, `FinFocus`, `azure-native`), and ordinary
words that can start a sentence or heading take `(?i)` (`(?i)zerolog`,
`(?i)stderr`). Write lowercase identifiers such as the `azure` provider or
`rshade/finfocus#N` in code spans, or `Vale.Terms` asks for the proper name.
Vale skips `CHANGELOG.md`, which Release Please writes, and
`openspec/changes/archive/`, whose text also lives in `openspec/specs/`. Keep
the `--glob` in the workflow and in `make lint` the same. Add an ordinary tech
word that Vale does not know to the vocabulary with `(?i)`. Put property names
and regions such as `skuName` or `eastus` in code spans instead.

CI markdownlint (`.github/workflows/lint-prose.yml`) does not lint
`CHANGELOG.md`. Release Please writes it with `*` bullets and double blank
lines, so a release pull request would fail MD004 and MD012 on text no one
may edit.

## Cost Estimation (`internal/estimation`)

Pure utility functions for converting between hourly, monthly, and yearly
pricing rates. No external dependencies (Go stdlib `math` only).

```go
import "github.com/rshade/finfocus-plugin-azure-public/internal/estimation"

// Constants
estimation.HoursPerMonth // 730 (365 * 24 / 12)
estimation.DaysPerMonth  // HoursPerMonth / 24.0 (unrounded)
estimation.HoursPerYear  // 8760 (365 * 24)

// Conversions (all results rounded to 2 decimal places)
estimation.HourlyToMonthly(0.10)  // 73.00
estimation.HourlyToYearly(0.10)   // 876.00
estimation.MonthlyToHourly(5.00)  // 0.01
```

## Azure Client (`internal/azureclient`)

HTTP client for Azure Retail Prices API (`https://prices.azure.com/api/retail/prices`):

```go
// Create client with defaults
config := azureclient.DefaultConfig()
config.Logger = logger // zerolog.Logger
client, err := azureclient.NewClient(config)

// Query pricing
query := azureclient.PriceQuery{
    ArmRegionName: "eastus",
    ArmSkuName:    "Standard_B1s",
    CurrencyCode:  "USD",
}
prices, err := client.GetPrices(ctx, query)
```

**FilterBuilder (OData `$filter`)**:

```go
// Basic AND filter (default priceType=Consumption is always included)
filter := azureclient.NewFilterBuilder().
    Region("eastus").
    Service("Virtual Machines").
    SKU("Standard_B1s").
    Build()
// armRegionName eq 'eastus' and armSkuName eq 'Standard_B1s'
//   and priceType eq 'Consumption' and serviceName eq 'Virtual Machines'

// OR grouping + generic fields + explicit type override
filter = azureclient.NewFilterBuilder().
    Or(
        azureclient.Region("eastus"),
        azureclient.Region("westus2"),
    ).
    Field("meterName", "B1s").
    Type("Reservation").
    Build()
// (armRegionName eq 'eastus' or armRegionName eq 'westus2')
//   and meterName eq 'B1s' and priceType eq 'Reservation'
```

**Price dates**: Azure publishes future `effectiveEndDate` values on prices that
still apply, so an end date does not mean the price has ended. Selectors that check
dates call `PriceItem.InForce(time.Now())`; never test the field for empty.

**Retry Policy**:
- Retries on HTTP 429 (rate limit), 503 (service unavailable), network errors
- Does NOT retry on 4xx (except 429) or 5xx (except 503)
- Exponential backoff: 1s min, 30s max
- Respects `Retry-After` header
- Max 3 retries (4 total attempts)

**Error Handling**:

- All errors from `GetPrices()` include query context: `query [region=X sku=Y service=Z] page N: ...`
- Empty results return `ErrNotFound` with query context, and `CachedClient` caches that answer
- HTTP 404 returns `ErrNotFound` sentinel
- Use `errors.Is(err, azureclient.ErrNotFound)` etc. for programmatic classification
- Sentinel errors: `ErrNotFound`, `ErrRateLimited`, `ErrServiceUnavailable`, `ErrRequestFailed`, `ErrInvalidResponse`, `ErrPaginationLimitExceeded`
- gRPC mapping: `pricing.MapToGRPCStatus(err)` converts any azureclient error to `*status.Status`
- Structured logging: errors logged with `region`, `sku`, `service`, `url`, `error_category` fields at differentiated severity levels (debug/warn/error)

**Integration Tests**: `go test -tags=integration ./examples/...`

## Resource Descriptor Mapper (`internal/pricing/mapper.go`)

Maps `finfocusv1.ResourceDescriptor` to `azureclient.PriceQuery`:

```go
query, err := pricing.MapDescriptorToQuery(desc)
// query.ArmRegionName, query.ArmSkuName, query.ServiceName, query.CurrencyCode
```

**Supported Resource Types**:

| Resource Type | Azure Service Name |
| --- | --- |
| `compute/VirtualMachine` | Virtual Machines |
| `storage/ManagedDisk` | Managed Disks |
| `storage/BlobStorage` | Storage |
| `storage/StorageAccount` | Storage |
| `web/AppServicePlan` | Azure App Service |
| `web/FunctionApp` | Functions |
| `containerservice/KubernetesCluster` | Azure Kubernetes Service |
| `sql/Database` | SQL Database |
| `database/PostgreSQLFlexibleServer` | Azure Database for PostgreSQL |
| `database/MySQLFlexibleServer` | Azure Database for MySQL |
| `cache/Redis` | Redis Cache |
| `cache/ManagedRedis` | Redis Cache |
| `containerregistry/Registry` | Container Registry |
| `cognitiveservices/Deployment` | Foundry Models |
| `cosmosdb/Account` | Azure Cosmos DB |
| `network/LoadBalancer` | Load Balancer |
| `network/NatGateway` | NAT Gateway |
| `network/PublicIPAddress` | Virtual Network |
| `network/ApplicationGateway` | Application Gateway |
| `network/AzureFirewall` | Azure Firewall |
| `network/BastionHost` | Azure Bastion |
| `network/VirtualNetworkGateway` | VPN Gateway |

**Behavior**:
- Provider is the cloud, `azure`. The Pulumi package (classic `azure` or
  `azure-native`) is the prefix of the resource type, and pricing reads it
  from there. The plugin advertises only `azure` (`PluginInfo().Providers`
  and the manifests). FinFocus normalizes the prefix to the cloud from the
  first release after v0.4.0 (rshade/finfocus#1645), so Azure Native
  resources match by provider. v0.4.0 and older send `azure-native`, match no
  plugin, and reach this one through core's fallback to all plugins
  (FinFocus v0.4.0 `internal/engine/engine.go:441-459`). The plugin still
  accepts `azure-native`, and
  `TestCostRPCs_AzureNativeTokens_SameForBothProviders` checks both providers
  give the same answer. See finfocus-spec PR #614.
- Resource type matching is case-insensitive and includes type tokens such as `azure:compute/linuxVirtualMachine:LinuxVirtualMachine`, `azure:compute/managedDisk:ManagedDisk`, `azure:storage/account:Account`, `azure:storage/blob:Blob`, `azure:appservice/servicePlan:ServicePlan`, `azure:mssql/database:Database`, `azure-native:compute:VirtualMachine`, `azure-native:compute:Disk`, `azure-native:storage:StorageAccount`, `azure-native:web:AppServicePlan`, `azure-native:web:WebApp` with `kind=FunctionApp`, `azure-native:containerservice:ManagedCluster`, `azure-native:sql:Database`, `azure-native:documentdb:DatabaseAccount`, `azure-native:network:LoadBalancer`, `azure:network/natGateway:NatGateway`, `azure-native:network:NatGateway`, `azure:network/publicIp:PublicIp`, `azure-native:network:PublicIPAddress`, `azure:network/applicationGateway:ApplicationGateway`, `azure-native:network:ApplicationGateway`, `azure:network/firewall:Firewall`, `azure-native:network:AzureFirewall`, `azure:compute/bastionHost:BastionHost`, `azure-native:network:BastionHost`, `azure:network/virtualNetworkGateway:VirtualNetworkGateway`, `azure-native:network:VirtualNetworkGateway`, `azure:postgresql/flexibleServer:FlexibleServer`, `azure-native:dbforpostgresql:Server`, `azure:mysql/flexibleServer:FlexibleServer`, `azure-native:dbformysql:Server`, `azure:redis/cache:Cache`, `azure-native:cache:Redis`, `azure-native:redis:Redis`, `azure:managedredis/managedRedis:ManagedRedis`, `azure-native:cache:RedisEnterprise`, `azure-native:redisenterprise:RedisEnterprise`, `azure:containerservice/registry:Registry`, `azure-native:containerregistry:Registry`, `azure:cognitive/deployment:Deployment`, and `azure-native:cognitiveservices:Deployment`. Windows virtual machines and the real scale-set tokens are quoted. `EstimateCost` sees `kind` on `azure-native:web:WebApp`. A managed disk pricing spec rate uses `per_month`
- Tag fallback: `Tags["region"]` and `Tags["sku"]` when primary fields empty
- Primary fields always take precedence over tags
- Default currency: USD
- Multi-field validation: reports all missing fields in single error

**Error Sentinels**:
- `ErrUnsupportedResourceType` -> gRPC `Unimplemented`
- `ErrMissingRequiredFields` -> gRPC `InvalidArgument`
- A provider other than `azure` or `azure-native` is `InvalidArgument`
  (`unsupported provider: <provider>`) from `GetProjectedCost`, `GetActualCost`,
  and `GetPricingSpec`. It is not `Unimplemented`: FinFocus core's conformance
  check (`internal/conformance/cost.go`) sends an AWS resource and accepts only
  `NotFound` or `InvalidArgument`. Core falls back to the next plugin on any
  error, so the code does not change routing (#103). The cost RPCs check the
  provider before the mapper runs, so the mapper's `ErrUnsupportedResourceType`
  for a foreign provider shows up only as a `Supports` or `DryRun` reason
- An Azure type the plugin does not price is `Unimplemented`
  (`unsupported resource type`) from those RPCs and from `EstimateCost`, whose
  request has no provider field. `Supports` and `DryRun` answer unsupported in
  the response instead. `TestDescriptorRPCs_UnpricedInput_ReturnDocumentedCode`
  pins all of this

**Integration**: `Calculator.Supports()` and `DryRun` check `checkZeroCostSupport` first, then `MapDescriptorToQuery`. Zero-cost types (`internal/pricing/zerocost.go`: `core/ResourceGroup`, `network/VirtualNetwork`, `network/Subnet`, `network/NetworkInterface`, `network/NetworkSecurityGroup`, `network/NetworkSecurityRule`, `network/RouteTable`, `network/Route`, `managedidentity/UserAssignedIdentity`, `authorization/RoleAssignment`) match canonical, classic, or native tokens by case-insensitive exact string comparison, require no region or SKU, make no HTTP request, return `zero_cost` in `GetPricingSpec`, report `HIGH` confidence with no FOCUS record (and no warning log) in `GetActualCost`, and leave `MapDescriptorToQuery` returning `ErrUnsupportedResourceType`. A `network/NetworkInterface` with `auxiliarySku` or `auxiliaryMode` other than empty or `None` returns `Unimplemented` naming Accelerated Connections (and unsupported in `Supports` and `DryRun`). So does a subnet or virtual network with `serviceEndpoints[].networkIdentifier`, a paid standard service endpoint.

## EstimateCost RPC (`internal/pricing/calculator.go`)

Estimate monthly VM pricing from Azure Retail Prices API with cache support:

```go
attrs, err := structpb.NewStruct(map[string]any{
    "location": "eastus",
    "vmSize":   "Standard_B1s",
})
if err != nil {
    return err
}

resp, err := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
    ResourceType: "azure:compute/virtualMachine:VirtualMachine",
    Attributes:   attrs,
})
if err != nil {
    return err // gRPC code includes InvalidArgument, NotFound, etc.
}

// Key response fields
resp.GetCurrency()        // e.g., "USD"
resp.GetCostMonthly()     // hourly price * 730
resp.GetPricingCategory() // FOCUS_PRICING_CATEGORY_STANDARD
```

Behavior notes:
- Empty `resource_type` is accepted for backward compatibility (routes to VM path)
- Unsupported non-empty `resource_type` returns `codes.Unimplemented`
- Mapped types other than virtual machines and managed disks use the same quote as `GetProjectedCost`
- Missing `location/region` or `vmSize/sku` returns `codes.InvalidArgument`
- Cache hits are served from `CachedClient` with no outbound API request
- VM `EstimateCost` reads attribute `priority`. `Spot` uses the Spot row for the guest OS and pricing category Dynamic. An empty priority or `Regular` stays on-demand and Standard. Any other value is InvalidArgument. When priority is empty, `pricing_model=spot` selects Spot and `pricing_model=consumption` stays on demand.
- VM `EstimateCost` applies the same Windows guest (`vmOSWindows`) and Hybrid Benefit (`vmHybridLicense`) rules as `GetProjectedCost`, including native `osProfile.windowsConfiguration`, native scale-set `virtualMachineProfile.osProfile.windowsConfiguration` and `osDisk.osType`, and legacy `osProfileWindowsConfig`, and fills `license_model`, `license_included_monthly_cost`, and `bring_your_own_monthly_cost` for Windows guests.
- `GetPluginInfo` returns `pluginsdk.SpecVersion` (`v0.8.11`). The manifests carry the same version, so regenerate them (see Manifest files) in the same commit as a spec upgrade. A value without the `v` prefix is rejected by the SDK
- `GetPluginInfo` sends the explicit `PluginCapabilities()` list: projected costs, actual costs, pricing spec, estimate cost, dry run, resolve resource types, and recommendations. It also sends metadata `type=public-pricing-fallback`, and the SDK adds the legacy `supports_*` keys (including `supports_dry_run=true` and `supports_recommendations=true`). The list is explicit because `Calculator` embeds `UnimplementedCostSourceServiceServer`. Without the list, interface inference in the SDK also advertised batch cost, budgets, and dismiss, and core routed calls to them. `pricing.PluginInfo()` is the one source: `GetPluginInfo` serves it and `cmd/` passes it as `ServeConfig.PluginInfo`, so the name (`azure-public`), version, and capabilities agree
- Served through the SDK (finfocus-spec v0.7.5 and later), `GetBudgets` and `DismissRecommendation` return `Unimplemented`. Before v0.7.5 the SDK rewrapped every handler error as `Internal` (finfocus-spec#626)
- `TestSDKConformance_AzureSample_PassesEveryLevel` runs the SDK conformance suite at Basic, Standard, and Advanced with an Azure `Standard_B1s` eastus sample resource (`sdktesting.WithSampleResource`, v0.7.5) and a fixture price server. Any failed check fails `make test`. The suite's default AWS sample cannot pass for this plugin

### Real Pulumi virtual machines

`GetProjectedCost` prices classic, native, and legacy virtual machines, plus
`linuxVirtualMachineScaleSet`, `windowsVirtualMachineScaleSet`,
`orchestratedVirtualMachineScaleSet`, and
`azure-native:compute:VirtualMachineScaleSet`.

The size is `Sku`, then tags `sku`, `vmSize`, `armSkuName`, `size`,
`hardwareProfile.vmSize`, `sku.name`, and `skuName`. A bare `hardwareProfile`
tag is the size when the core collapsed that object to one value.
`priority=Regular` is on-demand. `priority=Spot` selects the Spot meter.
When `priority` is empty, `virtualMachineProfile.priority=Spot` does too.
`Low` is `InvalidArgument`.

A Windows guest is the classic Windows token, a Windows scale-set token,
native `osProfile.windowsConfiguration` (including the collapsed `osProfile`
string), native scale-set `virtualMachineProfile.osProfile.windowsConfiguration`
(dotted tags or `attributes`; a host that sends only the collapsed
`virtualMachineProfile` string gets the Linux price), native scale-set
`virtualMachineProfile.storageProfile.osDisk.osType=Windows` (any case), or
legacy `osProfileWindowsConfig`. With no Hybrid Benefit `licenseType`
(top-level `licenseType`, else `virtualMachineProfile.licenseType`, skipping the
Pulumi unknown placeholder), the quote uses the Windows product (named
`Windows` or `Win`). `Windows_Server` and `Windows_Client` price the base (Linux) rate, and
`billing_detail` says the licence is already paid. A Windows guest is not
given that Linux rate without the note. For any Windows guest,
`GetProjectedCost` and `EstimateCost` also set `license_model`
(`LICENSE_MODEL_BRING_YOUR_OWN` for Hybrid Benefit, else
`LICENSE_MODEL_INCLUDED`), `license_included_monthly_cost` (Windows row), and
`bring_your_own_monthly_cost` (base row) from the already-fetched price page
(`internal/pricing/license_costs.go`), each times 730 times the instance count,
with publisher, product, and edition hints left empty. A missing or
non-positive row leaves its field unset (`nil`); count 0 is a real zero for a
row that exists. Linux guests and dry-run projected cost requests leave all
licence fields unset.

Cloud Services products are skipped for every guest OS (`vmProductMatches`).
Azure lists many sizes under a product such as `Dasv5 Series Cloud Services`, at the
Windows price and without Windows in its name, often before the Linux row, so
`Standard_D4as_v5` in `westeurope` was quoted 0.392 instead of 0.208.

A product is a Windows product when its name contains `windows` or has `win` as a
whole word (`isWindowsVMProduct`). Azure names the Windows product for
`Standard_NCC40ads_H100_v5` `Virtual Machines NCCadsv5 Srs Win`, so a check for
`windows` alone quoted Linux at the Windows price (#163). A query of all regions
on 2026-12-27 found `Win` on that size only. Never test a virtual machine product
name for `windows` directly; call `vmProductMatches`.

The scale-set count is tag `instances`, then `sku.capacity`, otherwise 1.
Monthly cost is the meter times 730 times that count. A native scale set
whose descriptor has neither `attributes` nor a `sku.capacity` tag (core
drops dotted keys past 50 tags) prices one instance. A dotted native
scale set with `virtualMachineProfile.priority=Spot` uses the Spot meter.
`plan-expected.json` records the on-demand meter for `azure-native/vmss`,
and that fixture has no Spot row, so the dotted quote is `NotFound`.

### Real Pulumi SKU properties

`GetProjectedCost`, `Supports`, and `DryRun` read the SKU from the real
Pulumi property for each type. For most types the descriptor `Sku` wins,
then the property below, then the generic tags (`sku`, `vmSize`,
`armSkuName`, `disk_type`, `diskType`). AKS and storage accounts differ, as
the table says. The Pulumi unknown placeholder
`04da6b54-80e4-46f7-96ec-b56ff0331ba9` is skipped everywhere, including in
`Sku`. `Supports` and `DryRun` refuse the inputs the quote refuses below.

| Type | SKU source |
| --- | --- |
| Managed disk | classic `storageAccountType`, native `sku.name` (`Premium_LRS` is accepted). Size also reads native `diskSizeGB`. Pulumi `tier` is the performance tier: a higher Premium SSD tier (`P30` on a 256 GB disk) is billed instead of the size tier, a lower one is ignored, and a value that is not a P tier is `InvalidArgument` |
| Storage account | `Sku`, then tag `sku`, before the classic properties. Native `sku.name` such as `Standard_GRS`, or classic `accountTier` plus `accountReplicationType`. The access tier is `accessTier`, `access_tier`, or `tier`, default Hot. `Premium` performance is `InvalidArgument`. Native `kind` or classic `accountKind` other than `StorageV2` (for example `Storage` or `BlobStorage`) is `InvalidArgument` |
| App Service plan | classic `skuName`, native `sku.name`. Classic `osType` (any case) is Linux or Windows when `os` is empty. `WindowsContainer` is `InvalidArgument`. Monthly cost is multiplied by `workerCount`, or by `sku.capacity` when `workerCount` is absent. With neither, or an unknown value, one worker is priced and `billing_detail` says the count was not provided |
| AKS | `Sku` (or tag `sku` / `sku.name`) wins unless it is native `sku.name` `Base`. Then native `sku.tier`, classic `skuTier`, or tag `tier`. With no tier supplied anywhere, the tier defaults to `Free` with a note (`tier not set; priced as Azure's default, Free`), while an unknown placeholder stays `InvalidArgument`. Native `Base` with no tier and `Automatic` (even with `sku.tier`) stay `InvalidArgument`. `Premium` bills `Standard Long Term Support`. `supportPlan=AKSLongTermSupport` needs `Premium` and is `InvalidArgument` on `Standard` or `Free` (explicit or defaulted). Inline `agentPoolProfiles` are priced as VMs (with `osType`, `scaleSetPriority`, count/autoscaling rules, and truncation check); `node_pool_N_*` tags remain an explicit override. Classic Pulumi and Terraform `defaultNodePool` is read when neither is present. With no source the note names `agentPoolProfiles` and `defaultNodePool`, and states that standalone `AgentPool` and `KubernetesClusterNodePool` resources are not included |
| SQL Database | classic `skuName` (`GP_Gen5_4`), native `sku.name` plus `sku.capacity` (`GP_Gen5` and 4 is `GP_Gen5_4`). Capacity is appended only to `GP_`, `BC_`, and `HS_` names. A vCore name with no count is a missing `sku.capacity` (`InvalidArgument`). A non-numeric or non-positive capacity is `InvalidArgument`. Pulumi `zoneRedundant` is read like `zone_redundant`. `licenseType` (empty, `LicenseIncluded`, or unknown placeholder = SQL licence included; `BasePrice` = Azure Hybrid Benefit; any other value is `InvalidArgument` naming `licenseType`) |

A native plan with no `kind` and no `reserved` is still priced as Linux, and
standalone AKS node pools (`AgentPool`, `KubernetesClusterNodePool`) are not
priced (AZ-7.5, AZ-7.6).

### Descriptor attributes

`finfocus-spec` v0.7.3 adds `ResourceDescriptor.attributes`, the resource's
declared inputs as a `google.protobuf.Struct`. `GetProjectedCost` (and the
SDK `BatchCost` fallback that calls it), `GetPricingSpec`, `Supports`, and
`DryRun` merge it into the tags once, in `withAttributeTags`
(`internal/pricing/attributes.go`), so the tag names in the preceding sections
also read from `attributes` on those four calls. With no attributes the
descriptor is used as sent.

The merge uses core's `ConvertToProto` format (`internal/engine/flatten.go`):

- Each top-level key keeps its collapsed value: an object collapses to its
  `value`, `id`, or `name`, or its only field, and a list joins with commas.
- Nested scalars add dotted keys such as `sku.capacity` or `zones.0`.
- Whole numbers print without a fraction, and `true` and `false` print as
  written.
- `__` and credential-like segments, and the user tag maps `tags`,
  `tagsAll`, `labels`, and `annotations`, are not expanded.
- As in core's `PrepareProjectedDescriptor`, any value whose text contains
  the Pulumi unknown placeholder is dropped, at the top level or nested, so
  the tag of the same name still applies. `zones: ["1", <unknown>]` gives
  `zones.0=1` and no `zones` or `zones.1`.
- Core's 6-segment and 50-tag caps do not apply. Dotted keys stop at 32
  segments or 256 bytes, and the merge adds at most 4,096 tags, shallowest
  first.

An attribute value replaces a tag with the same key, and tag-only keys stay.
Terraform sends a nested block as a list of one, so `sku { capacity = 2 }`
arrives as `sku.0.capacity`. `withSingleBlockTags`
(`internal/pricing/single_block.go`) adds `sku.capacity` beside it for the blocks
in `isSingleBlock`: `sku`, `autoscaleConfiguration`, `highAvailability`,
`storage`, and `model`. It runs on tags and on attributes before the merge, and in
`EstimateCost`, so an estimator reads only the object key. A new estimator that
reads another nested block must add its name there. Never add a real list such as
`zones` or `agentPoolProfiles`. `defaultNodePool` and `osProfile` have their own
readers.

Before the merge, `withAttributeTags` enforces the descriptor limits on every
RPC that reads a descriptor (including `GetActualCost` when it carries
`resource`): attributes over `pluginsdk.MaxAttributesBytes` (64 KiB, plugin
message "over the 65536 byte limit"), then `pluginsdk.ValidateResourceDescriptor`
(at most 256 tags, 128-byte tag keys, 2048-byte tag values, and the provider,
type, id, ARN, SKU, and region lengths). Core sends at most 50 tags. A descriptor
over a limit is `InvalidArgument`: Supports reports the resource unsupported, and DryRun
reports a configuration error for a type this plugin prices and an unsupported type
otherwise. `attributes` is never logged. `EstimateCost` keeps reading its own
`attributes` field.

`finfocus-spec` v0.7.4 adds `GetActualCostRequest.resource` (field 11). When
the host sends it, `GetActualCost` and its FOCUS record price from that
descriptor through the same `withAttributeTags` merge, so actual cost over 730
hours equals projected cost for the same descriptor. The request `tags` are
then the resource's cloud tags: labels, never pricing inputs, not even for a
key the descriptor lacks. A cloud tag named `region`, `sku`, `provider`,
`resource_type`, or `instances` does not reach the price query. The
descriptor limits and the unknown-placeholder rule are the projected ones. The
plugin does not run `pluginsdk.ValidateActualCostRequest`, so requests without a
descriptor are unchanged. A `GetActualCost` dry run still prices and returns
`results`, not `dry_run_result`, exactly as before this change; it only ignores
the request billing account id.

Without `resource`, `GetActualCost` reads the request tags as before. Core
builds those from the resource's cloud tags (`tagsAll`, then `tags`) and adds
`sku`, `region`, `provider`, and `resource_type` (finfocus
`internal/proto/adapter.go`, `enrichTagsWithSKUAndRegion`). It sends no
flattened inputs, so inputs beyond SKU and region (`size_gb`, `instances`,
`sku.capacity`, `workerCount`, `ru_per_second`) are missing on that path. A
native scale set with `sku.capacity` 3 projects three instances but prices
one. Core v0.4.2 and later send `resource` (finfocus#1680); an older core
uses the tag path.

`TestRealPulumiPlan_ActualWithResource_MatchesProjected` checks that parity
for every real-plan case and input form, with cloud tags that name pricing
dimensions sent beside the descriptor.

The real-plan ratchet runs every case three ways: core tags, dotted tags,
and core tags plus `attributes`. The test builds `attributes` with the host
redaction from FinFocus spec 621 (FR-004 and FR-005): `__` and credential-like
keys at any depth, `ref` and `ref.*` keys, and Pulumi secret-wrapped values.

### Managed Disk Cost Estimation

Estimate monthly Managed Disk pricing. Disk prices are monthly (not hourly
like VMs), so `retailPrice` is returned directly as `cost_monthly`.

```go
attrs, err := structpb.NewStruct(map[string]any{
    "location":  "eastus",
    "disk_type": "Premium_SSD_LRS",
    "size_gb":   128,
})
if err != nil {
    return err
}

resp, err := calc.EstimateCost(ctx, &finfocusv1.EstimateCostRequest{
    ResourceType: "azure:storage/managedDisk:ManagedDisk",
    Attributes:   attrs,
})
// resp.GetCostMonthly() → e.g., 19.71 (P10 tier monthly price)
```

**Supported disk types**: `Standard_LRS`, `StandardSSD_LRS`, `Premium_SSD_LRS`,
`Standard_ZRS`, `StandardSSD_ZRS`, `Premium_ZRS`

**Attribute aliases**:
- region: `location`, `region`
- disk_type: `diskType`, `disk_type`, `sku`
- size_gb: `sizeGb`, `size_gb`, `diskSizeGb`
- currency: `currencyCode`, `currency` (default: USD)

**Size-to-tier mapping**: Ceiling match — `size_gb` maps to smallest tier >= that
size (e.g., 100 GB → P10/128 GiB tier). 14 tiers from 4 GiB to 32767 GiB.

**Live meter**: service `Storage`, product `Premium SSD Managed Disks`,
`Standard SSD Managed Disks`, or `Standard HDD Managed Disks`. The price row
is skuName `{tier} {LRS|ZRS}` and meterName `{tier} {LRS|ZRS} Disk`
(for example, `P10 LRS` / `P10 LRS Disk` at 19.71 USD per month). Disk Mount
and Disk Operations are separate meters. `armSkuName` is not the filter.

### Storage Account Cost Estimation

`GetProjectedCost` prices `storage/StorageAccount` (including Pulumi
`azure:storage/storageAccount:StorageAccount`) from product
`General Block Blob v2`. The SKU is `{Tier} {Redundancy}` (`Hot LRS`), or
tags `tier` / `access_tier` plus `redundancy`. The meter is that SKU, a
space, then `Data Stored`, unit `1 GB/Month`. Monthly cost is
`retailPrice * size_gb` (`capacity_gb` is an alias)
across marginal `tierMinimumUnits` bands. Transaction meters are not included. Each GB uses the band it falls
in. The first band is the list rate. It is not multiplied by 730. The query
leaves `ArmSkuName` empty. A missing meter is `NotFound` and names the tier
and redundancy.

`storage/BlobStorage` queries the same `General Block Blob v2` product with
skuName `{Tier} {Redundancy}` and uses the same marginal bands on meters
whose name contains `Data Stored`. A size that stays inside the first band
is `retailPrice * size_gb`. When `General Block Blob v2` has no Data Stored
row for that skuName in the region, the quote reads the legacy `Blob Storage`
product instead, and `billing_detail` says so. A SKU that neither product
sells is `NotFound` and names the SKU. The SKU is passed through as given:
it is not normalized, and the `tier`/`redundancy` tags are not read.

Product coverage, Retail Prices API, 2026-10-03:

- In `eastus`, the legacy product sells only LRS, GRS, and RA-GRS, each at the
  same price as `General Block Blob v2`. Only `General Block Blob v2` sells
  ZRS, GZRS, and RA-GZRS.
- In `israelcentral`, `General Block Blob v2` has no Hot or Cold GRS or RA-GRS
  rows. Those are priced from the legacy product (Hot GRS 100 GB is
  6.5494).
- In `southeastasia3`, `General Block Blob v2` charges about 25% more for Cold
  GRS and Cold RA-GRS than the legacy product (Cold GRS 0.010125 against
  0.0081 per GB). The quote uses the `General Block Blob v2` price, because
  that is what a general-purpose v2 account pays.

### App Service Plan Cost Estimation

`GetProjectedCost` prices `web/AppServicePlan`, including Pulumi
`azure:appservice/plan:Plan`. The query is the region plus service
`Azure App Service`, and `ArmSkuName` stays empty. The short SKU is matched
locally with spaces removed, case-insensitive. Linux is the default, from a
`productName` that contains Linux. Tag `os=Windows` selects a product whose
name does not contain Linux. Any other non-empty `os` value, including the
string Linux, is `InvalidArgument`. That rule is for the plugin tag `os`.
When `os` is empty, Pulumi `osType` `Linux` or `Windows` is accepted in any
case (see Real Pulumi SKU properties). The meter is `meterName` equal to the
SKU, or the SKU followed by a space and `App`, unit `1 Hour`. Stamp, SSL, Domain, and ASIP
meters are skipped. Monthly cost is `retailPrice * 730`. The breakdown key
is `compute`.

### Function App Cost Estimation

`GetProjectedCost` prices `web/FunctionApp`, including Pulumi
`azure:appservice/functionApp:FunctionApp`. The service name is `Functions`.
Classic Consumption (`Standard`, `Y1`, `Dynamic`, `Consumption`, an empty
SKU, or `pricing_model=consumption`) uses `Standard Execution Time`
(unit `1 GB Second`) and `Standard Total Executions` (unit `10`, so billable
executions are divided by 10). When a positive sibling exists, the zero row
is ignored. The free grant of 1,000,000 executions and 400,000 GB-seconds
is applied to this one resource before that divide. Consumption is a usage
total, so it is not multiplied by 730. Components are `executions` and
`gb_seconds`.

Premium uses `Premium vCPU Duration` and `Premium Memory Duration`. Each
component is count times `retailPrice` times 730, once. Keys are `vcpu` and
`memory`. A Function App SKU that matches an App Service plan SKU uses the
plan quote. `EP1` and Flex are `InvalidArgument`.

### AKS Cost Estimation

`GetProjectedCost` prices `containerservice/KubernetesCluster`, including
Pulumi `azure:containerservice/kubernetesCluster:KubernetesCluster`. The
query is the region plus service `Azure Kubernetes Service`. `ArmSkuName`
and `ProductName` stay empty.

Standard control plane uses meter `Standard Uptime SLA`, unit `1 Hour`,
and monthly `retailPrice * 730`. Tag `support=lts` uses
`Standard Long Term Support` instead. Tier `Premium` always uses
`Standard Long Term Support`, because long term support needs Premium. A
live query on 2026-10-03 returned that meter at 0.60 USD per hour. When no
tier is set, the cluster defaults to `Free` with a note in `billing_detail`
(an unknown tier placeholder in `Sku` or a tag stays `InvalidArgument`; one
inside `attributes` is dropped by the merge, so it reads as not set).
`GetActualCost` without `resource` does not default the tier, because its tags
carry no cluster inputs. The Free control plane
is 0 and the AKS price page is not queried for it unless `kubernetesVersion` is
set on a non-dry-run `GetProjectedCost` or `EstimateCost`. A live query on 2026-10-02
returned an open `FreeTierInfrastructureCost Uptime SLA` row at 0.05 USD per
hour, effective 2026-10-01. The published AKS pricing page and the Pricing
Calculator still show no Free-tier charge, so that meter is not billed, and
`billing_detail` says so. Node pools on a Free cluster are still priced.
Tier `Automatic` is `InvalidArgument`, including a native `sku.name` of
`Automatic` with `sku.tier` set.

When `kubernetesVersion` is set on an AKS cluster (read through `pulumiTag` from
attributes or tags on native `ManagedCluster`, classic `KubernetesCluster`, or
Terraform `azurerm_kubernetes_cluster`), non-dry-run `GetProjectedCost` and
`EstimateCost` report `support_lifecycle` (`internal/pricing/aks_lifecycle.go`):
product `azure-kubernetes-service`, `version` verbatim, `current_phase`
`UNSPECIFIED`, no dates or `as_of`, and two windows in order (`STANDARD` at the
declared monthly total, `EXTENDED` at `Standard Long Term Support` times 730
plus the same node pools, or equal to the quote total when already on `Premium`
or `Standard` with `support=lts`). `Standard` reuses its fetched AKS page;
`Free` performs one advisory AKS lookup without changing `expires_at` and leaves
`EXTENDED` `monthly_cost` unset on any lookup or row failure. Missing, unknown,
or invalid (>128-byte) versions, dry runs, `GetActualCost`, `GetPricingSpec`,
`Supports`, `DryRun`, and non-AKS resources leave `support_lifecycle` unset and
do not trigger the Free-tier query.

When any `node_pool_N_*` descriptor tag (`node_pool_1_sku`,
`node_pool_1_count`, optional `node_pool_1_name` defaulting to `pool_1`) is
present, those tags are the only pool source and each pool is one on-demand
VM quote multiplied by the count. Otherwise inline `agentPoolProfiles.<i>.*`
entries (from dotted tags or `attributes`) are read in numeric index order:
`vmSize` is priced through `quoteVM` with `osType` (`Windows` or `Linux`) and
`scaleSetPriority` (`Spot` or `Regular`), and the node count uses `count`
(`0` is valid), else `minCount` when `enableAutoScaling=true`, else `1` with
a note. A cluster `priority=Spot` tag is not copied onto the nodes. Truncated
dotted keys (`agentPoolProfiles incomplete`) and missing `vmSize` return
`InvalidArgument`. Components `control_plane` and `node_pool_<name>` sum to
the monthly cost, and `billing_detail` notes that standalone `AgentPool` and
`KubernetesClusterNodePool` resources are not included.

With neither source, `aksDefaultNodePool` reads `defaultNodePool` from classic
Pulumi (`defaultNodePool.vmSize`) or Terraform (`defaultNodePool.0.vmSize`,
because Terraform writes blocks as lists). It follows the same count rule with
`nodeCount` and `autoScalingEnabled` (`enableAutoScaling` in `azurerm` 3.x),
except that `0` means not set: Azure needs at least one node there, and
Terraform state writes `0` for unset numbers. `osSku` starting with `Windows`
selects the Windows meter, and the pool is never Spot. A `defaultNodePool` with
no usable `vmSize` is `InvalidArgument`, even when only the collapsed name
arrives, so the quote never leaves the nodes out silently.

### SQL Database Cost Estimation

`GetProjectedCost` prices `sql/Database`, including Pulumi
`azure:sql/database:Database`, `azure:mssql/database:Database`, and
`azure-native:sql:Database`, for General Purpose Gen5 provisioned compute,
storage, and SQL licence. The query is the region, service `SQL Database`, and
the product name. `ArmSkuName` stays empty. SKU `GP_Gen5_{n}` wins over tags.
`size_gb` is required, and `sizeGb` is accepted.

Compute uses sku `{n} vCore`, meter `vCore`, unit `1 Hour`, on product
`SQL Database Single/Elastic Pool General Purpose - Compute Gen5`. That
retail price already covers n vCores without the SQL licence. Monthly compute
is `retailPrice * 730`. The SKU named `vCore` is the 1-vCore unit row and is
not the match.

SQL licence (`internal/pricing/sqldb_license.go`) uses SKU `vCore`, meter
`vCore`, unit `1 Hour`, on product
`SQL Database Single/Elastic Pool General Purpose - SQL License`, priced per
vCore at region `Global` (0.099966 USD, verified 2026-12-22) or `US Gov`
(0.124957 USD) when the resource region starts with `usgov`, in the resource's
currency. When `licenseType` is empty, `LicenseIncluded` (any case), or the
Pulumi unknown placeholder, monthly licence is `retailPrice * vcores * 730` as
component `sql_license`, `unit_price` and `GetPricingSpec`'s `per_hour` rate
are `compute + license * vcores`, `billing_detail` says the SQL licence is
included, a missing licence row returns `NotFound` naming the licence, and
cache expiry is the earliest of all fetched pages. When `licenseType` is
`BasePrice` (any case), no licence query is sent, `sql_license` is omitted,
`unit_price` stays the compute rate alone, and `billing_detail` notes Azure
Hybrid Benefit (`the licence is already paid, so the SQL licence is not
included`). Any other `licenseType` returns `InvalidArgument` naming
`licenseType`.

Storage uses meter `General Purpose Data Stored`, unit `1 GB/Month`, on
product `SQL Database Single/Elastic Pool General Purpose - Storage`.
Monthly storage is `retailPrice * size_gb`.
`General Purpose Data Stored - Free` is not the overage.

Tag `zone_redundant=true` (or Pulumi `zoneRedundant=true`) adds meter
`Zone Redundancy vCore` to compute and bills storage on meter
`General Purpose Zone Redundancy Data Stored` instead of
`General Purpose Data Stored`. Zone storage replaces local storage; it is
not added on top (issue #77), and the SQL licence is billed once and not
duplicated for zone redundancy. Components are `compute`, `storage`,
`zone_redundancy_compute` when zone redundancy was requested, and `sql_license`
unless `licenseType=BasePrice`.

DTU, serverless, Business Critical, Hyperscale, and other hardware return
`Unimplemented` (including with `licenseType=BasePrice`, because Azure Hybrid
Benefit applies to provisioned vCore only). The message names the model and
`AZ-2.7`.

### Flexible Server Cost Estimation

`GetProjectedCost` prices `database/PostgreSQLFlexibleServer` (classic
`azure:postgresql/flexibleServer:FlexibleServer`, native
`azure-native:dbforpostgresql:Server`) and `database/MySQLFlexibleServer`
(classic `azure:mysql/flexibleServer:FlexibleServer`, native
`azure-native:dbformysql:Server`) in one service query per region
(`Azure Database for PostgreSQL` or `Azure Database for MySQL`). Sizes accept
classic tier-prefixed `skuName` (`B_Standard_B1ms`, `GP_Standard_D4ds_v5`,
`MO_Standard_E4ds_v5`) and native `sku.name` plus `sku.tier` (`Burstable`,
`GeneralPurpose`, `MemoryOptimized`); tier and family must agree (`B`
Burstable, `D`/`DC` General Purpose, `E`/`EC`/`M` Memory Optimized). Compute
matches open `Consumption` `1 Hour` rows whose product starts with
`Azure Database for PostgreSQL Flex` or `Azure Database for MySQL Flex`
(whole-word series match plus MySQL `Ddsv4`/`Edsv4` product exceptions,
confidential `DC`/`EC` isolated to confidential products, Burstable BS matched
by size name ignoring `Basic`), preferring whole-size rows (never multiplied)
over per-vCore rows (`1 vCore`/`vCore` times vCores). Storage reads
`storage.storageSizeGB`, `storage.sizeGb`, `storageMb / 1024`, `size_gb`,
`sizeGb`, or collapsed `storage` (`Premium_LRS` only; `PremiumV2_LRS` and
`UltraSSD_LRS` are `InvalidArgument`) and bills `Storage` / `Storage Data
Stored` (`1 GB/Month`). `highAvailability.mode` `SameZone` or `ZoneRedundant`
adds `high_availability = compute + storage` (Burstable + HA is
`InvalidArgument`). FOCUS uses `Azure DB for PostgreSQL` and `Azure DB for
MySQL` under Database / `Relational Databases`. Near-miss tokens (Single Server
and child Database tokens) stay `Unimplemented`.

### Redis and Container Registry Cost Estimation

`GetProjectedCost` prices `cache/Redis` (`azure:redis/cache:Cache`,
`azure-native:cache:Redis`, `azure-native:redis:Redis`), `cache/ManagedRedis`
(`azure:managedredis/managedRedis:ManagedRedis`,
`azure-native:cache:RedisEnterprise`,
`azure-native:redisenterprise:RedisEnterprise`), and
`containerregistry/Registry` (`azure:containerservice/registry:Registry`,
`azure-native:containerregistry:Registry`) in the resource's region only (no
Global fallback) using `selectExactMeter`.

- **Azure Cache for Redis**: service `Redis Cache`, products
  `Azure Redis Cache Basic|Standard|Premium`, meter `{size} Cache` (`1 Hour`).
  Accepts classic `skuName` + optional `family` (`C`/`P`) + `capacity` (0–6 for
  `C`, 1–5 for `P`), native `sku.*`, and full sizes (`Standard_C1`,
  `Standard C1`, `P1`). Bare `C*` is `InvalidArgument`. Premium `shardCount`
  (0 or missing = 1, max 30) multiplies pairs; `replicasPerPrimary` or
  `replicasPerMaster` (0 or missing = 1, max 3; Terraform state holds 0) above 1 adds `(N-1)` times
  `{size} Cache Instance` per shard as `additional_replicas`. `GetPricingSpec`
  is `per_hour` at the running rate so `rate * 730` equals monthly cost.
- **Azure Managed Redis**: service `Redis Cache`, products
  `Azure Managed Redis - Balanced|Memory Optimized|Compute Optimized|Flash Optimized`,
  meter `{size} Cache Instance` (`1 Hour`). Refuses `Enterprise_E*` and
  `EnterpriseFlash_F*` as `InvalidArgument`, ignores `sku.capacity`, and prices
  2 nodes by default (`compute` and `high_availability`) or 1 node when
  `highAvailabilityEnabled=false` or `highAvailability=Disabled`.
  `GetPricingSpec` is `per_hour` at the running node rate.
- **Azure Container Registry**: service and product `Container Registry`, tiers
  `Basic`, `Standard`, `Premium`, meter `{Tier} Registry Unit` (`1/Day`), scaled
  by unrounded `estimation.DaysPerMonth` (`730/24`). Optional `size_gb` /
  `sizeGb` charges overage above included storage (Basic 10 GB, Standard 100 GB,
  Premium 500 GB) on `Data Stored` (`1 GB/Month`). `GetPricingSpec` is
  `per_day` / `day` (winning over storage) with `size_gb` in `metric_hints`.
  FOCUS maps single-meter registries to `Units/Day` (`hours / 24`) under
  `Azure Container Registry` / Compute / `Containers`, and both Redis types to
  `Azure Cache for Redis` / Database / `Caching`. Near-miss child tokens stay
  `Unimplemented`.

### Provisioned AI Model Deployment Cost Estimation

`GetProjectedCost` prices `cognitiveservices/Deployment` (classic
`azure:cognitive/deployment:Deployment`, native
`azure-native:cognitiveservices:Deployment`) under service `Foundry Models`,
querying by `ServiceName`, `ProductName`, and `SkuName` in one page. It accepts
`GlobalProvisionedManaged` (`Provisioned Managed Global`),
`DataZoneProvisionedManaged` (`Provisioned Managed Data Zone`), and
`ProvisionedManaged` (`Provisioned Managed Regional`), positive integer
`sku.capacity` / `capacity` up to `1,000,000`, and dotted `model.format` /
`properties.model.format` (`OpenAI`, `DeepSeek`, `Meta`, `Mistral AI`, `xAI`,
and `Microsoft` with `MAI-*` `model.name`). Pay-per-token tiers (`Standard`,
`GlobalStandard`, `DataZoneStandard`, `GlobalBatch`, `DataZoneBatch`,
`DeveloperTier`) and unlisted providers return `InvalidArgument`. Because a
deployment has no Pulumi `location`, `GlobalProvisionedManaged` queries without
a region when omitted (pricing if all matching rows share price and currency,
else `InvalidArgument` asking for a region), whereas data zone and regional
deployments require a region and fail without an HTTP call starting with
`missing required fields: region`. Monthly cost is `units * rate * 730` under
component `provisioned_units`, `GetPricingSpec` reports `per_hour` / `hour` at
`units * rate` with hint `sku.capacity`, and FOCUS classifies under
`Azure AI Services` / AI and Machine Learning / `AI Platforms` using
`Units/Hour` (`hours * units`, meter unit price) for `provisioned_units` only
(Cosmos DB and Application Gateway `1/Hour` records stay `Hours` with unit
price 0). Near-miss tokens (`Account`, `AIServices`, `CommitmentPlan`,
`OnlineDeployment`, `EndpointDeployment`) stay `Unimplemented`.

### Cosmos DB Cost Estimation

`GetProjectedCost` prices `cosmosdb/Account`, including Pulumi
`azure:cosmosdb/account:Account`. The query is the region plus service
`Azure Cosmos DB`. `ArmSkuName` stays empty. Manual provisioned is the
default. Tags `ru_per_second` (or `rus`) are required. `size_gb` is
optional: when it is omitted there is no storage component and no storage
meter is required. A present `size_gb` must be greater than 0 and uses the
storage meter.

Manual RU uses sku `RUs`, meter `100 RU/s`, unit `1/Hour`. Monthly RU cost
is `(ru_per_second / the leading integer in the meter name) * retailPrice * 730`.
Storage uses meter `Data Stored`, unit `1 GB/Month`, and monthly
`retailPrice * size_gb`. Tag `multi_master=true` uses sku `mRUs` for both
meters.

`pricing_model=serverless` uses meter `1M RUs`, unit `1M`. Monthly cost is
`(request_units / 1000000) * retailPrice`. There is no storage component.
A live query on 2026-10-01 returned that meter only. The quote
note says that product publishes no storage meter.
`pricing_model=autoscale` matches a meter that ends with `100 RUs` on
product `Azure Cosmos DB autoscale`, then applies the same `/ 100 * 730`
rule. When `size_gb` is set, storage uses the `Data Stored` row on product
`Azure Cosmos DB autoscale` when one exists, otherwise the provisioned
`Data Stored` row. sku `Free`, `Free Tier`, and `RUm` are not selected. Components are
`ru` and, when storage was requested, `storage`.

### Load Balancer Cost Estimation

`GetProjectedCost` prices `network/LoadBalancer`, including classic
`azure:lb/loadBalancer:LoadBalancer` and
`azure-native:network/loadBalancer:LoadBalancer` and
`azure-native:network:LoadBalancer`. The service is
`Load Balancer`. `ArmSkuName` stays empty. An empty name means `Standard`.
The query uses the resource region, then price region `Global` when that
page has no included-rules meter. A live query on 2026-10-01 returned no
rows for one public region and, at `Global`, meter
`Standard Included LB Rules and Outbound Rules` at 0.025 USD per hour.
Monthly cost for that meter is `retailPrice * 730`. Omitted `rule_count`
uses it once, which covers up to 5 load-balancing and outbound rules.
`rule_count` 0 has no hourly charge. A higher count adds meter
`Standard Overage LB Rules and Outbound Rules`. `data_processed_gb` adds
meter `Standard Data Processed` only when set. Inbound NAT rules are not
counted. Gateway and cross-region meters are `InvalidArgument`.

### Fixed-Fee Networking Cost Estimation

`GetProjectedCost` prices `network/NatGateway` (classic
`azure:network/natGateway:NatGateway`, native
`azure-native:network:NatGateway`), `network/PublicIPAddress` (classic
`azure:network/publicIp:PublicIp`, native
`azure-native:network:PublicIPAddress`), `network/ApplicationGateway` (classic
`azure:network/applicationGateway:ApplicationGateway`, native
`azure-native:network:ApplicationGateway`), `network/AzureFirewall` (classic
`azure:network/firewall:Firewall`, native `azure-native:network:AzureFirewall`),
`network/BastionHost` (classic `azure:compute/bastionHost:BastionHost`, native
`azure-native:network:BastionHost`), and `network/VirtualNetworkGateway`
(classic `azure:network/virtualNetworkGateway:VirtualNetworkGateway`, native
`azure-native:network:VirtualNetworkGateway`) using the shared
regional-then-Global lookup (`fetchRegionalOrGlobal`) and exact Consumption
meter selector (`selectExactMeter`). NAT Gateway queries service and product
`NAT Gateway`, defaults SKU (`skuName`, `sku.name`) to `Standard`, bills
`Standard Gateway` (`1 Hour`, * 730) plus optional `data_processed_gb`
(`dataProcessedGb`) on `Standard Data Processed` (`1 GB`), and rejects
`StandardV2` as `InvalidArgument`. Public IP queries service `Virtual Network`,
product `IP Addresses`, assumes `Standard` when SKU is omitted (and says so in
`billing_detail`), selects `Standard`/`Global`/`Basic` IPv4 Static or Dynamic
meters (`Basic` defaults to `Dynamic`), ignores `- Free` and `Public IP Prefix`
decoys, and rejects `Standard`+`Dynamic`, `Basic`+`Global`, `IPv6`, and
`StandardV2` as `InvalidArgument`. Application Gateway v2 queries service
`Application Gateway` and the v2 product for `Standard_v2`, `WAF_v2`, or
`Basic` (`1/Hour`), bills fixed cost plus 10 reserved capacity units per
instance from `autoscaleConfiguration.minCapacity` (0 is valid) or
`sku.capacity` (fixed only if neither is set; `maxCapacity` ignored), and
rejects retired v1 SKUs as `InvalidArgument`. Azure Firewall queries service
and product `Azure Firewall`, requires tier (`Basic`, `Standard`, `Premium`),
defaults placement (`AZFW_VNet`, `AZFW_Hub`) to `AZFW_VNet` (note `Standard`
Hub SKU is `Standard Secure Virtual Hub`), bills deployment (`1 Hour`) plus
optional `data_processed_gb` (`1 GB`), and leaves prescaling capacity units out.
Azure Bastion queries service and product `Azure Bastion` (`1 Hour`), assumes
`Basic` when SKU is omitted on canonical/classic tokens (required on native),
quotes `Developer` at 0 without HTTP (like AKS Free), bills `scaleUnits` above
2 (allowed 2-50; `Basic`/`Developer` allow only 2) on Additional Gateway, and
leaves data transfer out. VPN Gateway queries service and product `VPN Gateway`
(`1 Hour`), prices `Basic`, `VpnGw1`-`VpnGw5`, and `VpnGw1AZ`-`VpnGw5AZ`
(`VpnGw4AZ`/`VpnGw5AZ` regional only), rejects ExpressRoute, `LocalGateway`,
ExpressRoute SKUs, and retired `Standard`/`HighPerformance` as
`InvalidArgument`, ignores `activeActive`, and leaves extra tunnels, P2S
connections, data transfer, and public IPs out. Near-miss tokens
(`publicIpPrefix`, `PublicIPPrefix`, `natGatewayPublicIpAssociation`,
`subnetNatGatewayAssociation`, `firewallPolicy`, `FirewallPolicy`,
`virtualNetworkGatewayConnection`, `localNetworkGateway`,
`expressRouteGateway`, `vpnGateway`, `VpnGateway`) stay `Unimplemented`.

### Other cost RPCs

`DryRun` validates a descriptor and does not call Azure. A known type with
missing fields is supported and not configuration-valid. An unknown type is
not supported, and the RPC still returns a response. The OData filter is
logged, not returned. Field mappings start unsupported, and only a field a
successful `GetProjectedCost` fills is marked supported. An empty provider is
taken from the type token: `azure-native:`, `azure:`, or a bare canonical type
such as `compute/VirtualMachine` all give the cloud `azure`; the package stays
in the resource type and only selects property names. Another cloud's
token stays unsupported. `finfocus plugin inspect <plugin> <type>` sends only
the type, so it now gets the field mappings and `configuration_errors` naming
the required fields (for example `missing required fields: region, sku`).
DryRun reports identity fields only (region, SKU, tier). It does not name
usage inputs such as `size_gb` or `ru_per_second`; `GetPricingSpec`
`metric_hints` list those. `Supports` and the cost calls still require the
provider, which core always sends there.

`GetPricingSpec` calls the same quote as `GetProjectedCost` and returns one
`PricingSpec` for that resource. It is not a catalog list. FinFocus core shows
it in the `cost estimate` view and uses it for `--pricing-spec-fallback`.
Core's `--pricing-spec-fallback` turns billing modes `per_hour` (rate times
730), `per_gb_month` (rate times GB), and `per_month` (flat) into a monthly
total. The rates below have no core equivalent, so each uses a precise SDK
mode and a unit core does not read. The fallback skips such a spec rather than
price it wrongly; the `cost estimate` view still shows its rate and mode:

| Rate | Mode | Unit |
| --- | --- | --- |
| Cosmos provisioned or autoscale block | `per_ru` | `100 RU/s per hour` |
| Cosmos serverless | `per_ru` | `1M RU` |
| Functions Consumption | `per_second` | `GB-second` |
| Functions Premium | `per_vcpu_hour` | `vCPU-hour` |
| Load Balancer with `rule_count=0` and data processed | `per_data_transfer_gb` | `GB processed` |
| Any other meter | `not_implemented` | the meter unit |

`assumptions` say what the rate covers (730 hours, one on-demand or Spot
instance or worker, the first storage band, the Functions free grant, and for a
Load Balancer with `rule_count=0` that there is no hourly rules charge).
`metric_hints` list the selected meters, then the usage inputs the quote reads:
`size_gb`, `ru_per_second`, `request_units`, `executions`, `gb_seconds`,
`vcpu_count`, `memory_gib`, `workerCount`, `instances`, `rule_count`,
`data_processed_gb`, and `agentPoolProfiles.N.count` (or `node_pool_N_count`
when `node_pool_N_*` override tags are used, or `defaultNodePool.nodeCount`
when `defaultNodePool` is priced).

When the only missing fields are usage inputs that do not change the rate,
`GetPricingSpec` quotes with a neutral value and returns the unit rate with an
assumption naming them. This applies only where the resulting mode is one core
does not multiply: Cosmos `ru_per_second` and `request_units`, and the
Functions usage tags. Storage, blob, and SQL rates are `per_gb_month` or
`per_hour`, which the fallback would turn into a monthly total, so a missing
`size_gb` stays `InvalidArgument` for them. A missing region, SKU, or tier is
still `InvalidArgument`, and so is a managed disk's `size_gb`, which picks the
tier. `GetProjectedCost` is unchanged.

Issue #44 asked for a type catalog, field requirements, auto-complete, and
marketplace data. FinFocus core reads none of those, so no spec change is
needed. The discovery core does read is the capability list, `plugin inspect`
through DryRun, and the per-resource `GetPricingSpec` described in this section.

`GetActualCost` is the projected monthly cost times `hours / 730`. The
default window is 730 hours. The resource is `GetActualCostRequest.resource`
when set, and otherwise the request tags (see Descriptor attributes). The source string carries
`azure-retail-prices[confidence:HIGH|MEDIUM|LOW]`. A FOCUS record is built
when a billing account id is available. `GetActualCostRequest.billing_account_id`
wins. An empty request id uses `SetBillingAccountID`, which the process sets
from `FINFOCUS_BILLING_ACCOUNT_ID`. Dry run ignores the request id. An empty
id logs the validation error and leaves `FocusRecord` nil. No id is invented.

The record follows FOCUS 1.3. The service, host, provider, publisher, and
invoice issuer names are `Microsoft`, and `billing_account_name` is the id.
`Microsoft` is the right invoice issuer for direct EA and MCA customers; a CSP
customer's issuer is the partner. Contracted cost equals list cost.

A quote billed by one positive meter, whose monthly total is that price times
its count, uses the meter's unit from finops-toolkit PricingUnits.csv:
`1 Hour` and `1 Hours` are `Hours`, `1/Hour` is `Units/Hour` (for provisioned
AI deployments only), `1/Day` is `Units/Day`, `1/Month` is `Units/Month`, and `1 Month`
is `Months`. The quantity is counted (window hours times instances or units, window days, or window
months), not divided out of the cost, so 24 hours is exactly 24. Every other
quote uses window `Hours` with both unit prices unset. `usage_amount` stays
window hours, while a scale set's FOCUS consumed quantity is instance-hours.

ServiceName, category, and subcategory follow finops-toolkit Services.csv by
resource type, not the Retail API service: disks are Virtual Machines /
Compute / Virtual Machines, scale sets are Virtual Machine Scale Sets, storage
is Storage Accounts, and SQL is Azure SQL Database. App Service plans, and a
Function App on a plan SKU, are Web / Application Platforms in FOCUS 1.3, but
`FocusServiceCategory` has no Web value. Following finfocus-spec
`specs/009-focus-1-2-integration` (an unlisted category maps to Other, with the
raw value in extended columns), they are Azure App Service / Other /
Other (Other), the only FOCUS 1.3 subcategory under Other, plus
`x_ServiceCategory=Web` and `x_ServiceSubcategory=Application Platforms`.
finfocus core does not read the category today. finfocus-spec#612, which would
have added the missing enum values, was closed as not planned, so the two `x_`
columns are the lasting carrier of the FOCUS values, not a stopgap.
The SDK logs two one-time deprecation
warnings for the provider and publisher columns. `docs/focus-mapping.md` lists
each column.

`estimation.SavingsFraction` returns `(onDemand-other)/onDemand` with no
rounding. `PriceItem.SavingsPlan` keeps the nested `savingsPlan` array when
a preview Consumption body includes it. `priceType eq 'SavingsPlan'` does
not return those rows. `ReservationHourly` treats a Reservation
`retailPrice` as the term total and divides by 8760 or 26280. A VM
`GetProjectedCost` or `EstimateCost` adds Consumption, Spot, Savings Plan,
and Reservation rows to `price_options`. The selected monthly cost does not
include them. Projected `savings_fraction` compares unit prices. Estimate
compares monthly costs. The fraction is 0 when the selected price is 0.
The preview query sends `api-version=2023-01-01-preview`. Reservation sends
`priceType eq 'Reservation'`. A failed extra query is omitted.

`SortRegionPrices` orders Linux on-demand VM rows. A miss is `Found: false`
and a zero price that is not a cost. A VM quote calls it on the regionless
Consumption page and returns the other regions on `region_prices`. The
requested region stays the parent price. A region with no selected row is
omitted. A Spot quote uses the Linux Spot row for those other regions.

Carbon is findings only, in `docs/findings/carbon.md`. No estimator is wired.

### Manifest files

`manifest.json` and `manifest.yaml` are generated. Their
`supported_resources["azure"]` lists `SupportedResourceTypes()` (the twenty-two
retail-priced types plus the ten zero-cost types) and `specBillingModes()`,
the modes `specRate` returns (`zero_cost` is omitted from `specBillingModes()`
because `registry.IsValidManifestBillingMode` in `finfocus-spec` v0.8.8
rejects it). The version is
`pluginVersion`, the same constant `GetPluginInfo` reports.
`TestExpectedManifest_CommittedFiles_MatchExpected` fails when a type is added
without regenerating:

```bash
go test ./internal/pricing -run TestExpectedManifest_CommittedFiles -update-manifest
```

Pass the flag to `./internal/pricing` only.

Renovate cannot run that command, so `.github/workflows/renovate-manifests.yml`
does it on `renovate/*` pull requests that change `go.mod` and pushes the result
to the branch. The job that runs the updated dependencies has a read-only token;
a second job, which runs no pull request code, commits the two files. It pushes
with `RELEASE_PLEASE_TOKEN`, because a `GITHUB_TOKEN` push starts no CI.
`gitIgnoredAuthors` in `renovate.json` lets Renovate keep updating a branch that
holds that commit. The workflow does not update spec versions named in the docs.

The files are the canonical form `pluginsdk.SaveManifest` writes from
`finfocus-spec` v0.7.2 and later: snake case keys, the installation method as `binary`,
keys sorted, and the same bytes for the same manifest. The test compares the
committed bytes with `pluginsdk.MarshalManifestJSON` and
`MarshalManifestYAML`, and runs `registry.ValidatePluginManifest` on
`manifest.json` as written. `ValidatePluginManifest` reads JSON only;
`manifest.yaml` is covered by its byte equality with `MarshalManifestYAML`.

`capabilities` is `PluginCapabilities()` under
`registry.ManifestCapabilityName` (`projected_costs`, `actual_costs`,
`pricing_spec`, `estimate_cost`, `dry_run`, `resolve_resource_types`,
`recommendations`), then
`caching`, which has no protocol capability. The legacy manifest names
`cost_projection`, `cost_retrieval`, and `pricing_specs` are not listed because
they repeat the protocol names. `actual_costs` is a list-price projection times
`hours / 730`, not billed spend.

`service_definition.methods` lists the ten `CostSourceService` methods
`Calculator` serves: `Name`, `Supports`, `GetProjectedCost`, `GetActualCost`,
`GetPricingSpec`, `EstimateCost`, `GetPluginInfo`, `DryRun`,
`ResolveResourceTypes`, and `GetRecommendations`.
`TestExpectedManifest_Methods_MatchServedRPCs` calls every RPC in
`registry.AllServiceMethods()` on `Calculator`. An RPC counts as unimplemented
only when it returns the generated stub error (`method X not implemented`),
because served RPCs also answer `Unimplemented` for an unsupported resource
type. The test fails when a listed RPC returns the stub or an unlisted one does
not. `pluginsdk.Server` answers `BatchCost` itself by falling back to
`GetProjectedCost` per resource; it is not listed, matching the capabilities
`GetPluginInfo` advertises, so core does not route it here.

Terraform `azurerm_*` resolution lives in `pkg/typeregistry`, served under
`SOURCE_FORMAT_TERRAFORM` with a 24-hour `expires_at` hint. The README lists the
types. `azurerm_storage_account`, `azurerm_cosmosdb_account`,
`azurerm_mssql_database`, and regional or data zone
`azurerm_cognitive_deployment` resolve but lack an input to be priced.
`TestTerraformMappings_SupportedTypes_HaveEntryOrReason` fails when a type in
`SupportedResourceTypes()` has no Terraform entry and no listed reason.
`TestResolveResourceTypes_AllMappedTokens_RecognizedByClassifier` checks that
every mapped token is priced or zero-cost, and
`TestGetProjectedCost_RealTerraformPlan_MatchesRetailPrices` prices a real plan
(`internal/pricing/testdata/terraform-real`) that must hold every mapped type.
`TestGetProjectedCost_TerraformState_MatchesRetailPrices` does the same for
`state/<type>.tfstate`. `scripts/gen-terraform-fixtures.sh` writes both by
running the real `azurerm` provider against the floci-az emulator, as FinFocus
core does with `moto` for AWS. The types in the script's `PLAN_ONLY` get their
state file from the plan, because floci-az lacks them (scale sets, Managed Redis)
or drops a priced setting (PostgreSQL, Redis). No fixture comes from real Azure.

Terraform sends an unset nested block as `[]`, where Pulumi omits it. Core
collapses it to an empty tag, or to `name:[]` inside a parent object, so check
that a block has content, not that its key exists (`hasBlockTag`). An unknown
value makes core drop the enclosing block, so a plan fixture can hide such a bug.
Core does name each dropped block, in the attribute `terraform:unknownProperties`
(camel-cased paths, no list indexes). `terraformUnknown` reads it, and a cluster
whose `defaultNodePool` is listed is `InvalidArgument`, not a price without nodes.
MySQL without `iops` fails naming `size_gb`. State gives the full price for both.
Checked with core `main` after v0.5.18 on 2026-12-27. Sending the known values
needs a change in core (`rshade/finfocus#2693`). When a block is optional and
changes the price, check `terraformUnknown` before pricing without it.

Per-type input fields have no manifest field, and core reads none. DryRun
`configuration_errors` name the identity fields, and `GetPricingSpec`
`metric_hints` name the usage inputs.

Core reads neither file today. The `goreleaser` archive does not include them,
and core's flat `registry.Manifest` struct cannot parse the old layout or the
new one.

## Environment Variables

<!-- markdownlint-disable MD013 -->

| Variable | Default | Description |
| --- | --- | --- |
| `FINFOCUS_PLUGIN_PORT` | 0 (ephemeral) | gRPC listen port |
| `FINFOCUS_LOG_LEVEL` | info | Log level (debug, info, warn, error) |
| `FINFOCUS_CACHE_TTL` | 24h | Cache TTL duration (e.g., "10s", "1h", "0s" to disable). Empty price pages are cached for at most one hour, or this TTL when shorter |
| `SKIP_INTEGRATION` | (unset) | Set to "true" to skip integration tests |
| `FINFOCUS_BILLING_ACCOUNT_ID` | (unset) | FOCUS billing account id used when the request id is empty. Empty leaves the actual-cost record unset |
| `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` | off | Optional AKS support policy rule (`off`, `advisory`, or `mandatory`; trimmed, any case). Invalid values fail startup before `PORT=` |
| `FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS` | 90 | Upgrade horizon in whole UTC days (`0`–`36500`) for `azure-aks-support`. Read and validated only when the support policy is enabled |

<!-- markdownlint-enable MD013 -->

## Cached Azure Client (`internal/azureclient/cache.go`)

`CachedClient` wraps `azureclient.Client` with a thread-safe in-memory cache:

```go
cacheConfig := azureclient.DefaultCacheConfig()
cacheConfig.MaxSize = 1000
cacheConfig.TTL = 24 * time.Hour
cacheConfig.ExpiresAtTTL = 4 * time.Hour
cacheConfig.Logger = logger

cachedClient, err := azureclient.NewCachedClient(client, cacheConfig)
if err != nil {
    return err
}
defer cachedClient.Close()

result, err := cachedClient.GetPrices(ctx, query)
// result.Items: Azure price rows
// result.ExpiresAt: caller-facing cache hint for projected/actual cost responses
```

Cache behavior:
- Key normalization: `CacheKey(query)` => `region|armsku|skuname|product|service|currency` (lowercase, trimmed). `type=` and `api=` are appended only when `PriceType` or `APIVersion` is set.
- L1 cache: in-process LRU+TTL (default 1000 entries, 24h TTL)
- L2 hint: `CachedResult.ExpiresAt` (default 4h) propagated to gRPC projected/actual cost responses
- TTL override: `FINFOCUS_CACHE_TTL` env var parsed in `main.go` (e.g., "10s", "1h", "0s" to disable)
- Eviction logging: debug-level structured logs with `cache_key`,
  `eviction_reason` ("lru" or "expired"), and `negative`. Cache hit logs
  also carry `negative`
- Failed responses are never cached: HTTP 404, 429, 5xx, request failures,
  invalid bodies, and the pagination limit are re-requested
- A 200 body is a price page only when it has an `Items` JSON array. Azure's
  empty answer is `{"Items":[],"NextPageLink":null,"Count":0,...}`. A body
  without that array (`{}`, `null`, `"Items":null`, or an `{"Error":...}`
  envelope) is `ErrInvalidResponse` and is not cached
- An HTTP 200 price page with zero rows is cached as a negative entry. A
  later lookup counts as a hit and returns `ErrNotFound` with query context,
  without calling Azure. A VM quote's Reservation query is empty for sizes
  such as `Standard_B1s`, so this saves one request per quote
- Negative entries expire after `CacheConfig.NegativeTTL` (default one
  hour, capped at the L1 TTL), not the 24-hour TTL. A SKU that Azure
  publishes after an empty answer stays invisible until that entry expires
  or the process restarts. Negative entries share the LRU slots with real
  price pages
- Stats: `cachedClient.Stats().Hits.Load()` / `cachedClient.Stats().Misses.Load()`

## VM recommendations

`Calculator.GetRecommendations` (`internal/pricing/recommendations.go`)
implements `pluginsdk.RecommendationsProvider`, is always on, and is advertised
as `PLUGIN_CAPABILITY_RECOMMENDATIONS` last in `PluginCapabilities()` (preserved
by `SupportPolicyPlugin`). It evaluates virtual machines and VM scale sets
(`classifyResource == kindVM`) from `target_resources` (max 100, each merged
through `withAttributeTags` without logging `attributes`):

- `generation_upgrade` (`COST` / `MODIFY`): 64 exact older-to-v5 AMD size pairs
  in `internal/pricing/vm_recommendations_data.go`, priced live through
  `fetchVMPrice` (shared with `quoteVM` without `vmAdvisories`), requiring at
  least 3 percent hourly savings (`minGenerationUpgradeSavingsFraction = 0.03`),
  respecting `vmOSWindows`, `vmHybridLicense`, and `vmInstanceCount`, and
  skipping Spot VMs, `_Promo`, count 0, missing region/size, or a nil cache.
  The first failed lookup (not `NotFound`) ends lookups for that request, and
  all lookups share a one-minute budget, because core allows two minutes per
  page and retirement warnings need no price. Only the caller's own context
  ends the RPC: an HTTP client timeout also maps to `DeadlineExceeded`.
- `series_retirement` (`RELIABILITY` / `MIGRATE`): static retirement calendar
  (read 2026-12-25) and size-to-series parser (`parseVMSeries`), making zero
  HTTP calls and assigning UTC priority from `Calculator.now` (`CRITICAL`
  retired, `HIGH` <= 365 days, `MEDIUM` <= 730 days, else `LOW`).
  `commercialOnly` series give no warning in Government, 21Vianet, or sovereign
  regions (`isCommercialRegion`).
- All warnings come before all upgrades. Lookups can stop early, and page tokens
  are offsets, so a list cut short anywhere but its end would repeat or drop
  items on the next page.
- Deterministic IDs (`azure-public-` + 32 hex chars of SHA-256 over kind,
  resource ID, region, current size, and target) are deduplicated first-wins
  before `ApplyRecommendationFilter`, `ApplyRecommendationVisibility`,
  `SortRecommendations` (when `sort_by` is set), `PaginateRecommendations`, and
  `CalculateRecommendationSummary` for the returned page.

## Bicep & ARM Template Parsing (`pkg/bicepparse`)

`Calculator` implements `pluginsdk.CostParseProvider` (`internal/pricing/parse.go`)
backed by the exported, standalone `pkg/bicepparse` package (zero `internal/*`
imports, zero new external Go modules). It advertises
`PLUGIN_CAPABILITY_COST_PARSE` with `parse_formats=bicep,arm`,
`parse_input_modes=content,path`, and `parse_max_input_bytes=1048576` in
`PluginInfo()` and `ServeConfig.PluginInfo` (inherited by `SupportPolicyPlugin`).

- `bicep`: `.bicep` and `.bicepparam` files, including local relative module
  expansion within `root_path` (with cycle and depth caps, root-entrypoint
  deduplication, and `module_skipped` warnings for `br:`/`ts:` registry modules).
- `arm`: ARM JSON deployment templates (array and `languageVersion: "2.0"`
  symbolic-name forms) and `*.parameters.json` files, with JSON comment
  stripping and `nested_deployment_skipped` warnings for `templateLink` entries.
- Options allowlist: `options.location` (for `resourceGroup().location` and
  `deployment().location`) and `options.parameters` (scalar overrides over
  parameter files and defaults).
- `ARMMappings()` exports the 32 `Microsoft.*` to `azure-native:` (and
  conditional Function App) mappings. Attributes are never logged, and neither
  is a parse error, whose text can quote the template.
- `armTypes()` (`mappings.go`) is the one table of types. A new type goes there,
  with `zeroCost` or `inlineField` when they apply, plus a resource in both
  `testdata/bicep-arm/main.*` fixtures and an entry in
  `TestBicepAndARMFixtures_EveryMappedType_PricedOrNamesMissingInput`.
- An unresolved value stays unknown and is never replaced by a default, `0`, or
  one instance without a warning. `unknownValue` marks it inside lists,
  objects, and parameter overrides. `COMPATIBILITY.md` lists the warning codes.
- `unknown_properties` cannot name a list element, so a list whose objects have
  an unknown member is kept and gets `property_unresolved`. Dropping it would
  hide priced data, such as every node of an AKS `agentPoolProfiles`.
- The ARM resource `type` and `apiVersion` stay out of attributes. The VPN
  gateway estimator reads `type` as the gateway type and refused every ARM
  template gateway while it was there. Empty objects stay in, because
  `windowsConfiguration: {}` marks a Windows guest. Cloud tags go only in
  `attributes.tags`: descriptor tags are pricing inputs.

## AKS Support Policy Calendar

When `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` is `advisory` or `mandatory`,
`cmd/finfocus-plugin-azure-public/main.go` wraps `Calculator` in
`pricing.SupportPolicyPlugin` (`internal/pricing/support_policy.go`) so
`pluginsdk.Serve` registers `PolicySourceService` and advertises
`PLUGIN_CAPABILITY_POLICY_SOURCE`. When `off` (default), `Calculator` is served
directly so `PolicySourceService` stays `Unimplemented` and manifests and
`PluginCapabilities()` stay unchanged.

Updating the calendar (`internal/pricing/aks_calendar.go`) when Microsoft
publishes a new AKS minor version end date:

1. Check Microsoft's Supported Kubernetes versions in AKS page
   (`https://learn.microsoft.com/azure/aks/supported-kubernetes-versions`).
2. Add the minor version row to `aksSupportCalendar` in
   `internal/pricing/aks_calendar.go` using the last calendar day of a
   published month (or the exact day when given) in UTC, and update the read
   date in the doc comment. Leave TBD versions without a published date out of
   the table.
3. Update the expected table in
   `TestAKSCalendar_RowsAndBoundaries_MatchPublishedDates` in
   `internal/pricing/support_policy_test.go` and run `go test -race ./...`.

## Meter Drift Check (`internal/meterdrift`, `cmd/meter-drift`)

Every new priced estimator (or branch selecting a different meter) needs a case
in `internal/meterdrift/cases.go`. `TestCases_SupportedResourceTypes_AllCoveredOrZeroCost`
fails if a non-zero-cost type in `pricing.SupportedResourceTypes()` has no case,
and `TestCases_ExactMeters_QuoteSucceedsAndEveryMeterIsNecessary` verifies every
listed meter is necessary for its quote.

`cmd/meter-drift` logs JSON to stderr with zerolog, writes a deterministic
Markdown report to stdout or `-report`, and uses these exit codes:

- `0`: all checks `ok`
- `1`: drift detected (`missing` or `duplicate`, even if some checks were also `inconclusive`)
- `2`: only `inconclusive` (rate limit, outage, invalid response after retries, or timeout)
- `3`: usage or internal error

`cmd/meter-drift` is not built by `make build` or `.goreleaser.yaml`.

## Zerolog

 The constant already exists in finfocus-spec at sdk/go/pluginsdk/logging.go:24-25:

  // TraceIDMetadataKey is the gRPC metadata header for trace ID propagation.
  const TraceIDMetadataKey = "x-finfocus-trace-id"

  Along with:
  - TracingUnaryServerInterceptor() - server-side interceptor
  - TraceIDFromContext(ctx) - context extraction
  - ContextWithTraceID(ctx, traceID) - context storage
