# AGENTS.md

Context for AI coding agents working on **agenticgo**.

## What this project is

`agenticgo` is a **simplified, self-hosted AI agent gateway in Go**, inspired by
GoClaw (nextlevelbuilder/goclaw) / OpenClaw but intentionally minimal. It is a
**clean-room reimplementation of ideas** — do NOT copy GoClaw code (CC BY-NC).

**Module path:** `github.com/dkr290/agenticgo`

## Scope (what it does)

- **Multiple agents**: each agent is a directory under `AgentsDir` with context
  files `AGENTS.md` (operating instructions), `SOUL.md` (persona), `IDENTITY.md`
  (name/role), `USER.md`, `USER_PREDEFINED.md`, `CAPABILITIES.md`, `HEARTBEAT.md`,
  a `config.json` (per-agent LLM settings: provider/model/temperature/max_tokens/vision,
  nil = inherit, plus `disable_reasoning` (send `reasoning_effort: "none"` —
  required for tool use on reasoning deployments such as Azure gpt-6-astra),
  `enabled_skills`, `enabled_tools`, `enabled_commands`,
  `enabled_builtin_tools` and `observation_inject`), a per-agent `images/`
  dir (reference pictures/screenshots for vision models), and a per-agent
  `workspace/` (tool jail).
  Files that don't exist yet are still listed (empty) in the UI so they can be created.
  The **initial content** for these context files comes from embedded templates
  (`internal/agenttemplates/templates/`, loaded via `go:embed`) rendered by
  `Registry.Create`; after creation they live on disk and are edited via the GUI.
  The default `AGENTS.md` includes general recall/save guidance; `HEARTBEAT.md`
  contains a conditional recurring-check checklist. Both are injected on every
  normal run. HEARTBEAT does not schedule work; cron prompts identify the task.
  Template changes apply to newly created agents, not existing on-disk files.
- **Skills (shared library + per-agent enable)**: a skill is a folder with
  `SKILL.md` (optional YAML-ish front-matter with `name`/`description` + markdown
  instructions). Skills live in **one global library** (`data/skills/`,
  `Registry.SkillsLibraryDir`) — uploaded once from the UI as a ZIP
  (`skills.InstallZip` validates the `SKILL.md`/`name`, derives a slug, and extracts
  path-traversal-safe). They are **never inherited automatically**: each agent
  enables the ones it wants via `config.json` `enabled_skills` (Agents → Skills tab
  in the UI, or `PUT/DELETE /api/agents/{k}/skills/{skill}`); only enabled skills are
  injected into that agent's system prompt.
