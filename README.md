# engineer-factory

Self-hosted AI Engineering Factory (Phase 1). Turns engineering tasks into reviewed PRs via sandboxed agents. **Never auto-merges** — humans always merge.

Design: [`docs/factory-design.md`](docs/factory-design.md) · Build plan: [`docs/phase-1-build-plan.md`](docs/phase-1-build-plan.md)

## Status

| Milestone | Scope | Status |
|---|---|---|
| **M0** Spike | Compose, LiteLLM, adapters, ledger, `make spike` | Merged |
| **M1** Skeleton | API, schema v1, Temporal stub, CLI | Merged |
| **M2** Intake | GitHub webhooks, CLI cancel/inbox, Factory MCP, Claude/Cursor samples | This branch |

## Quick start

```bash
cp .env.example .env
make up && make build
make run-api & make run-worker &
export FACTORY_TOKEN=dev-admin-token-change-me
./bin/factory task create --title "Fix flake"
./bin/factory task list
./bin/factory task inbox
```

## M2 — GitHub + MCP intake

### Webhook

`POST /hooks/github` verifies `X-Hub-Signature-256` with `GITHUB_WEBHOOK_SECRET`.

| Event | Behavior |
|---|---|
| `issues` labeled `factory` (or opened already labeled) | Create task; dedup on `(repo, external_ref=github:issue:owner/name#N)` |
| `issue_comment` / `pull_request_review` / `check_run` | Append events on related task when found |
| Bad signature | `401` |

Fixtures (signed, offline): `tests/fixtures/github/`.

### Chris must configure (no live creds in CI)

1. **GitHub App (preferred)** — permissions per operator manual §2.1: Contents/PRs/Issues/Checks as needed, **no Administration / no merge**. Webhook URL → `https://<host>/hooks/github`, secret → `GITHUB_WEBHOOK_SECRET`. Set `GITHUB_APP_ID`, `GITHUB_APP_INSTALLATION_ID`, `GITHUB_APP_PRIVATE_KEY`.
2. **Fine-grained PAT fallback** — `GITHUB_PAT` or `GITHUB_TOKEN`; repo webhook with same secret. PAT cannot call Checks API.
3. Tunnel (ngrok/cloudflared) if the API is on a laptop.
4. MCP: `make mcp-build`, set `FACTORY_TOKEN`, use `.mcp.json` / `.cursor/mcp.json`.

Live label→task was **not** exercised here (no GitHub credentials).

### CLI

```bash
factory task create|status|list|cancel|inbox
```

### MCP

```bash
make mcp-build
# tools: factory_create_task, factory_task_status, factory_list_tasks,
#        factory_inbox, factory_answer_gate, factory_cancel, factory_tail_run
```

Claude Code: `.mcp.json`, `.claude/commands/factory-fix.md`, `factory-status.md`.  
Cursor: `.cursor/mcp.json`, `.cursor/rules/factory.mdc`.

## M0 spike

```bash
make spike   # SPIKE_MODE=mock by default
```

## Make targets

| Target | Purpose |
|---|---|
| `make up` / `down` | Compose stack |
| `make spike` | M0 fixture |
| `make test` / `lint` | Go + MCP |
| `make mcp-build` | TypeScript MCP server |
| `make build` | Go binaries |

## Auth

- API/CLI/MCP: `Authorization: Bearer <FACTORY_ADMIN_TOKEN>`
- Webhooks: HMAC only (no bearer)

## Invariants

- No merge API or Temporal merge activity.
- Default classification: `confidential`.
