# Design: Optional AKS Support Policy Rule (#126)

## Context

`finfocus-spec` v0.8.8 registers `PolicySourceService` in `pluginsdk.Serve` whenever the served
value implements `pluginsdk.PolicySourceProvider` (`EvaluatePolicies`). Putting `EvaluatePolicies`
directly on `Calculator` would register the service even when the policy is disabled.

## Decisions

### Wrapper type instead of a method on Calculator

`SupportPolicyPlugin` (`internal/pricing/support_policy.go`) embeds `*Calculator`, holds the
configured `PolicySeverity`, upgrade horizon in whole UTC days, and an injectable clock (defaulting
to `time.Now`). When `FINFOCUS_PLUGIN_AZURE_PUBLIC_SUPPORT_POLICY` is `off` (or empty), `main.go`
serves `*Calculator` directly, leaving `PolicySourceService` unregistered (`Unimplemented`) and
every plugin response byte-for-byte unchanged. When `advisory` or `mandatory`, `main.go` wraps
`Calculator` in `SupportPolicyPlugin`. `SupportPolicyPluginInfo()` allocates a fresh capability
slice appending `PLUGIN_CAPABILITY_POLICY_SOURCE` so `PluginCapabilities()` and the committed
manifests stay unchanged, and `serveConfig` passes matching `PluginInfo` in both modes.

### Static AKS community support calendar (`internal/pricing/aks_calendar.go`)

A 9-row table maps minor versions `1.29` through `1.37` to their published last supported day from
Microsoft's AKS supported Kubernetes versions page (read 2026-12-23; bare months mean their last
calendar day). `1.38` has no published date and is intentionally omitted. Each date is inclusive:
support lasts until `00:00:00 UTC` of the following day (`lastDay.AddDate(0, 0, 1)`). All
comparisons convert the clock reading (taken once per `EvaluatePolicies` call) to UTC first, and
use `cutoff = now.Add(time.Duration(horizonDays) * 24 * time.Hour)`.

### Strict version reading without `withAttributeTags` fallback

`withAttributeTags` drops attribute values containing the Pulumi unknown placeholder and merges
tags underneath, which would allow a tag fallback when an attribute is present but unknown or
malformed. `aksPolicyKubernetesVersion` inspects `attributes.kubernetesVersion` directly first: if
that key is present, only a plain string value is accepted and tags are never consulted. Numbers
(such as `1.30`, which JSON/protobuf stores as float `1.3`), null, booleans, objects, lists, empty
strings, and unknown placeholders yield an empty `PolicyResult{}`. `parseKubernetesMinorVersion`
accepts only `MAJOR.MINOR` or `MAJOR.MINOR.PATCH` of plain ASCII decimal digits with no leading
zeros on multi-digit components.

### Long Term Support plan reporting

`aksSupportPlanNote` checks `attributes.supportPlan` when present, else `tags["supportPlan"]`,
without falling back when the attribute key is present. It reports whether the cluster is on the
Long Term Support plan (`AKSLongTermSupport`), not on it, or not known at preview (unknown
placeholder). Being on LTS never converts a `FAIL` into a `PASS`.

### Privacy and zero network I/O

`EvaluatePolicies` calls `pluginsdk.ValidateEvaluatePoliciesRequest` first, returns its error as
is, never touches `cachedClient`, and logs only `resource_count`, `pass_count`, `fail_count`,
`not_applicable_count`, and `unknown_count`.

## Verification

- Unit tests cover every calendar row, nanosecond boundaries around end instant and horizon,
  horizon 0, non-UTC clocks, single clock read per batch, strict version parsing with tag-shadowing
  non-fallback checks, all three `supportPlan` states, both severities, scope and provider checks,
  batch ordering, request validation (`0`, `101`, empty provider), zero HTTP calls, and count-only
  logging.
- `plugintesting.RunPolicySourceConformance` passes on `SupportPolicyPlugin`.
- Full gRPC tests via `pluginsdk.Serve` verify `PolicySourceService` is `Unimplemented` when off,
  answers and advertises `PLUGIN_CAPABILITY_POLICY_SOURCE` when on, and preserves all cost RPCs,
  `support_lifecycle`, and FOCUS `billing_account_id`.
- Process tests in `cmd/finfocus-plugin-azure-public` verify setting parsing, non-reading of
  horizon when off, non-zero exit without `PORT=` on invalid settings, and live gRPC behavior.
