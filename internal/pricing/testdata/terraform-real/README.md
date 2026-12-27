# Real Terraform plan and state

These files come from Terraform v1.16.1 and the real `azurerm` 4.81.0 provider running `main.tf`
against [floci-az](https://github.com/floci-io/floci-az) 0.20.0, a local Azure emulator. No Azure
account was used, and every ID, password, and key is fake. Do not edit them by hand.

| File | What it is |
| --- | --- |
| `plan.json` | `terraform show -json` output, indented with `jq` |
| `state/<type>.tfstate` | State v4 for one mapped type, split from the state `terraform apply` wrote. Secret values are replaced with `redacted` |
| `state/*_scale_set.tfstate`, and the PostgreSQL, Redis, and Managed Redis files | Built from `plan.json` by `state.jq`, **not** from an apply: floci-az has no scale sets or Managed Redis, and drops PostgreSQL high availability and the Redis shard count |
| `plan-expected.json` | The monthly cost of each resource, worked out from the `westeurope` Retail Prices API rows stored beside it (queried 2026-12-22; `Standard_D4s_v5` and AKS Standard unchanged on 2026-12-27; the types added for #165 queried 2026-12-27), or the input that is still missing |

The state shows what the provider writes after an apply, but the emulator, not Azure, chose the
values the service fills in. One is known to look wrong: floci-az returns 0 workers for a service
plan with no `worker_count`, so `main.tf` sets it. It also drops autoscaling from the
`autoscaled` cluster: the state has `node_count = 2` but `auto_scaling_enabled = false`, so only the
plan shows the scaling range.

The tests read `planned_values`, which holds every value the plan knows. FinFocus core (checked with
v0.5.19) instead leaves out a whole block when one value in it is unknown until apply. So
through core, both AKS clusters get no default node pool from this plan, and the MySQL server
`default_iops` fails naming `size_gb`. From state, core gives the costs recorded here.

For Azure Cache for Redis the provider writes `replicas_per_master = 0` and
`replicas_per_primary = 0` to state when neither is set. The plan-built file doesn't show that, so
`TestGetProjectedCost_RedisCache_ShardsAndReplicas` covers it.

On 2026-12-22 the same provider version was also applied to a real Azure subscription
(`swedencentral`), to check the shapes that matter for Windows detection. Real state holds
`os_profile_windows_config = []` for a Linux `azurerm_virtual_machine`, and an empty
`windows_configuration` list for a Linux orchestrated scale set, as these fixtures do. Uniform scale
sets were not applied, and Azure refused the service plan, so its default worker count is unchecked.
That state is not committed.

## Regenerating

Requires Docker and `jq`. Plan and apply run on a Docker network with no route to Azure.

```bash
scripts/gen-terraform-fixtures.sh
```

For a new mapped type, add a resource to `main.tf`, create an empty `state/<type>.tfstate`, run the
script, and add the expected cost to `plan-expected.json`.
