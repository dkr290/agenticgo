---
name: castai
description: Inspect and query Cast AI clusters, nodes, autoscaler policies, pricing, and cost reports via the Cast AI OpenAPI MCP tools. Read-only by default.
---

# Cast AI (`castai` MCP)

Use the `castai` MCP tools directly (`mcp_castai_*`): `search-endpoints`, `list-specs`, `list-endpoints`, `get-endpoint`, `get-server-variables`, and `execute-request`.

## Required workflow (follow in order)

Never guess API paths, query parameters, or spec `title` values:

1. **Discover**: Call `mcp_castai_search-endpoints` with targeted keywords (e.g. `external-clusters`, `efficiency`, `autoscaler`, `evictor`, `cost`). Use `mcp_castai_list-specs` only if unsure which spec applies; avoid `mcp_castai_list-endpoints` on large specs unless search misses.
2. **Inspect**: Call `mcp_castai_get-endpoint` for **only the 1–2 endpoints you will call** (exact `title`, `method`, `path` from step 1). Each response embeds ~10 KB+ of OpenAPI schemas, so never fetch schemas speculatively.
3. **Execute**: Call `mcp_castai_execute-request` with the exact `title` and a `harRequest` object.

## Key OpenAPI specs

- `CAST.AI API documentation (reference)` — clusters (`/v1/kubernetes/external-clusters`), nodes, rebalancing, cluster/agent status
- `Reporting (reference)` — cluster, namespace, and workload cost & efficiency reports
- `Cluster Autoscaler (reference)` — autoscaler policies and node templates
- `Workload Eviction (reference)` — Evictor config and eviction status
- `Pricing (reference)` — instance pricing
- `Inventory (reference)` — cluster resource inventory

(Other specs — `Organization Management`, `Database Optimizer`, `Patching Engine`, `External Connections`, `Kent`, `Omni provisioner` — are discoverable via `mcp_castai_list-specs`.)

## Base URL & HAR rules

- **Regional server**: Cast AI serves `https://api.cast.ai/` (US/default), `https://api.eu.cast.ai/` (EU), and `https://api.india.cast.ai/` (India). Use the region given in the agent's context or by the user; otherwise check `mcp_castai_get-server-variables` and default to `https://api.cast.ai/` (fall back to `https://api.eu.cast.ai/` if org lookup returns unauthorized/empty on an EU org).
- **`harRequest`**: set lowercase `method` (e.g. `"get"`), full `url` (`<baseUrl><path>` with path params substituted), and `queryString` as `[{"name": "...", "value": "..."}]` (do not duplicate query params in `url`). Pass the exact spec `title`.
- **Auth**: Never invent `X-API-Key` or `Authorization` headers — the MCP server injects credentials.

## Safety & output rules

1. **Read-only (`get`) by default.** `mcp_castai_execute-request` can invoke destructive `post`/`put`/`patch`/`delete` actions (cluster delete/disconnect/hibernate, node drain/delete, autoscaler policy changes):
   - In monitoring, cron, or read-only observer runs: **strictly `get` only**.
   - In interactive chat: never run non-`get` methods unless the user explicitly requested the mutation and confirmed the exact target and action.
2. **Secrets**: Never call token/credential-script endpoints unless explicitly requested, and never output returned tokens, API keys, or credentials.
3. **Summarize**: Extract key status/cost/node fields instead of dumping raw JSON.
