# engineer-factory

Self-hosted AI Engineering Factory (Phase 1). Turns engineering tasks into reviewed PRs via sandboxed agents. **Never auto-merges** — humans always merge.

Design: [`docs/factory-design.md`](docs/factory-design.md) · Build plan: [`docs/phase-1-build-plan.md`](docs/phase-1-build-plan.md)

## Status

| Milestone | Scope | Status |
|---|---|---|
| **M0** Spike | Compose, LiteLLM, adapters, ledger, `make spike` | Merged |
| **M1** Skeleton | API, schema v1, Temporal stub, CLI | Merged |
| **M2** Intake | GitHub webhooks, CLI cancel/inbox, Factory MCP, Claude/Cursor samples | Merged |
| **M3** Runner | Sandbox runner, egress allowlist, adapters, MinIO artifacts | Merged |
| **M4** Orchestration | One Temporal workflow per task, gates, SLAs, open PR | Merged |
| **M5** Router | Difficulty, tiers, escalation, virtual-key budgets | Merged |
| **M6** Verification | Sandbox checks, scanners, fixer loop, PR findings | Merged |
| **M7** Notifications | Email and Telegram for gates, budget, and reminders | Merged |
| **M8** Dashboard | Tasks, gates, cost, routing, workflow review | Merged |
| **M9** Ops | Backups, retention, persistent kill switch, exit bar | Merged |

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

## M4 — Temporal and gates

One durable workflow per task (`task-<id>` on queue `factory-task`): classify, optional plan approval, implement, rebase, verify, advisory review, open a pull request, then `pr_review`. Templates: `workflows/standard.yaml` and `workflows/plan-then-execute.yaml`. A template without `pr_review`, or with a merge step, is rejected.

| Gate | Behavior |
|---|---|
| `pr_review` | Always last. Cannot be removed. 4h SLA notifies; 2 day reminder. The workflow keeps waiting and does not merge. |
| `plan_approval` | Only on `plan-then-execute`. 4h. |
| `ask_human` | 2h, then `needs_human`. |
| `budget` | Hard stop. 4h. |
| `outcome_review` | Recorded when the task moves to `needs_human`. |

Watchdogs: heartbeat 5m (stuck implement → escalate → `needs_human`), gate SLA 4h, ask-human 2h, PR reminder 2 days. Activity retries use Temporal's retry policy (3 attempts) plus one explicit implement retry after an escalation hook. Concurrency caps are 3 running tasks per repo and 10 open factory PRs. Overlapping predicted files are marked to serialize. A rebase conflict goes to the fixer, then `needs_human` if it remains.

Signals: `gate_decision` `{type, decision}`, `cancel`. Answering a gate or cancelling a task on the API sends that signal when Temporal is connected.

Offline proof: `go test ./internal/orchestrator/...` uses the Temporal test environment and a fake code host. The 5-minute heartbeat timer is armed beside each role activity and cancelled when the activity returns; a stuck implement is represented in the test environment by `ErrHeartbeatLost` because that environment cannot advance virtual time while an activity goroutine is blocked. A live Temporal server, a real GitHub pull request, and a human merge were **not** run here. With `make up`, the Temporal UI is `http://localhost:8088`.

The worker opens a PR only when `GITHUB_TOKEN` or `GITHUB_PAT` is set, then stores `pr_url`. Otherwise the open-PR activity fails and the task becomes `needs_human`. There is no merge method on the code host. Gates opened by the workflow are written to the `gate` table.

## M5 — router and budgets

`internal/router` classifies a task (heuristics, plus an optional LLM hook that stays unwired offline), matches `routing/default.yaml` first-hit, and picks a model from `routing/tiers.yaml` (T0–T3, with planner/reviewer/summarizer role tiers). Data classification is applied before cost. Empty classification is treated as `confidential`. Restricted repos only get self-hosted models. A confidential repo cannot use a provider that is not approved and zero-retention. A cross-vendor reviewer is allowed only when both providers are zero-retention.

Per-task caps are optional. There is no default cap. A cap lower than the route's run budget, or a virtual-key charge past the hard limit, opens the `budget` gate. The workflow asks the mail hook to email Chris; with no SMTP configured the activity returns `unsent` and the gate still opens. LiteLLM `POST /key/generate` is implemented but used only when a master key is configured. Tests use an in-process ledger and `httptest`. Self-hosted models record tokens at $0.

