# Proposal: Read `Win` product names as Windows virtual machines

## Why

Azure names the Windows product for `Standard_NCC40ads_H100_v5`
`Virtual Machines NCCadsv5 Srs Win`. The plugin looks only for `windows` in the product name, so
it reads those rows as Linux. A Linux quote can return the Windows price, depending on row order,
and every Windows quote returns `NotFound`. In `eastus2` the Linux price is 6.98 USD per hour and
the Windows price is 8.82, an error of about 1,343 USD a month.

A query on 2026-12-27 for every Virtual Machines Consumption product with `Win` but not `Windows`
in its name, across all regions, returned this one size, in `centralus`, `eastus2`,
`southcentralus`, and `westeurope`.

## What Changes

- A product is a Windows product when its name contains `windows` or has `win` as a whole word, in
  any case. `win` inside another word does not count.
- The Cloud Services rule and the empty product name rule stay as they are.

## Non-Goals

- No size or price is special-cased.

## Capabilities

### Modified Capabilities

- `vm-pricing`: which product names are Windows products.

## Impact

- `vmProductMatches` in `internal/pricing/spot.go`. Projected cost, estimates, licence costs,
  price options, region prices, and recommendations all select rows through it.
