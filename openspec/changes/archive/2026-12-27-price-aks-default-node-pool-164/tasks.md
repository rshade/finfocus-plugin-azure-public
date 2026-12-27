# Tasks

## 1. Failing tests

- [x] 1.1 Table-test the default pool in the Pulumi and Terraform shapes: count, autoscaling, zero
  values, Windows, precedence, and invalid input.
  Verify: `go test ./internal/pricing -run TestGetProjectedCost_AKSDefaultNodePool`.
  Break check: fails before 2.1.
- [x] 1.2 Test the `GetPricingSpec` usage hint.
  Verify: `go test ./internal/pricing -run TestGetPricingSpec_AKSDefaultNodePool`.
  Break check: fails before 2.1.
- [x] 1.3 Require `azure/aks` in the real Pulumi plan for the dotted and attributes inputs.
  Verify: `go test ./internal/pricing -run TestRealPulumiPlan`.
  Break check: fails before 2.1 with 73.00 for 576.70.
- [x] 1.4 Give the Terraform cluster three `Standard_D4s_v5` nodes, add an autoscaled cluster,
  regenerate the fixtures with `scripts/gen-terraform-fixtures.sh`, and record the expected costs.
  Verify: `go test ./internal/pricing -run 'TestGetProjectedCost_(RealTerraformPlan|TerraformState)'`.
  Break check: fails before 2.1 with 73.00 for 576.70.

## 2. Implementation

- [x] 2.1 Read `defaultNodePool`, update the notes, and carry the usage input name on the quote.
  Verify: `go test -race ./internal/pricing`.
  Break check: the tests in group 1 fail without it.
- [x] 2.2 Update `README.md`, `CLAUDE.md`, `ROADMAP.md`, and the fixture READMEs.
  Verify: `markdownlint-cli2` on the changed files.
  Break check: none (documentation).

## 3. Integration checks

- [x] 3.1 Add a live test for a Terraform-shaped cluster.
  Verify: `go test -tags=integration -timeout=5m ./examples/... -run AKSDefaultNodePool`.
  Break check: the breakdown has no node pool before 2.1.
