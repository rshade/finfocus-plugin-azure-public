# finfocus-plugin-azure-public Project Context

<!-- markdownlint-disable MD007 MD022 MD030 MD032 MD036 -->

This document defines the technical guardrails and architectural scope of the `finfocus-plugin-azure-public` project.

## Core Architectural Identity
**Live/Runtime gRPC Plugin for Azure Retail Pricing**

`finfocus-plugin-azure-public` is a specialized provider for the FinFocus ecosystem. Unlike its air-gapped AWS counterpart, this plugin operates in a **Live/Runtime** mode, fetching pricing data on-demand from the public Azure Retail Prices API.

## Technical Boundaries ("Hard No's")

1.  **No Authenticated Azure APIs**: This plugin MUST NOT require an Azure Subscription, Tenant ID, Client Secret, or `az login`. It strictly consumes the *unauthenticated* `https://prices.azure.com/api/retail/prices` endpoint.
2.  **No Persistent Storage**: The plugin is stateless. While it employs an in-memory TTL cache for performance, it MUST NOT write to a local database (SQLite, BoltDB) or filesystem for long-term storage.
3.  **No Infrastructure Mutation**: The plugin is read-only. It calculates costs based on `ResourceDescriptor` inputs; it never validates if resources actually exist in Azure.
4.  **No Bulk Data Embedding**: We do NOT embed the Azure pricing catalog (which is massive). We fetch data dynamically based on the requested resources. The AKS support calendar (`internal/pricing/aks_calendar.go`) and the VM size spec and retirement tables (`internal/pricing/vm_recommendations_data.go`) are small lookup tables, not a price catalog.

## Data Source of Truth
*   **Financial Data**: [Azure Retail Prices API](https://learn.microsoft.com/en-us/rest/api/cost-management/retail-prices/azure-retail-prices).
*   **Filtering**: Quoted prices use `priceType eq 'Consumption'`. Reservation term totals and savings-plan rates are parsed from the payload and are not returned by an RPC.
*   **Running cost**: `GetActualCost` does not call Cost Management. It scales the public retail monthly quote by hours over 730. Confidence stays in `Source`. An empty process setting leaves the FOCUS record unset.
*   **Zero-cost resources**: Ten Azure resource types with no direct charge return 0 directly with no Retail Prices API request, `HIGH` confidence in `GetActualCost`, and no FOCUS record.

## Interaction Model
*   **Protocol**: gRPC (implementing `finfocus.v1.CostSourceService` and `finfocus.v1.CostParseService`).
*   **Template parsing**: Standalone exported `pkg/bicepparse` (zero `internal/*` imports, zero new external Go modules) parses `.bicep`/`.bicepparam` (`bicep`) and ARM JSON (`arm`) offline with no external CLI or Azure credentials.
*   **Lifecycle**: Orchestrated as a subprocess by FinFocus Core.
*   **Discovery**: Announces its listening port via `stdout` (format: `PORT=XXXXX`).
*   **Telemetry**: Structured JSON logging (via `zerolog`) sent exclusively to `stderr` to avoid corrupting the port discovery channel.
*   **Network Strategy**: "Fetch & Cache".
    *   **Fetch**: HTTP GET with OData filters.
    *   **Cache**: In-memory map with TTL (e.g., 24 hours) to deduplicate lookups for identical SKUs during a single run.
    *   **Resiliency**: Robust retry logic (exponential backoff) for HTTP 429/503 responses.

## Key Technologies
*   **Language**: Go 1.27.3
*   **Transport**: `github.com/hashicorp/go-retryablehttp`
*   **Protocol**: `google.golang.org/grpc`
*   **Spec**: `github.com/rshade/finfocus-spec` (v0.8.11)

## Change Process
*   **OpenSpec**: Behavior changes go through an OpenSpec change (propose, apply, verify, archive). `openspec/specs/` holds current behavior only, and every requirement names the tests that prove it.
*   **Direct fixes**: A contained fix that changes no requirement skips OpenSpec.
*   **History**: `specs/001-*` to `specs/023-*` are frozen Spec Kit features from before v0.1.0.
