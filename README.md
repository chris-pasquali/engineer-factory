# engineer-factory

Self-hosted AI Engineering Factory (Phase 1). Turns engineering tasks into reviewed PRs via sandboxed agents. **Never auto-merges** — humans always merge.

Design: [`docs/factory-design.md`](docs/factory-design.md) · Build plan: [`docs/phase-1-build-plan.md`](docs/phase-1-build-plan.md)

## Status

| Milestone | Scope | Status |
|---|---|---|
| **M0** Spike | Compose, LiteLLM, adapters, ledger, `make spike` | Merged |
| **M1** Skeleton | API, schema v1, Temporal stub, CLI | Merged |
| **M2** Intake | GitHub webhooks, CLI cancel/inbox, Factory MCP, Claude/Cursor samples | Merged |
| **M3** Runner | Sandbox runner, egress allowlist, adapters, MinIO artifacts | This branch |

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

## M3 — sandbox runner

`factory-runner` pulls a run, provisions a sandbox, clones the repo, injects **only** a short-lived git token and a LiteLLM virtual key, runs an adapter, stores the transcript/diff/command log, pushes `factory/<task>-r1`, and tears the sandbox down. It does **not** open a PR.

| Adapter | `gateway_routable` | `cost_source` |
|---|---|---|
| `claude-code` | yes | `gateway` |
| `native` | yes | `gateway` |
| `cursor-cli` | no | `estimated` |
| `cursor-cloud` | no | `estimated`, refused unless `repo.allow_cursor_cloud` |

Egress proxy default-denies. Allowed: GitHub, the gateway host, and common package registries.

Offline proof (no Docker, no GitHub): `go test ./internal/runner/...` uses a fake sandbox, fake git, and the mock gateway. A real container was **not** started in CI.

### Verify locally with `make up` (Chris)

```bash
cp .env.example .env
# ANTHROPIC_API_KEY or OPENAI_API_KEY for LiteLLM, on the host only
make up
docker build -f deploy/sandbox/Dockerfile -t factory-sandbox:dev .
export FACTORY_SANDBOX=docker
export FACTORY_SANDBOX_NETWORK=<compose network that can reach litellm>
export FACTORY_GIT_TOKEN=<short-lived installation token; contents write; no merge>
export SPIKE_GATEWAY_URL=http://localhost:4000
export SPIKE_VIRTUAL_KEY=<per-run virtual key>
go run ./cmd/factory-runner --sandbox docker --task <task-id> --repo https://github.com/<owner>/<repo>.git --adapter claude-code --simulate-adapters=false
```

Expect a branch `factory/<task-id>-r1` on the remote and no pull request. If Docker is absent the process exits instead of claiming a container ran. `FACTORY_SANDBOX=fake` records the push in memory only.

Artifacts expire after 30 days (`runner.Retain`). Provider keys, the GitHub App private key, and the LiteLLM master key are stripped from the sandbox env.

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