- **Knowledge base**: per-agent reference documents (`knowledge_docs` table) uploaded
  from the UI. **Full-text indexed over content** (FTS5, `knowledge_docs_fts`) and
  recalled via tools — not bulk-injected: `search_docs` returns `id — title` matches,
  `read_doc` fetches a document's content by id. Both are scoped to the calling agent
  (`GetKnowledgeDocForAgent` filters by agent, so one agent cannot read another's docs).
  Titles are listed in the system prompt so the agent knows to search.
- **Sidebar Web UI** (embedded HTML/JS SPA, no build step) + **WebSocket** API.
  Pages: Overview, Chat, Chat History, Agents (per-agent Files/Skills/MCP Tools/
  Knowledge/Images/Config tabs), Skills, Built-in Tools, MCP Servers,
  Cron, Memory, Knowledge Base, Reports, Providers. Past conversations live on the dedicated
  **Chat History** page (not the sidebar, so long histories don't bloat the
  nav): a table of all sessions (`GET /api/sessions`) with an agent dropdown
  and a name filter, click a row to reopen it in Chat with history loaded,
  Delete button per row (`DELETE /api/sessions/{agent}/{session}`). The
  Overview caps its recent-conversations card at 10 with a link to the full
  page. The chat header's labeled **Conversation** free-text field names new
  conversations; existing ones are reopened from Chat History (there is no
  session dropdown).
- **Agent loop**: LLM may call tools, observe results, iterate (capped).
- **MCP tools**: external MCP servers (stdio or HTTP, e.g.
  kubernetes-mcp-server) are registered in `data/mcp_servers.json` and connected
  **manually** (Connect button / `POST /api/mcp-servers/{id}/connect`) — but the
  Connect action records a persisted stay-connected intent (`ServerConfig.enabled`,
  cleared only by Disconnect / `POST /api/mcp-servers/{id}/disconnect`). After a
  pod restart `Manager.Start` auto-reconnects every `enabled` server with bounded
  exponential-backoff retry (`AGENTICGO_MCP_RECONNECT_ATTEMPTS` default 10,
  `AGENTICGO_MCP_RECONNECT_INTERVAL_SECONDS` default 5 base, capped at 60s) so
  cron-triggered agents aren't left without their MCP tools; a server that
  exhausts its budget keeps `enabled` and surfaces the error in its status, but
  the loop stops until the next Connect/restart. On connect, `internal/mcp`
  discovers the server's tools and caches them namespaced as
  `mcp_<server>_<tool>` (in-memory only — there is deliberately no on-disk tool
  cache, so discovery re-runs on each connect). Agents then enable exactly the
  tools they may use via `config.json` `enabled_tools` (Agents → MCP Tools tab,
  or `PUT/DELETE /api/agents/{k}/custom-tools/{name}`); only enabled tools enter
  the per-run registry, so anything else is invisible to the model and rejected
  at dispatch. Calls delegate to `mcp.Manager.CallTool` (which lazily reconnects
  a configured-but-disconnected server; failures come back as error strings the
  model can read — a dead server never breaks chat). Tool names resolve back by
  longest-prefix matching against known server names, so underscores in tool
  names are safe. Built-in tools stay gated by the global
  `AGENTICGO_TOOL_ALLOWLIST`; MCP tools are purely additive per agent.
- **LLM providers**: OpenAI-compatible endpoints only (Ollama / LM Studio / vLLM /
  OpenAI / Azure Foundry's OpenAI-compatible endpoint), behind a `llm.Provider`
  interface. The agent loop itself runs on the **Microsoft Agent Framework**
  (`github.com/microsoft/agent-framework-go`): per run, `maf.NewChatAgent`
  composes the OpenAI provider with the system prompt, the gated tool set,
  and MAF's `toolautocall` middleware as the tool loop
  (`MaximumIterationsPerRequest` = `AGENTICGO_MAX_ITERATIONS`). History stays in
  SQLite via a `HistoryProvider` bridge (`internal/maf`) — MAF sessions never own
  conversation state. The bridge checkpoints completed tool rounds atomically
  before the next completion, retaining them on failure/cancellation; only the
  successful response tail is saved by `HistoryProvider.Invoked`. Incoming
  multimodal messages are preserved and their text is saved once by `Invoking`.
  MAF (v0.3.x) owns request translation, streamed tool-call assembly
  (packed/interleaved/terminal-chunk calls, upstream #1349) and the tool loop;
  it checks cancellation before dispatch and preserves completed tool outcomes
  when a batch is cancelled. Fetched images remain in context throughout the
  run via the `toolLoop` retention middleware (the one remaining
  agenticgo-specific adapter).
  Tool-round updates remain incremental even with non-streaming model requests,
  allowing SQLite checkpoints before later failures. All tools are MAF
  `tool.FuncTool`s: built-ins and core
  memory/docs tools are `functool` typed funcs (schema derived from the args
  struct), MCP tools wrap `Manager.CallTool` (namespaced `mcp_<server>_<tool>`,
  lazy reconnect, soft-fail). Named provider configs are managed
  from the UI, persisted to `data/providers.json` (nothing is seeded — a
  provider is created manually from the UI before anything can chat). A chat
  request may override the provider (`wsMessage.Provider`); each
  agent's `config.json` may pin a provider/model/temperature/max_tokens too
  (per-request override > agent config > default);
  `agent.ProviderLookup` (`providers.Store.GetLLM`) resolves names.
  Each provider picks its wire API (`api`: `chat_completions` default, or
  `responses` → MAF `NewResponsesAgent` with store disabled, so history stays
  SQLite-owned). Use `responses` for reasoning models that reject function
  tools on Chat Completions (e.g. Azure gpt-6.1-sol, which also rejects
  `reasoning_effort: none`). Endpoint error messages are appended to the
  bare SDK status error (`apiErrorDetail`).
  **API keys are encrypted at rest** (`internal/crypto`, AES-256-GCM, `enc:v1:`
  envelope in the JSON) using a key from `AGENTICGO_SECRET_KEY` (base64, 32 bytes)
  or a generated `data/secret.key` (0600). Keys are decrypted transparently on
  load, so callers and the UI still work with plaintext; legacy plaintext keys in
  `providers.json` are migrated on first boot. Transient LLM failures (429/5xx)
  are retried per request via `AGENTICGO_LLM_MAX_RETRIES` (default 5, 0 = SDK
  default 2; wired `config` → `providers.Store.SetMaxRetries` →
  `OpenAIProvider.SetMaxRetries` → `option.WithMaxRetries` in
  `RequestOptions()`). The SDK honors `Retry-After`, so a handful of retries
  rides out a saturated Azure OpenAI TPM window — large contexts re-send the
  whole prompt once per tool round, which burns tokens-per-minute fast.
- **Logging**: `internal/logger` defines a small `Logger` interface (Info/Error/
  Debug/Warn with slog-style key/value pairs) backed by stdlib `log/slog`
  (human-readable text to stderr). Set `AGENTICGO_DEBUG=true` to enable debug
  level. Wired into the providers/LLM path (`providers.Store.SetLogger`,
  `llm.OpenAIProvider.SetLogger`), MCP (`mcp.Manager.SetLogger`) and the HTTP
  server (`server.Server.SetLogger`): API handler errors are always logged at
  error level when they are 5xx (Huma never logs handler errors itself — it
  only writes them into the response body), 4xx rejections are debug-level, and
  a per-request access line (method/path/status/duration) is debug-level only.
  Other packages keep `logger.Nop()` until adopted.
  Secrets are redacted (`****` + last 4) before logging.
- **Built-in tools**: `read_file`, `write_file`, `list_files`, `exec` — MAF
  `functool` typed funcs in `internal/tools` (schema derived from the args
  struct via `jsonschema` tags). The `exec`
  tool's safe commands come from `AGENTICGO_EXEC_ALLOWLIST`; additional dangerous
  commands (`AGENTICGO_EXTRA_EXEC_COMMANDS`) are enabled per agent. The global
  `AGENTICGO_TOOL_ALLOWLIST` is the ceiling for which built-ins exist at all;
  an agent may **narrow** its own set via `config.json` `enabled_builtin_tools`
  (nil = inherit the global allow-list, the common case; a list = exactly those;
  `[]` = no built-ins — Agents → Built-in Tools tab, or
  `GET/PUT/DELETE /api/agents/{k}/builtin-tools[/{name}]`). Narrowing can never
  exceed the global ceiling, and the always-on core tools are unaffected. The
  Built-in Tools page is served from a static catalog (`tools.BuiltinTools`),
  not a runtime registry.
- **Vision / images**: a provider can be flagged `vision` (its model understands
  images — set manually, there's no reliable API to detect it). An agent's
  `config.json` `vision` tri-state overrides it (nil = inherit) for when the agent
  pins a different model. When the effective provider is vision-capable, the UI
  enables the per-agent **Images** tab (`data/agents/<key>/images/`) and the chat
  attach button; attached images go over the WS as names, are read into base64
  data-URLs, and sent as OpenAI `image_url` content parts. Non-vision models have
  attach blocked up front and any images dropped in `Engine.Run`, so they never
  error. Resolution: `Engine.EffectiveVision` (agent override > provider flag).
- **Reports (published, read-only)**: files an agent writes to `reports/` in its
  workspace (via `write_file`) are published so notifications can link to the
  full report: `GET /reports/{key}/{name}` renders one as a standalone HTML
  page (goldmark, GitHub-flavored Markdown; other extensions as `<pre>` text),
  `GET /api/agents/{key}/reports` lists them newest first (with `url` /
  `raw_url`), and `GET /api/agents/{key}/reports/{name}` returns the raw file
  as `text/plain`. The **Reports** page (sidebar → Data) picks an agent from a
  dropdown and lists its reports with Open/Raw links. The page's template and
  stylesheet are plain files in `internal/server/reportpage/`, embedded with
  `go:embed` (not served directly). Only
  regular, non-hidden files directly in `reports/` count; the newest
  `AGENTICGO_REPORTS_KEEP` (default 5, 0 = keep all) by modification time are
  kept — `Registry.PruneReports` runs before and after every `Engine.Run` and on
  the retention sweeper. A pruned report's link returns 404 explaining the cap.
- **Security**: filesystem tools use `os.Root` to enforce the workspace boundary,
  including symlinks. Standard `exec` commands run through Linux bubblewrap with
  only a writable workspace/private tmp, read-only system binaries/libraries,
  clean environment and isolated network. Bubblewrap/user namespaces are required;
  sandbox failure never falls back to direct execution. `find` subprocess actions
  are rejected. Commands remain gated by `AGENTICGO_EXEC_ALLOWLIST` and the tool allow-list.
  Extra, dangerous commands (e.g. `kubectl`, `git`) are declared via
  `AGENTICGO_EXTRA_EXEC_COMMANDS` but are **never** runnable until an agent enables
  them via `config.json` `enabled_commands` (Agents → Extra Dangerous Exec Commands
  tab); `Engine.runTools` re-checks per run. Enabled extras run from the agent's
  workspace with process/container privileges, PATH, network and mounted credentials,
  so image-installed kubectl/git remain usable. Context-file names are validated
  against an allow-list (`validContextFile`) to prevent path traversal; agent keys are
  validated (`ValidKey`) since they're used as directory names.
- **Memory**: SQLite (`modernc.org/sqlite`, no cgo). Two kinds, scoped **per agent**:
  - `knowledge` — curated durable learnings. Full-text searchable via an FTS5
    virtual table (`knowledge_fts`, kept in sync by triggers) and the
    `memory_search` tool. A recent subset is injected via `AGENTICGO_KNOWLEDGE_INJECT`
    (default 25, 0 disables injection while preserving searchable memory). The agent writes
    durable facts itself via the always-on `memory_save` tool (complementing the
    background `Evolve` pass); `AddKnowledge` dedupes exact matches per agent and caps
    entries at 500 bytes. Entries carry IDs (`KnowledgeEntry`) and can be deleted from
    the Memory tab (`DELETE /api/agents/{k}/knowledge/{id}` → `store.DeleteKnowledge`).
    Self-educated knowledge can optionally be retention-bounded
    (`AGENTICGO_KNOWLEDGE_TTL_DAYS` / `AGENTICGO_KNOWLEDGE_KEEP`, both default 0 = off;
    e.g. 365 / 1000) via `store.PruneKnowledge`. Pruning runs lazily at the start of
    an agent's own `Run` AND on a background sweeper (`Engine.StartRetentionSweeper`,
    wired in `main.go`) so expired rows are deleted on a schedule even for idle agents.
    The sweeper interval is `AGENTICGO_RETENTION_SWEEP_MINUTES` (default 60; 0 = off) and
    it only ever starts when at least one retention knob (including
    `AGENTICGO_REPORTS_KEEP`) is non-zero — with all of them
    at 0 there is nothing to expire, so no sweeper runs. Retention is separate from
    `knowledge_docs` (GUI-uploaded), which is never auto-pruned.
  - `observations` — high-churn, timestamped findings from recurring agents (e.g. a
    k8s cron watcher). Retention-pruned (`ObservationTTLDays` / `ObservationKeepLatest`),
    on each run and on the same background sweeper as knowledge.
    Recorded via the `record_observation` tool. How many recent observations are
    injected into the prompt each run is configurable: per agent via `config.json`
    `observation_inject` (nil = inherit), else the global `AGENTICGO_OBSERVATION_INJECT`
    (default 1 = only the latest; 0 = none; N>1 renders a `## Recent Observations`
    block, newest first) — a monitor that diffs run-over-run uses the last few.
  These **core agent tools** (`memory_search`, `memory_save`, `record_observation`,
  `search_docs`, `read_doc`, `list_agent_images`, `fetch_agent_image`,
  `current_time`) are built per-run in `Engine.runTools` (scoped to the
  agent) and registered unconditionally — they are not gated by
  `AGENTICGO_TOOL_ALLOWLIST` and cannot be disabled per agent. They are listed
  read-only on the Built-in Tools page via `GET /api/tools/core` (single source of
  truth: `tools.CoreTools()`).
- **Per-run tool set**: `Engine.runTools` composes every tool a run sees —
  core memory/docs tools, workspace-jailed built-ins (narrowed per agent), exec
  (safe + enabled extra commands), and enabled MCP tools — into one
  `[]tool.Tool` slice handed to the MAF agent, whose `toolautocall` middleware
  can only invoke what it was given: a tool absent from the slice is invisible
  to the model and unreachable at dispatch, by construction.
- **Self-evolution (simplified)**: `Engine.Evolve` extracts learnings from a session
  into the agent's knowledge store; re-injected into its system prompt.
- **Cron**: `internal/cron` is a real scheduler — jobs are persisted to
  `data/cron.json`, armed via `robfig/cron`, and each enabled job runs
  `Engine.Run` with the job's prompt on its own `cron-<id>` session. The Cron
  page shows live status (armed/next run). (Cron graduated from the old
  in-memory `internal/scaffold` to a real executor, like MCP did before it.)

## Reliability invariants

- Agent config mutations use `Registry.MutateConfig` to serialize the complete
  read-modify-write and `internal/atomicfile` for persistence. Invalid config files
  must error rather than inherit wider permissions. The Config UI uses
  `PUT /api/agents/{key}/llm-config` to preserve capability settings; `/config`
  remains the full-replacement API.
- Turns are serialized per agent/session. History replay restores tool-call metadata
  and omits incomplete exchanges at window boundaries or after cancellation.
- WS reads continue during a run. `kind: cancel` (optional request ID) cancels it;
  terminal events include `cancelled`. Disconnect/shutdown cancels active runs.
- MCP subprocess lifetime belongs to the SDK session, not the Connect HTTP context.
  Failed/missing sessions are valid manager states; never dereference them blindly.
- The MCP stay-connected intent (`ServerConfig.enabled`) is set only by Connect and
  cleared only by Disconnect; `Update`/`Delete` never silently change it. The
  auto-reconnect loop is bounded (`AGENTICGO_MCP_RECONNECT_ATTEMPTS`) and must stop
  on Disconnect/Delete/shutdown. There is no on-disk tool cache.
- Each retention limit is independent: observations default to 14 days / 200 rows,
  knowledge to 0 / 0. A zero TTL disables age pruning even with a positive count cap.
- Cron skips overlapping executions of the same job and cancels/waits on shutdown.
- REST document reads/deletes must include the agent key in the SQL predicate.
- Agent-written files are never served as active HTML. Reports resolve through
  `os.Root` (workspace → `reports/`), names must be a single plain segment
  (`ValidReportName`), and only regular files are read — symlinks and
  directories are not found. The raw API is always `text/plain` + `nosniff`;
  the rendered page relies on goldmark's safe defaults (raw HTML dropped,
  `javascript:`/`data:` links neutralized) plus a CSP of `default-src 'none'`
  with the page stylesheet allowed by hash. Keep both when changing either.

## Architecture map (how it fits together)

- `cmd/agenticgo/main.go` — wiring: config → agents.Registry (no agent is
  seeded; agents are created from the UI once a provider is configured) →
  store → providers.Store (not seeded; created from the UI) →
  mcp.Manager + cron.Scheduler → agent.Engine → server. Tools are composed
  per run by the engine; there is no process-global tool registry.
  The cron scheduler is started after the engine exists and stopped on shutdown.
- `internal/agents` — file-based agent CRUD + context files. `Registry` owns the
  `AgentsDir`. `Agent.SystemPrompt()` composes context files. `Registry.Create`
  seeds the initial context files from `internal/agenttemplates`.
  `reports.go` lists, reads and prunes the published workspace `reports/`.
- `internal/agenttemplates` — embedded (`go:embed`) initial context-file
  templates (`templates/*.md`); `Render(name, Data)` substitutes `{{.Name}}` /
  `{{.Role}}` for SOUL.md / IDENTITY.md.
- `internal/skills` — `Load(skillsDir)` → `[]Skill`; `Prompt(skills, enabled)` →
  system-prompt section.
- `internal/mcp` — MCP client: JSON-persisted server registry
  (`data/mcp_servers.json`), manual connect/disconnect, tool discovery cache,
  namespaced `CallTool` with lazy reconnect (`github.com/modelcontextprotocol/
  go-sdk/mcp`, stdio `CommandTransport` + HTTP `StreamableClientTransport`).
- `internal/providers` — named OpenAI-compatible provider configs in
  `data/providers.json`; `GetLLM(name)` resolves names (empty = default).
- `internal/cron` — cron scheduler: JSON-persisted job registry
  (`data/cron.json`), `robfig/cron` for scheduling, each enabled job runs
  `Engine.Run` on its own `cron-<id>` session.
- `internal/agent` — `Engine` resolves an agent, builds the system prompt
  (base + context files + skills + per-agent knowledge) and runs the MAF
  agent loop, persisting turns under `(agent, session)`. `runTools` composes
  the per-run tool set (core memory/docs tools, workspace-jailed built-ins
  narrowed by `enabled_builtin_tools`, exec with enabled extra commands,
  enabled MCP tools) whose slice serves both the LLM request and dispatch.
  `SetProviderLookup` enables per-request provider overrides;
  `SetMCPManager` enables per-agent MCP tools.
- `internal/maf` — framework integration: `NewChatAgent` composes MAF's OpenAI
  provider and toolautocall and retains run-scoped images across tool rounds
  (`toolLoop`, the one remaining adapter). MAF (v0.3.x) owns streamed tool-call
  assembly and dispatch cancellation, preserving completed tool-batch results
  itself. The SQLite `HistoryProvider` and checkpoint middleware own persistence
  and history repair. Also contains `llm.Message` ↔ `message.Message`
  translation, the MCP FuncTool wrapper, and the user-message builder.
- `internal/server` — all REST routes are **Huma operations** registered in
  `routes.go` via `huma.Register` on a stdlib `http.ServeMux` (adapter
  `github.com/danielgtaylor/huma/v2/adapters/humago`), so `/openapi.json`,
  `/openapi.yaml` and the docs UI at `/docs` are generated from the actual
  handlers. Shared request/response types live in `types.go` (with
  `doc`/`example` tags); handler helpers that need non-trivial logic live as
  `*Server` methods in `server.go`. Errors are `huma.Error4xx/5xx`; the MCP
  connect failure keeps the legacy `{"error","server"}` 502 body via the
  custom `connectError` (`huma.StatusError` + `ContentTypeFilter`). Optional
  request-body fields carry `omitempty` or Huma 422-rejects requests the UI
  sends. The `/ws` WebSocket chat, the rendered report page
  (`/reports/{key}/{name}`, `reports.go`) and the embedded SPA stay on the
  plain mux.
  The agent key (and optional provider name) flows through WS messages and
  API paths.
- `internal/store` — SQLite. `messages`, `knowledge`, and `observations` tables all
  have an `agent` column; `knowledge_fts` is an FTS5 virtual table kept in sync by
  triggers; `migrate` is idempotent for older DBs.

## Data layout on disk

```
data/
  agenticgo.db                 # SQLite (messages + knowledge + observations, per-agent)
  providers.json               # named OpenAI-compatible provider configs
  mcp_servers.json             # MCP server definitions (MCP tools)
  cron.json                    # cron job definitions (persisted, executed by internal/cron)
  workspace/                   # fallback tool jail
  skills/                      # GLOBAL skills library (upload once; enabled per agent)
    <skill>/SKILL.md
  agents/
    <key>/
      SOUL.md AGENTS.md IDENTITY.md
      USER.md USER_PREDEFINED.md CAPABILITIES.md HEARTBEAT.md
      config.json                 # per-agent LLM settings + enabled_skills
                                  #   + enabled_tools (MCP tools)
                                  #   + enabled_commands (extra dangerous exec cmds)
                                  #   + observation_inject (recent-observation count)
      images/                  # reference images for vision models (Images tab)
      workspace/               # per-agent tool jail
        reports/               # published reports (Reports page, /reports/<key>/<file>;
                               #   newest AGENTICGO_REPORTS_KEEP kept)
```

## Explicit non-goals (do not add without being asked)

- Multi-tenancy, RBAC, per-user anything
- Messaging channels (Telegram/Discord/Slack/WhatsApp/etc.)
- Agent teams / delegation / task boards
- PostgreSQL, pgvector, knowledge graph
- Multiple provider adapters up front (keep the interface, add only if asked)

## Planned next phases (from the README roadmap)

1. ~~**Phase 3 — MCP client**~~ **(done)**: `internal/mcp` integrates
   `github.com/modelcontextprotocol/go-sdk/mcp` (stdio + HTTP). Tools are
   discovered on manual Connect, namespaced `mcp_<server>_<tool>`, and enabled
   per agent via `config.json` `enabled_tools` (Agents → MCP Tools tab) —
   separate from the built-in `AGENTICGO_TOOL_ALLOWLIST`, which still gates the
   system tools.
2. **Phase 5a — Docker (done)**: multi-stage `Dockerfile` builds a static binary;
   the Debian runtime runs the Go binary directly as PID 1, as UID/GID 10001,
   with bubblewrap, health checks, and persistent `/data`. `.dockerignore` excludes
   runtime data and local Git files.
   Standard exec additionally needs namespace support from the container runtime;
   enabled dangerous extras use the container's PATH/network/mounted credentials.
3. **Phase 5b — k8s**: manifests for Deployment + PVC (for the data dir) + Service
   (+ optional Ingress) remain on the roadmap. Single instance per data directory.

Per-agent workspaces are wired into the tool loop.

## Tech choices (keep these)

- **Go 1.26+**. Stdlib-first.
- API framework: `github.com/danielgtaylor/huma/v2` on the **humago** adapter
  (stdlib `http.ServeMux`) — OpenAPI 3.1 + docs UI at `/docs` are
  self-generated. (chi was replaced by Huma; the router is now stdlib.)
- Agent framework: `github.com/microsoft/agent-framework-go` — the agent loop,
  tool auto-invocation (`toolautocall`), and tool plumbing (`functool`) run on
  it. Framework integration code lives in `internal/maf` (chat composition,
  image retention, history bridge, message translation, MCP wrapper). The
  engine and typed tools also use MAF's public message/tool APIs.
- LLM client: `github.com/openai/openai-go/v3` (official SDK, Chat Completions
  API with base-URL override — works with Ollama / LM Studio / LocalAI / vLLM /
  OpenAI / Azure Foundry's OpenAI-compatible endpoint). The engine passes
  endpoint credentials to MAF via `OpenAIProvider.RequestOptions`; the old
  hand-rolled streaming provider was removed in the MAF migration.
- Router: stdlib `http.ServeMux` (via the Huma humago adapter; chi was removed).
- WebSocket: `github.com/coder/websocket`.
- SQLite: `modernc.org/sqlite` (no cgo — static binary / k8s friendly).
- Config: **env vars only** (12-factor). See `internal/config`.
- DI: **manual wiring in `cmd/agenticgo/main.go`** — no FX/DI framework yet.
- UI: plain HTML/JS embedded with `go:embed` in `internal/server/web/` (must live
  inside the `server` package for the embed pattern to resolve).
- Markdown rendering (report pages only): `github.com/yuin/goldmark` with the
  GFM extension, in its default safe mode — never enable `html.WithUnsafe()`.

## Conventions

- Standard Go layout: `cmd/` entry points, `internal/` app code.
- One package = one responsibility. Small interfaces. Accept interfaces, return structs.
- Always check and wrap errors with `fmt.Errorf("...: %w", err)`.
- Use `context.Context` for cancellation/timeouts.
- Keep functions small. Table-driven tests when adding tests.
- Run `gofmt -w .`, `go vet ./...`, and `go build ./...` before considering a change done.

## Build / run / test

```bash
go build ./...                              # compile
go vet ./...                                # vet
go test -race ./...                          # Go regression tests
node --test internal/server/web_test.cjs     # SPA event-flow regression tests
go build -o agenticgo ./cmd/agenticgo       # binary
AGENTICGO_ADDR=:18099 ./agenticgo           # run
curl localhost:18099/healthz                # health
curl localhost:18099/api/agents             # list agents
curl -X POST localhost:18099/api/chat \
  -H 'Content-Type: application/json' \
  -d '{"agent":"demo","message":"hello"}'   # non-streaming chat (REST)
```

## Key files

- `cmd/agenticgo/main.go` — wiring
- `internal/agent/agent.go` — `Engine` (provider resolution, system prompt,
  retention, `Evolve`) + `run_maf.go` (the MAF agent loop + one-shot runs)
- `internal/maf/` — framework bridge: `chat.go` (MAF composition, run-scoped
  image retention), `history.go` (HistoryProvider, atomic checkpoints +
  translation), `mcp.go` (MCP tool FuncTool)
- `internal/agents/agents.go` — agent registry + context files
- `internal/agents/reports.go` — published workspace reports: list/read
  (`os.Root`, regular files only) and `PruneReports` (newest N)
- `internal/agenttemplates/agenttemplates.go` — `go:embed` initial context-file templates (`templates/`)
- `internal/skills/skills.go` — SKILL.md loader + prompt composition
- `internal/providers/providers.go` — named provider configs (JSON store)
- `internal/crypto/crypto.go` — AES-256-GCM encryption of secrets at rest (`AGENTICGO_SECRET_KEY` or `data/secret.key`)
- `internal/logger/logger.go` — minimal `Logger` interface + slog backend (debug via `AGENTICGO_DEBUG`)
- `internal/cron/cron.go` — cron scheduler: JSON-persisted jobs + `robfig/cron` runner
- `internal/mcp/mcp.go` — MCP client manager (server registry, discovery, `CallTool`)
- `internal/llm/{llm,openai}.go` — provider interface + endpoint config
  carrier (`OpenAIProvider.RequestOptions`, `ListModels` for the Providers UI)
- `internal/tools/{fs,exec,memory,time,catalog}.go` — functool built-ins
  (filesystem jail, allow-listed exec), core memory/knowledge/utility tools
  (`memory_search`, `memory_save`, `record_observation`, `search_docs`,
  `read_doc`, `list_agent_images`, `fetch_agent_image`, `current_time`),
  `CoreTools()` + `BuiltinTools()` metadata for the UI
- `internal/store/store.go` — SQLite schema + queries (per-agent; FTS5 knowledge +
  observations)
- `internal/server/server.go` — wiring (humago adapter on stdlib mux), `/ws`
  streaming chat, embedded SPA, and shared handler helpers
- `internal/server/routes.go` — every REST endpoint as a `huma.Register` operation
- `internal/server/types.go` — shared request/response types (`doc`/`example`
  tags feed the generated OpenAPI spec)
- `internal/server/reports.go` — rendered report page (`/reports/{key}/{name}`,
  goldmark + strict CSP) and report URL/error helpers; its template and
  stylesheet live in `internal/server/reportpage/` (`go:embed`)
- `internal/server/web/index.html` — the whole UI (single file, no build step)