The quality ladder is separate from gateway fallback: verifier/implement failure climbs `ladder` and the last rung is `human`.

Offline proof: `go test ./internal/router/... ./internal/orchestrator/...`. A live LiteLLM proxy, a real virtual key, and a delivered email were **not** run.

## M6 — verification and scanners

Before a pull request, the workflow runs setup, build, lint, typecheck, test, diff-scope, then gitleaks, Semgrep, OSV-Scanner, and Trivy. Findings are stored as a JSON artifact and copied into the PR body with a risk label (`low` / `medium` / `high`). Risk does not merge.

Blocking policy: a secret, or a critical OSV/Trivy finding, stops the pull request. A Semgrep high finding gets one fixer round, then the PR opens flagged. Code-host CI red gets two fixer rounds, then `needs_human`. `factory repo init` drafts `factory.yaml` with classification `confidential` and does not call GitHub. The sandbox image prefers `.devcontainer` when that file is present.

`make sandbox` installs Semgrep, gitleaks, OSV-Scanner, and Trivy into `factory-sandbox:dev`. The pipeline still pattern-matches the diff and does not execute those binaries. A live scanner run and a GitHub check-run subscription were **not** executed.

## M7 — notifications

Email is the always-on channel when `FACTORY_SMTP_HOST`, `FACTORY_SMTP_FROM`, and `FACTORY_SMTP_TO` are set. Telegram is sent only when `FACTORY_TELEGRAM_BOT_TOKEN` and `FACTORY_TELEGRAM_CHAT_ID` are both set; otherwise that channel is skipped. Events: gate open, `ask_human`, `needs_human`, budget, PR ready, gate SLA (4h), ask-human SLA (2h), and the 2-day PR reminder.

Messages are redacted (cloud keys, `ghp_` tokens, bearer tokens, private keys) before send. The SMTP password and the bot token are not copied into the body. The same task and signal is deduped for an hour. More than 10 sends in a minute are dropped. Answering a gate acknowledges that signal. Links include the task id for MCP.

No SMTP server or Telegram bot is configured in CI, so delivery is **not** verified. Tests use an in-memory sender and `httptest`.

## M8 — dashboard

Next.js app in `services/dashboard`. Sample pages cover overview (NeedsHuman), tasks, approvals (`pr_review`, `plan_approval`, `ask_human`), usage, providers, routing/budgets, and workflows. Sign-in stores the existing factory bearer token in the tab. Workflows must keep `pr_review`, cannot contain a merge step, and custom steps are container images. Activation is propose, then a second acknowledgement. The kill switch posts `/v1/controls/kill` and does not merge.

`npm test` covers the workflow rules, the merge refusal, and the authenticated post helper. The UI screenshots in the pull request are of the sample data. Sign-in stores the factory bearer token for the tab. Approve, answer, and kill-switch actions POST through `/api/factory` to `FACTORY_API_URL`. That URL, Langfuse, and a live operator session were **not** required for the tests.

## M9 — ops hardening

`make exit-bar` prints the MVP checklist. Offline checks cover concurrency (3 running per repo, 10 open PRs per team), 30-day retention, the kill switch returning gateway 403, the backup RPO/RTO budget, no merge call, confidential-by-default, a blocking secret finding, the `container-step` workflow, paired migrations, and the container/secrets review. Live GitHub, Langfuse, a real Postgres restore, and LiteLLM key revocation stay **unverified**.

Runbook: [`docs/ops-runbook.md`](docs/ops-runbook.md). Command corrections against the operator manual: [`docs/operator-commands.md`](docs/operator-commands.md).

```bash
factory kill global on --reason "stop spend"
factory kill global off
make kill-all
```

## M0 spike

```bash
make spike   # SPIKE_MODE=mock by default
```

## Make targets

| Target | Purpose |
|---|---|
| `make setup` | Prompt for secrets and write `.env` without printing them |
| `make bootstrap` | Copy `.env.example`, check Docker, print the three required secrets |
| `make sandbox` | Sandbox image with the four scanner binaries |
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
