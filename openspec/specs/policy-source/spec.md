# policy-source Specification

## Purpose

Serve an optional `PolicySourceService` rule (`azure-aks-support`), disabled by default, that
evaluates whether an `azure-native:containerservice:ManagedCluster` runs a Kubernetes version that
has left AKS community support or will leave it within the configured upgrade horizon.

## Requirements

### Requirement: Opt-in process settings and startup validation

`FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` SHALL default to `off` (including when unset or
empty) and SHALL accept `off`, `advisory`, and `mandatory` after trimming whitespace, in any case.
Any other value SHALL fail startup with a non-zero exit code before any `PORT=` line is written,
naming the variable and valid values on stderr. When the policy is enabled,
`FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS` SHALL accept whole days from `0` through `36500` (default
`90`), and any invalid value SHALL fail startup before any `PORT=` line is written, naming the
variable on stderr. When the policy is `off`, `FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS` SHALL NOT be
read and `PolicySourceService` SHALL remain unregistered (`Unimplemented` over gRPC).

#### Scenario: Policy off ignores horizon setting and leaves service unregistered

- **WHEN** `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY=off` and
  `FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS=not-a-number`
- **THEN** the plugin starts, prints `PORT=`, and `PolicySourceService.EvaluatePolicies` returns
  `Unimplemented`

#### Scenario: Invalid policy or horizon fails startup before PORT

- **WHEN** `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY=invalid`, or the policy is enabled with
  `FINFOCUS_SUPPORT_UPGRADE_HORIZON_DAYS=-1` or `36501`
- **THEN** the process exits non-zero, names the variable on stderr, and writes no `PORT=` line

Tested by: TestParseSupportPolicy_ValidAndInvalidValues, TestParseSupportUpgradeHorizonDays_ValidAndInvalidValues, TestLoadSupportPolicyConfig_PolicyOff_DoesNotReadHorizon, TestLoadSupportPolicyConfig_PolicyOn_KeepsConfiguredHorizon, TestProcessSupportPolicy_InvalidSettings_FailsBeforePort, TestProcessSupportPolicy_PolicyOffWithInvalidHorizon_StartsAndOmitsPolicyService, TestProcessSupportPolicy_PolicyEnabled_ServesPolicyServiceOverGRPC

### Requirement: AKS community support calendar and UTC boundaries

The AKS support calendar (`internal/pricing/aks_calendar.go`) SHALL map minor versions `1.29`
through `1.37` to their published last supported day (inclusive, UTC): `1.29` (`2025-03-31`),
`1.30` (`2025-08-22`), `1.31` (`2025-11-01`), `1.32` (`2026-03-31`), `1.33` (`2026-07-31`),
`1.34` (`2026-11-30`), `1.35` (`2027-03-31`), `1.36` (`2027-06-30`), and `1.37` (`2027-10-31`).
Versions without a published date (such as `1.38`) and unlisted older versions (such as `1.28`)
SHALL NOT be in the calendar. Support SHALL last until `00:00:00 UTC` of the following day; at
that instant the version has left support. A non-UTC clock SHALL produce the same outcome as UTC,
and the clock SHALL be read once per `EvaluatePolicies` call.

#### Scenario: Last supported day boundary and horizon boundary

- **WHEN** a cluster runs a listed minor version and the clock is at `23:59:59.999999999 UTC` on
  its last supported day with horizon `0`
- **THEN** the outcome is `PASS`
- **AND** at `00:00:00 UTC` of the next day the outcome is `FAIL` ("left")

#### Scenario: Horizon cutoff and one nanosecond beyond

- **WHEN** the end instant equals `now + horizon`
- **THEN** the outcome is `FAIL` ("leaves")
- **AND** when the end instant is one nanosecond beyond `now + horizon`, the outcome is `PASS`

Tested by: TestAKSCalendar_RowsAndBoundaries_MatchPublishedDates, TestSupportPolicy_HorizonAndClock_EvaluatesUTCBoundaries

### Requirement: Rule `azure-aks-support` scope, version reading, and outcomes

