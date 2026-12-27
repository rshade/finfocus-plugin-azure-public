# Tasks

## 1. Failing tests

- [x] 1.1 Test that the three calls refuse an unknown pool, and that other unknown names are priced.
  Verify: `go test ./internal/pricing -run 'AKSDefaultNodePoolUnknown|AKSOtherUnknowns'`.
  Break check: without 2.1, all three calls return OK.

## 2. Implementation

- [x] 2.1 Read `terraform:unknownProperties` and refuse the cluster.
  Verify: `go test ./internal/pricing`.
  Break check: matching part of a name fails the `a longer name` case.

## 3. Documentation

- [x] 3.1 Correct `README.md`, `CLAUDE.md`, and the fixture README.
  Verify: `make spec-check`.
  Break check: not applicable, text only.
