# Design: Terraform `azurerm_*` Type Resolution (#138)

## Context

`finfocus-spec` v0.7.5 already provides `pluginsdk.TypeRegistry` and `ResolveResourceTypesProvider`.
`Calculator` embeds `UnimplementedCostSourceServiceServer`, and `PluginCapabilities()` lists served
capabilities explicitly so FinFocus core only calls implemented RPCs.

## Decisions

### Package location: `pkg/typeregistry`

Place the static Terraform-to-Pulumi mapping table in `pkg/typeregistry`, mirroring
`finfocus-plugin-aws-public/pkg/typeregistry`. `TerraformMappings()` returns a fresh copy of the map
so callers cannot mutate shared state. `New()` builds a `*pluginsdk.TypeRegistry` configured with
`pluginsdk.WithDefaultTTL(24 * time.Hour)` and registers `TerraformMappings()` under
`SOURCE_FORMAT_TERRAFORM`.

### Wire `ResolveResourceTypes` on `pricing.Calculator`

Initialize `typeRegistry: typeregistry.New()` in `pricing.NewCalculator`. Implement
`Calculator.ResolveResourceTypes(ctx, req)` to log at debug level and delegate to
`c.typeRegistry.Resolve(req)`. Implementing the method directly on `Calculator` (rather than only
passing `ServeConfig.TypeRegistry`) satisfies `pluginsdk.ResolveResourceTypesProvider`, works identically
for direct calls and gRPC calls, and keeps `TestExpectedManifest_Methods_MatchServedRPCs` accurate.

### Capability and manifest updates

Append `PLUGIN_CAPABILITY_RESOLVE_RESOURCE_TYPES` to `PluginCapabilities()`. Regenerate
`manifest.json` and `manifest.yaml` with
`go test ./internal/pricing -run TestExpectedManifest_CommittedFiles -update-manifest`.

### Drift prevention

Add a test in `internal/pricing` proving that every Pulumi token returned by
`typeregistry.TerraformMappings()` is recognized by the plugin's resource classifier
(`resolveMappedResource` / `MapDescriptorToQuery` without `ErrUnsupportedResourceType`).

## Verification

- Unit tests in `pkg/typeregistry` covering all 13 mappings, unknown type omission, non-Terraform
  source format omission, `expires_at` TTL hint, and map-copy immutability.
- Unit and gRPC tests in `internal/pricing` covering `ResolveResourceTypes`, updated capability list,
  manifest regeneration, and classifier drift check.
- If `terraform` and `finfocus` can produce/evaluate a fixture plan in this environment, verify
  `finfocus cost projected --terraform-plan` and `--terraform-state`.
