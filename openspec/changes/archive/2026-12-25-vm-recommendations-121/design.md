# Design: Current-generation VM recommendations and series retirement warnings (#121)

## Context

`Calculator` implements `CostSourceService` over gRPC through `pluginsdk.Server`. Implementing
`pluginsdk.RecommendationsProvider` on `Calculator` makes `GetRecommendations` always on for both
plain `Calculator` and `SupportPolicyPlugin` (which embeds `*Calculator`).

## Decisions

### Shared VM price helper without advisories

`fetchVMPrice` is extracted from `quoteVM` in `internal/pricing/cost.go` to query `CachedClient`,
select the matching on-demand/Spot Linux/Windows row via `selectVMProduct`, and extract unit price
and currency via `unitPriceAndCurrency`. `quoteVM` keeps calling `vmAdvisories` and
`vmLicenseCosts`, while `recommendGenerationUpgrade` calls `fetchVMPrice` directly so
recommendations never trigger preview, reservation, or regionless queries and reuse the L1 cache.

### Exact size pairs and spec-driven reasoning

`vmGenerationUpgrades` holds the exact 64 supported source-to-target pairs (Dv2/DSv2 2-5 ->
Dadsv5, Dv2/DSv2 11-15 -> Eadsv5, Dsv4 -> Dasv5, Ddsv4 -> Dadsv5, Esv4 -> Easv5, Edsv4 -> Eadsv5,
Ev3/Esv3 -> Eadsv5). Input matching is case-insensitive with an optional missing `Standard_`
prefix, and excludes `_Promo`, Dv3/Dsv3, Fsv2, Av2, B, D1_v2/DS1_v2, isolated/constrained-core
sizes, and non-`s` v4 sizes. `vmSizeSpecs` stores vCPUs, memory GiB, temp disk GiB, max data disks,
and max NICs for all 94 sizes so reasoning lines are generated dynamically by comparing the two
spec rows. A unit test asserts for every pair that vCPUs match, target memory is at least source
memory, temp disk presence matches on both sides, and both sizes appear in `vmSizeSpecs`.

### Savings threshold, OS, Hybrid Benefit, and error handling

Generation-upgrade recommendations require unrounded hourly savings of at least 3 percent
(`(current - target) / current >= 0.03`), scaled by projection period (`daily` 24 h, `monthly`
730 h, `annual` 8760 h) and `vmInstanceCount`. Windows guests use Windows meters unless Azure
Hybrid Benefit (`Windows_Server` or `Windows_Client`) selects the base rate for both sizes. Spot
VMs, count 0, invalid priority or count, missing region/size, or a nil `cachedClient` skip
generation upgrades without HTTP requests. Missing prices drop upgrade recommendations quietly;
the first non-NotFound API error logs at warn and ends the upgrade lookups of that request, and all
lookups of a request share a one-minute budget, so a slow or failing API cannot use up core's
two-minute page limit and lose the retirement warnings; the caller's context
cancellation or deadline expiration aborts the call with the matching gRPC status instead of
returning a partial list.

### Series retirement calendar and size-to-series parser

`vmRetirementCalendar` (`internal/pricing/vm_recommendations_data.go`) records published Microsoft
VM series retirement dates, capacity-restriction flags, and replacement series guidance (read
2026-12-25). `parseVMSeries` parses Azure VM size anatomy without regex ambiguity, handling
constrained-core hyphens, isolated flags, trailing `_Promo`, and `_cc_v5` qualifiers while
excluding non-retiring generations, `Basic_*`, `NC4as_T4_v3`, unknown placeholders, and junk.
Retirement warnings make zero HTTP requests, use an injectable UTC clock (`Calculator.now`), mark
a series retired at or after `00:00 UTC` on its retirement date (`CRITICAL`), and assign `HIGH`
(<= 365 days), `MEDIUM` (<= 730 days), or `LOW` (> 730 days).

### Deterministic IDs and SDK pipeline

IDs are `"azure-public-" + hex(sha256(...))[:32]` over length-prefixed `(kind, resource_id,
region, current_size, target)` without price or run date. Duplicates are dropped first-wins in
target order, warnings before upgrades: price lookups can stop early, and a list that is only cut
short at its end keeps page offsets valid. After collection, the handler
applies `ValidateRecommendationFilter` (upfront), `ApplyRecommendationFilter`,
`ApplyRecommendationVisibility`, `SortRecommendations` (only when `sort_by` is set),
`PaginateRecommendations`, and `CalculateRecommendationSummary` for the page. `created_at` is
left unset (`nil`), which `ApplyRecommendationFilter`'s `max_age_days` check safely skips.

## Verification

- Table-driven tests in `internal/pricing/recommendations_test.go` verify all 64 pairs against
  `vmSizeSpecs`, real `eastus` Linux/Windows/Hybrid Benefit/scale-set prices, exact 3 percent
  threshold boundaries, Spot/non-table zero-HTTP counts, API errors and cancellation, every
  size-to-series parser case, UTC priority boundaries, RPC validation/filtering/sorting/paging,
  `ValidateRecommendation`, and gRPC serving on `Calculator` and `SupportPolicyPlugin`.
- `TestSDKConformance_AzureSample_PassesEveryLevel` passes at Basic, Standard, and Advanced.
- `TestExpectedManifest_CommittedFiles_MatchExpected` and
  `TestExpectedManifest_Methods_MatchServedRPCs` pass after regenerating manifests.
