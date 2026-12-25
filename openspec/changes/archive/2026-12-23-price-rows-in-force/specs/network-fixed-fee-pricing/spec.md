## MODIFIED Requirements

### Requirement: Shared regional-then-Global lookup and exact meter selector

Fixed-fee networking types and Load Balancer SHALL share one regional-then-Global lookup helper
(`fetchRegionalOrGlobal`) that queries the resource region first and queries price region `Global`
only when the regional page returns `NotFound` or lacks a matching open row, returning any other
error immediately and reporting which price region was used. Meter selection SHALL share one exact
selector (`selectExactMeter`) that requires an open row (one in force now) of type
`Consumption` matching the exact service, product (when specified), SKU, meter name, and unit, and
SHALL return `InvalidArgument` naming ambiguity when two matching rows disagree in price or
currency. A regional Load Balancer page with such a conflict SHALL fall back to `Global`, as before.

#### Scenario: Regional miss falls back to Global

- **WHEN** a NAT Gateway in `eastus` is priced and the `eastus` page is empty while `Global` holds
  the `Standard Gateway` row
- **THEN** at most two HTTP requests are sent (`eastus`, then `Global`)
- **AND** `billing_detail` names `Global`

#### Scenario: Upstream non-NotFound regional error stops immediately

- **WHEN** the regional page fails with HTTP 502
- **THEN** the call returns that error after one HTTP request without querying `Global`

#### Scenario: Conflicting open rows fail as ambiguous

- **WHEN** two open `Consumption` rows match the same meter with different retail prices
- **THEN** the call returns `InvalidArgument` mentioning ambiguity

Tested by: TestGetProjectedCostLoadBalancerIncludedRules, TestGetProjectedCostLoadBalancerUsesRegionalPage, TestGetProjectedCostLoadBalancer_ConflictingRegionalRows_UsesGlobal, TestNATGateway_QueryCount_AtMostTwoRequests, TestGetProjectedCost_NATGateway_AmbiguityAndDecoyRejection, TestGetProjectedCost_PublicIP_AmbiguityAndDecoyRejection
