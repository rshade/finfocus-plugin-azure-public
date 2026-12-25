# vm-recommendations Specification

## Purpose

Serve `GetRecommendations` for Azure virtual machines and VM scale sets using only declared
resource descriptors and public Azure Retail Prices API data, providing newer-generation
list-price upgrade recommendations and VM series retirement warnings.

## Requirements

### Requirement: Generation-upgrade size pairs and spec table

`Calculator.GetRecommendations` SHALL evaluate generation-upgrade (`modification_type`
`generation_upgrade`) recommendations only for virtual machines and VM scale sets
(`classifyResource == kindVM`) whose VM size matches one of the 64 supported source-to-target
pairs (case-insensitive, with an optional missing `Standard_` prefix, excluding `_Promo`):
`D{2..5}_v2` and `DS{2..5}_v2` to `D{2,4,8,16}ads_v5`, `D{11..15}_v2` and `DS{11..15}_v2` to
`E{2,4,8,16,20}ads_v5`, `D{2,4,8,16,32,48,64}s_v4` to `D{n}as_v5`, `D{n}ds_v4` to `D{n}ads_v5`,
`E{2,4,8,16,20,32,48,64}s_v4` to `E{n}as_v5`, `E{n}ds_v4` to `E{n}ads_v5`, and `E{n}_v3` /
`E{n}s_v3` to `E{n}ads_v5`. Every source and target size SHALL appear in the hardware spec table
with equal vCPU count, target memory greater than or equal to source memory, and matching temp
disk presence on both sides.

#### Scenario: Every upgrade pair satisfies spec invariants

- **WHEN** the generation-upgrade table is checked against the VM spec table
- **THEN** all 64 pairs have both sizes in the spec table with equal vCPUs, target memory >= source memory, and temp disk present on both sides or neither

#### Scenario: Excluded sizes produce no generation upgrade and no price request

- **WHEN** a VM uses `Standard_DS2_v2_Promo`, `Standard_D2s_v3`, `Standard_B2s`, `Standard_D2s_v5`, or an isolated/constrained-core size
- **THEN** no `generation_upgrade` recommendation is returned and no price lookup is made

Tested by: TestVMGenerationUpgrades_AllPairs_MatchSpecTableInvariants, TestGetRecommendations_NoUpgradeGuardsAndRequestCount_SkipsCleanly

### Requirement: Live cached pricing and savings threshold for generation upgrades

Generation-upgrade recommendations SHALL price both source and target sizes through the shared
cached VM price helper without invoking preview, reservation, or all-region advisory queries,
preserving `quoteVM` behavior. Pricing SHALL respect `vmOSWindows`, Azure Hybrid Benefit
(`vmHybridLicense` using the base rate for both sizes), and `vmInstanceCount`. A recommendation
SHALL be emitted only when `(current - target) / current >= 0.03` on unrounded hourly prices.
Spot VMs, count 0, invalid priority or count, missing region or size, or a nil cache client SHALL
produce no `generation_upgrade` recommendation. A failed price lookup other than `NotFound` SHALL
end the price lookups of that request, and all lookups of one request SHALL share a one-minute
budget, so a slow or failing Price API cannot lose the retirement warnings. Each emitted upgrade SHALL set category `COST`,
action `MODIFY`, canonical `Standard_` `vm_size` configs, priority `MEDIUM`, confidence `0.7`,
`primary_reason` `OBSOLETE_GENERATION` for retiring Dv2/DSv2/Ev3/Esv3 sources (unspecified for
v4), `source` `azure-public`, `pricing_category` unspecified, and spec-derived reasoning naming
list-price scope, Intel-to-AMD change, any shrinking data disk/NIC/temp disk limits, and the Dv2
per-vCPU performance note without claiming full cores.

#### Scenario: Cheaper v5 target recommends upgrade with spec-driven reasoning

- **WHEN** `GetRecommendations` runs for a Linux, Windows, Hybrid Benefit, scale set, classic, native, legacy, azurerm-resolved, or attributes-only VM whose v5 target is at least 3 percent cheaper
- **THEN** a valid `generation_upgrade` recommendation is returned with scaled costs, canonical sizes, and dynamically compared spec caveats

#### Scenario: More expensive target or below-threshold savings omits upgrade

- **WHEN** the target hourly price is higher (`Standard_E4s_v3` vs `Standard_E4ads_v5` in `eastus`), equal, or saves less than 3 percent
- **THEN** no `generation_upgrade` recommendation is emitted

#### Scenario: Price lookup failures drop only upgrade while context cancellation aborts

- **WHEN** a price lookup returns `NotFound` or an upstream API error
- **THEN** only the `generation_upgrade` recommendation for that resource is dropped and any series retirement warning is still returned
- **AND** after an upstream API error or timeout the remaining targets get no price lookup
- **AND** when the request context is canceled or its deadline expires, the RPC returns the matching gRPC status instead of a partial list

Tested by: TestGetRecommendations_GenerationUpgrade_RecommendsWhenCheaper, TestGetRecommendations_E4sV3MoreExpensive_OmitsUpgradeKeepsRetirement, TestGetRecommendations_SavingsThresholdBoundary_RequiresAtLeastThreePercent, TestGetRecommendations_NoUpgradeGuardsAndRequestCount_SkipsCleanly, TestGetRecommendations_APIErrorAndCancellation_HandlesErrorsCorrectly, TestGetRecommendations_SlowOrFailingPriceAPI_KeepsEveryRetirementWarning

### Requirement: VM series retirement warnings

