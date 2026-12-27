# Tasks

## 1. Failing tests

- [x] 1.1 Expect the 22 new entries, use other unknown types, accept zero-cost tokens in the
  classifier test, and add the coverage test.
  Verify: `go test ./pkg/typeregistry ./internal/pricing -run 'TestNew_|TestResolveResourceTypes|TestTerraformMappings'`.
  Break check: fails before 2.1.
- [x] 1.2 Test the block expansion: each block, real lists, precedence, and an unchanged request.
  Verify: `go test ./internal/pricing -run SingleBlock`.
  Break check: fails before 2.2.
- [x] 1.3 Test that Redis reads `0` replicas as not set.
  Verify: `go test ./internal/pricing -run TestGetProjectedCost_RedisCache_ShardsAndReplicas`.
  Break check: fails before 2.3.
- [x] 1.4 Add the new types to the Terraform fixtures with settings that are not the default, and
  record the expected costs from the Retail Prices API.
  Verify: `go test ./internal/pricing -run 'TestGetProjectedCost_(RealTerraformPlan|TerraformState)'`.
  Break check: with 2.1 but not 2.2, the gateways, PostgreSQL, MySQL, and AI deployments fail.

## 2. Implementation

- [x] 2.1 Add the table entries.
  Verify: the command in 1.1.
  Break check: the tests in 1.1 fail without it.
- [x] 2.2 Expand one-item blocks for tags, attributes, and `EstimateCost`.
  Verify: the commands in 1.2 and 1.4.
  Break check: those tests fail without it.
- [x] 2.3 Read a zero replica count as not set.
  Verify: the command in 1.3.
  Break check: that test fails without it.
- [x] 2.4 Update `README.md`, `CLAUDE.md`, `ROADMAP.md`, and the fixture README.
  Verify: `markdownlint-cli2` on the changed files.
  Break check: none (documentation).

## 3. End-to-end check

- [x] 3.1 Price the fixture plan and state with FinFocus core and this build.
  Verify: `finfocus cost projected --terraform-plan` and `--terraform-state`.
  Break check: the new types are declined on `main`.
