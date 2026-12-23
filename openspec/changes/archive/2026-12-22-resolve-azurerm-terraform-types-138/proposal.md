# Proposal: Resolve `azurerm_*` Terraform resource types (#138)

## Why

FinFocus core routes `azurerm_*` resources from OpenTofu and Terraform plans to `azure-public`, but
the plugin declines every one with `unsupported resource type: azurerm_*` and reports a 0.00 USD
total. Core already asks plugins that advertise `resolve_resource_types` to translate Terraform
types into Pulumi tokens via `ResolveResourceTypes`.

## What Changes

- Add `pkg/typeregistry` holding a static `azurerm_*` to classic `azure:` Pulumi token table served
  through `pluginsdk.TypeRegistry` under `SOURCE_FORMAT_TERRAFORM` with a 24-hour `expires_at` TTL
  hint (matching `aws-public`'s `pkg/typeregistry` pattern).
- Implement `ResolveResourceTypes` on `pricing.Calculator`, backed by `typeregistry.New()`. Unknown
  types are omitted from the response without returning an error.
- Add `PLUGIN_CAPABILITY_RESOLVE_RESOURCE_TYPES` to `pricing.PluginCapabilities()`.
- Regenerate `manifest.json` and `manifest.yaml` so `capabilities` includes `resolve_resource_types`
  and `methods` includes `ResolveResourceTypes`.
- Document the supported Terraform `azurerm_*` types in `README.md` and `CLAUDE.md`.

## Non-Goals

- AKS node pool pricing (#118).
- Usage inputs for `azurerm_storage_account` (`size_gb`) and `azurerm_cosmosdb_account`
  (`ru_per_second`), or deriving `region` for `azurerm_mssql_database`.
- Terraform types the plugin does not price for Pulumi either (`azurerm_nat_gateway`,
  `azurerm_linux_function_app`, `azurerm_kubernetes_cluster_node_pool`).
- Bicep or ARM templates.

## Capabilities

### Modified Capabilities

- `plugin-info`: Advertise `RESOLVE_RESOURCE_TYPES` alongside the existing five capabilities.
- `vm-pricing`: Do not price a Linux guest as Windows when Terraform sends the unset Windows block
  as an empty list.
- `manifest`: Include `ResolveResourceTypes` in the served method list and `resolve_resource_types`
  in manifest capabilities.

### New Capabilities

- `type-resolution`: Resolve the 13 supported `azurerm_*` Terraform types to classic `azure:`
  Pulumi tokens under `SOURCE_FORMAT_TERRAFORM`, and omit unknown types and
  formats without error.

## Impact

- New package: `pkg/typeregistry` (`typeregistry.go`, `typeregistry_test.go`).
- Modified: `internal/pricing/calculator.go`, `internal/pricing/discovery_test.go`,
  `internal/pricing/manifest_test.go`, `manifest.json`, `manifest.yaml`, `README.md`, `CLAUDE.md`.
- No `finfocus-spec` upgrade required (`pluginsdk.TypeRegistry` is in v0.7.5).
- Pulumi users see no change.