`Calculator.GetRecommendations` SHALL emit a `series_retirement` warning (category `RELIABILITY`,
action `MIGRATE`, confidence `0.9`, `primary_reason` `OBSOLETE_GENERATION`, `estimated_savings`
`0` with valid currency and no current/projected cost) for any VM or scale set whose size matches
a series or exact size in the embedded retirement calendar (read 2026-12-25). Series matching
SHALL recognize retiring families including `_Promo`, constrained-core, and `_cc_v5` forms while
excluding non-retiring generations, `Basic_A*`, `NC4as_T4_v3`, unknown placeholders, and malformed
inputs. Retirement warnings SHALL make no HTTP requests and SHALL work when the cache client is
nil, the Price API is failing, region is missing, or the VM is Spot. Priority SHALL be computed
in UTC from an injectable clock: `CRITICAL` on or after `00:00 UTC` of the retirement date,
`HIGH` within 365 days, `MEDIUM` within 730 days, and `LOW` beyond 730 days. The Dv3, Dsv3, Ev3, and Esv3 retirement SHALL NOT be reported for
Azure Government, Azure operated by 21Vianet, or sovereign cloud regions. Descriptions and
reasoning SHALL use past tense once retired, include capacity-restriction text only for
restricted series, include replacement `vm_series` in `recommended_config` when defined (or point
to Microsoft's retirement page when omitted), cite the source URL and read date, and state that
no saving is claimed.

#### Scenario: Size-to-series parser distinguishes retiring and non-retiring sizes

- **WHEN** `parseVMSeries` evaluates retiring and non-retiring VM size strings
- **THEN** every documented retiring size maps to its exact series and date, and non-retiring sizes including `NC4as_T4_v3`, `Basic_A2`, and `M192idms_v3` return no match

#### Scenario: Priority and tense follow UTC boundaries

- **WHEN** a retiring VM is evaluated at 731, 730, 366, 365, and 1 day before retirement, on the retirement date at `00:00 UTC`, and with non-UTC clocks straddling UTC midnight
- **THEN** priorities transition `LOW` -> `MEDIUM` -> `HIGH` -> `CRITICAL` in UTC and retired warnings use past tense without future-tense deallocation wording

Tested by: TestParseVMSeries_AllCases_MatchExpectedSeries, TestGetRecommendations_RetirementPriorityAndUTC_FollowsBoundaries, TestVMRetirementCalendar_RestrictedSeries_MatchMicrosoftList, TestGetRecommendations_CommercialOnlyRetirement_SkipsOtherClouds

### Requirement: GetRecommendations RPC contract and SDK pipeline

`GetRecommendations` SHALL reject a nil request, more than 100 `target_resources`, an invalid
`projection_period` (anything other than `""`, `"daily"`, `"monthly"`, or `"annual"`), an invalid
filter (`pluginsdk.ValidateRecommendationFilter`), or a malformed `page_token` with
`InvalidArgument` without making HTTP calls. Empty `target_resources` SHALL return an empty list
and valid summary with no HTTP calls. Each target SHALL be processed through `withAttributeTags`
without logging attributes; nil, over-limit, non-Azure, and non-VM targets SHALL be skipped
without failing the batch. Recommendation IDs SHALL be `"azure-public-"` plus the first 32 hex
characters of SHA-256 over kind, resource ID (`id` or `<resource_type>/<region>/<size>`), region,
current size, and target without price or run date; duplicate IDs SHALL be dropped first-wins in
target order, with every `series_retirement` before any `generation_upgrade`, so upgrades left out
when price lookups stop early do not move other items between pages. IDs SHALL NOT depend on the
casing of the size, and `resource.tags` SHALL be the tags as sent. Results SHALL pass through
`ApplyRecommendationFilter`, `ApplyRecommendationVisibility`, `SortRecommendations` (only when
`sort_by` is set), `PaginateRecommendations`, and `CalculateRecommendationSummary` for the page,
with `created_at` unset. Every emitted recommendation SHALL pass
`pluginsdk.ValidateRecommendation`, and the RPC SHALL work over gRPC on both `Calculator` and
`SupportPolicyPlugin`.

#### Scenario: Filtering, visibility, sorting, deduplication, and pagination

- **WHEN** `GetRecommendations` receives duplicate targets, excluded IDs, category and savings filters, sort criteria, or pagination parameters
- **THEN** IDs are stable and deduplicated first-wins, excluded IDs are omitted even when `include_dismissed` is true, filters and sorting apply before pagination, and the summary reflects the returned page

#### Scenario: Served over gRPC directly and under SupportPolicyPlugin

- **WHEN** `GetRecommendations` is invoked over gRPC through `pluginsdk.NewServer` on `Calculator` and on `SupportPolicyPlugin`
- **THEN** valid recommendations are returned and SDK conformance checks pass at Basic, Standard, and Advanced

Tested by: TestRecommendationID_EachField_ChangesID, TestGetRecommendations_SizeCasing_KeepsID, TestGetRecommendations_TagFilter_MatchesResourceTags, TestGetRecommendations_ResourceTags_ExcludeAttributes, TestGetRecommendations_CanceledWithOnlySkippedTargets_ReturnsCanceled, TestGetRecommendations_PricesRecoverBetweenPages_KeepsPagePositions, TestGetRecommendations_RPCContract_ValidatesFiltersPagingDedupAndPeriods, TestGetRecommendations_ServedOverGRPC_WorksDirectlyAndWithSupportPolicy, TestSDKConformance_AzureSample_PassesEveryLevel
