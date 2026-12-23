# Builds a state v4 file for one resource type from plan.json.
# Usage: jq --arg type azurerm_lb -f state.jq plan.json
{
  version: 4,
  terraform_version,
  serial: 1,
  lineage: "fixture-\($type)",
  outputs: {},
  resources: [
    .planned_values.root_module.resources
    | map(select(.type == $type))
    | group_by(.name)[]
    | {
        mode: .[0].mode,
        type: $type,
        name: .[0].name,
        provider: "provider[\"\(.[0].provider_name)\"]",
        instances: map(
          (if has("index") then {index_key: .index} else {} end)
          + {schema_version, attributes: .values}
        )
      }
  ]
}
| if .resources == [] then error("no planned \($type)") else . end
