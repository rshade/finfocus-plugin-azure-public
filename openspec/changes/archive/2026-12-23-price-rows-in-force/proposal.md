# Proposal: Use the price row in force today

## Why

Azure publishes future `effectiveEndDate` values on prices that still apply. The exact meter
selector, the AKS control plane and Flexible Server compute treated any end date as ended. When
Azure sets such a date on one of their meters, the quote fails although the price still applies. On 2026-12-23 no meter they select had an end date in `eastus`, `westeurope` or `Global`,
but 1,129 of 1,518 `Storage` rows in `westeurope` and the `B1s` virtual machine row in `eastus`
did, all in the future.

## What Changes

- Add `azureclient.PriceItem.InForce(now)`: the row has started and has not ended.
- Use it in the exact meter selector, the AKS control plane and Flexible Server compute.

## Non-Goals

- The other estimators do not read either date, and this change leaves them alone.

## Capabilities

### Modified Capabilities

- `price-client`: when a price row is in force.
- `network-fixed-fee-pricing`: the exact meter selector uses that rule.
- `flexible-server-pricing`: compute selection uses that rule.

## Impact

- `internal/azureclient/types.go`, and the three selectors in `internal/pricing`.
- No quote that worked before changes, unless Azure lists a price that has not started yet.