Rule `azure-aks-support` SHALL apply when provider is `azure` or `azure-native` (case-insensitive)
and the resource type is `azure-native:containerservice:ManagedCluster` (case-insensitive). Every
other provider or resource type (including classic
`azure:containerservice/kubernetesCluster:KubernetesCluster`, canonical
`containerservice/KubernetesCluster`, and `AgentPool`) SHALL return `NOT_APPLICABLE` with a short
reason and `UNSPECIFIED` severity. For covered resources, `kubernetesVersion` SHALL be read from
`attributes.kubernetesVersion` when that attribute key is present, otherwise from tag
`kubernetesVersion`. A present attribute that is null, empty, the Pulumi unknown placeholder, or
not a string SHALL NOT fall back to tags and SHALL return an empty `PolicyResult{}` (unknown).
Only `MAJOR.MINOR` or `MAJOR.MINOR.PATCH` with plain decimal digits and no leading zeros on
multi-digit components SHALL be accepted; missing, unknown, malformed, or unlisted versions SHALL
return an empty `PolicyResult{}`, never `PASS` and never an error. A `FAIL` outcome SHALL use the
configured severity (`ADVISORY` or `MANDATORY`), name the version as given and the last supported
date, state whether support `left` or `leaves`, and state whether the cluster is on the Long Term
Support plan (`supportPlan=AKSLongTermSupport`), not on it, or not known at preview (`supportPlan`
is the Pulumi unknown placeholder); being on the plan SHALL NOT change `FAIL` to `PASS`. A `PASS`
outcome SHALL have `UNSPECIFIED` severity and name the version as given and the last supported
date.

#### Scenario: Attribute present but invalid does not fall back to tag

- **WHEN** `attributes.kubernetesVersion` is a number (`1.30`), null, empty, unknown, or malformed
  and tag `kubernetesVersion` is `"1.30"`
- **THEN** the result is an empty `PolicyResult{}` (unknown)

#### Scenario: Long Term Support plan is noted without waiving FAIL

- **WHEN** an `azure-native:containerservice:ManagedCluster` runs an out-of-support version with
  `supportPlan=AKSLongTermSupport`
- **THEN** the outcome stays `FAIL` with the configured severity and the message states the cluster
  is on the Long Term Support plan

Tested by: TestSupportPolicy_VersionReadingAndMalformedInputs_ReturnsUnknownWithoutFallback, TestSupportPolicy_MessagesAndSupportPlan_ReportsPlanStatesAndSeverity, TestSupportPolicy_ScopeAndProviders_AppliesOnlyToAzureNativeManagedCluster

### Requirement: PolicySourceService contract, wrapper isolation, and privacy

`EvaluatePolicies` SHALL call `pluginsdk.ValidateEvaluatePoliciesRequest` first and return its
error unchanged, align results one-to-one with request order, pass
`plugintesting.RunPolicySourceConformance`, make zero outbound HTTP requests, and log only outcome
counts (never attributes or tags). `Calculator` itself SHALL NOT implement `EvaluatePolicies`; a
wrapper embedding `*Calculator` SHALL serve `PolicySourceService` only when enabled while keeping
all cost RPCs, `support_lifecycle`, and FOCUS `billing_account_id` behavior unchanged.

#### Scenario: Mixed batch order, request validation, zero HTTP, and count-only logging

- **WHEN** `EvaluatePolicies` receives a mixed batch of covered, non-applicable, and unknown
  resources, or an invalid request (empty batch, 101 resources, empty provider)
- **THEN** valid batches align in order with zero HTTP requests and log only counts
- **AND** invalid requests return `InvalidArgument`

#### Scenario: Wrapped plugin preserves cost RPCs and FOCUS billing account id

- **WHEN** the plugin is served over gRPC with policy enabled and a billing account id configured
- **THEN** `PolicySourceService` answers and all `CostSourceService` RPCs, `support_lifecycle`,
  and the actual-cost FOCUS `billing_account_id` continue to work unchanged

Tested by: TestSupportPolicy_BatchOrderValidationNoHTTPAndSafeLogging, TestSupportPolicy_SDKConformance_PassesRunPolicySourceConformance, TestSupportPolicy_ServedOverGRPC_RespectsToggleAndPreservesCostRPCs
