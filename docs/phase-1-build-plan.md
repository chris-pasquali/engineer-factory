# Phase 1 build plan — AI Engineering Factory (MVP)

Status: Ready to build · Owner: Chris · Date: 2026-11-20  
Design: [`factory-design.md`](./factory-design.md) v0.4 · Locked answers: [`decisions-log.md`](./decisions-log.md) · Source of truth: Project `preferences.md`

> **Goal.** Ship a self-hosted factory Chris can run alone: GitHub issue or Claude Code / Cursor MCP creates a task → Temporal orchestrates a sandboxed agent run → PR opens → Chris reviews & merges. Never auto-merge. Failures and stuck runs always notify Chris (email; Telegram if easy).

---

## 0. Locked constraints (do not reopen in build)

| Constraint | Value |
|---|---|
| Users | Chris solo; RBAC/SSO later |
| Hosting | Self-hosted / BYO infra; **no hybrid cloud workers** |
| Languages | **Go** control plane + runners; **TypeScript** dashboard, MCP server, SDK-aligned adapter glue |
| Orchestrator | **Temporal** |
| Gateway | **LiteLLM** behind our interface |
| Code host | **GitHub only** |
| Intake | **GitHub issues** + **MCP/CLI** |
| Surfaces | **Claude Code CLI** + **Cursor app**; Cursor Cloud **opt-in per repo** |
| Notifications | **Email always**; **Telegram if easy**; no Slack/Teams required; **no on-call tool** |
| Merge | **Never** factory-initiated |
| Human review | Per-task (PR on success, `outcome_review` ack on failure) |
| Custom steps | **Containers only** |
| Workflows | Operator authors YAML; **PR-style review** before activate |
| Classification | Four levels; **`confidential` default** |
| Scanners | Semgrep / gitleaks / OSV / Trivy |
| Retention | Transcripts **30 days** |
| Budgets | **No default per-task cap**; set per task; hard stop → ask Chris |
| Concurrency | **3** running tasks/repo; **10** open factory PRs/team |
| DR | **RPO ≤ 15 min / RTO ≤ 4 h** |
| Trace UI | **Langfuse** |
| Evals | Mining from merged PRs **deferred** |
| Self-hosted $ | Show **tokens only** (free) |
| Fan-out | **None** in Phase 1 |

---

## 1. Milestone breakdown

### M0 — Spike (prove adapter + gateway)

**Ships**
- Docker Compose: Postgres, MinIO (or local FS), LiteLLM, one runner sandbox image.
- Go (or thin TS) harness: start Claude Code headless against LiteLLM with a virtual key; stream events to stdout JSONL.
- Native-loop adapter (minimal edit/read/run tools) for the same fixture repo.
- Ledger: one row per model call (`task_id`, `run_id`, tokens, cost_source).
- Script: `make spike` runs one fixture task with both adapters.

**Done when**
- Same fixture task succeeds via Claude Code and native loop; costs attributed per call; zero secrets in sandbox env beyond scoped git token + virtual key.

**Depends on:** Anthropic (or OpenAI-compatible) API key; Docker.

---

### M1 — Skeleton control plane

**Ships**
- Monorepo layout (§2) bootstrapped; `make up` brings Compose stack.
- Go API (`factory-api`): health, create/get task, list tasks (stub statuses).
- Postgres schema v1 (§4): `task`, `run`, `task_event`, `repo`, `provider`, `usage_ledger`.
- Temporal worker stub: workflow `TaskWorkflow` that transitions `received → triaged → queued → running → succeeded|needs_human` with fake activities.
- Local auth: single admin user (Chris); API token for CLI/MCP.
- Config: `factory.yaml` at repo root for factory-itself settings (not target repos yet).

**Done when**
- `factory task create --title "…"` → row in Postgres → Temporal workflow visible in Temporal UI → ends in `succeeded` (fake) or `needs_human`.

---

### M2 — Intake: GitHub + MCP/CLI

**Ships**
- GitHub App (or fine-grained PAT for solo MVP): webhooks for issues labeled `factory`, issue comments, PR review events, check runs.
- Intake normalizer: issue → `Task` (title, body, repo, base branch, requester, external_ref).
- Dedup on `(repo, external_ref)`.
- `factory` CLI: `task create|status|list|cancel|inbox`.
- TypeScript **Factory MCP server**: `factory_create_task`, `factory_task_status`, `factory_inbox`, `factory_answer_gate`, `factory_cancel`, `factory_tail_run`.
- Claude Code: `.mcp.json` + sample slash commands `/factory-fix`, `/factory-status`.
- Cursor: `.cursor/mcp.json` + short project rule “when to escalate to factory”.

**Done when**
- Labeling a GitHub issue `factory` creates a task; same via Claude Code MCP and Cursor MCP; CLI can poll status.

**Chris provides:** GitHub App install on pilot repo(s); MCP config paths on his machines.

---

### M3 — Sandbox runner + Claude Code / Cursor CLI adapters

**Ships**
- Runner worker (Go): pull run → provision Docker sandbox → clone/worktree → inject credentials → start adapter → stream events → collect diff + transcript → tear down.
- Egress: default-deny proxy allowlist (gateway, code host, package registries).
- Adapters: **Claude Code** (primary), **Cursor CLI** (estimated cost OK), **native loop**.
- Capability flags: `gateway_routable`, `cost_source=gateway|estimated|self_reported`.
- Cursor Cloud path: **feature-flagged off** unless `repo.allow_cursor_cloud=true`.
- Artifacts to MinIO: transcript JSONL, diff, command logs; retention job deletes after **30 days**.

**Done when**
- End-to-end: intake → sandbox Claude Code run on a tiny pilot repo → branch `factory/<task>-r1` pushed (no PR yet).

---

### M4 — Orchestrator real path (Temporal) + gates

**Ships**
- Full task lifecycle from design §4 (minus fan-out): classify → route → implement → verify → (optional reviewer role) → open PR → `pr_review` gate; failures → `NeedsHuman` + `outcome_review`.
- Workflow YAML templates: `standard`, `plan-then-execute` (planner only when gated).
- Roles MVP: `implementer`, `reviewer` (advisory), `fixer`, `summarizer`; `planner` when plan gate required.
- Gates: `pr_review` (always), `plan_approval`, `ask_human`, `budget`, `outcome_review`.
- Stuck watchdogs + timers (design §4.8 defaults: heartbeat 5m, gate SLA 4h, ask_human 2h, PR reminder 2d).
- Concurrency: **3** running/repo, **10** open factory PRs; queue with fair wait.
- Overlap detection (serialize on same files); rebase before verify/PR; conflict → fixer → NeedsHuman.
- **No merge activity** exists; GitHub App lacks merge permission; branch protection required at onboarding.

**Done when**
- Real task opens a PR; Chris must merge on GitHub; cancelling/killing works; stuck run moves to NeedsHuman.

---

### M5 — Router, gateway policy, budgets, classification

**Ships**
- LiteLLM as sole egress for gateway-routable models; our thin Go/TS wrapper for virtual keys + run metadata.
- Providers CRUD: Anthropic, OpenAI, OpenAI-compatible, Ollama; price book; self-hosted cost = **free (tokens only)**.
- Tiers T0–T3 + heuristic/LLM classifier + YAML routing rules + escalation ladder.
- Data classification on `repo` (`public|internal|confidential|restricted`); default **`confidential`**; router enforces before cost.
- Cross-vendor reviewer allowed when both providers zero-retention (confidential).
- Budgets: optional per-task cap (caller-set); **no default**; hard limit → stop + `budget` gate for Chris.

**Done when**
- Confidential repo cannot route to non-approved provider; hitting hard limit opens budget gate and emails Chris; self-hosted calls show $0 with token counts.

---

### M6 — Verification, scanners, CI fix loop, risk

**Ships**
- Verifier pipeline: setup → build → lint → typecheck → tests → diff-scope → scanners → optional LLM review.
- Scanners: **gitleaks**, **Semgrep CE**, **OSV-Scanner**, **Trivy** (container steps or sidecar binaries).
- Change risk score (low/medium/high) on PR body + label.
- Code-host CI subscription: red → bounded `fixer` (default 2) → still red → notify Chris.
- `factory repo init`: install App check, draft `factory.yaml` PR, classification prompt (default confidential), baseline run, readiness score.
- Environments: prefer `.devcontainer`; else `factory.yaml` image + setup; warm image optional.

**Done when**
- Secret in diff blocks PR; Semgrep high finding triggers fixer or PR flag; CI red produces a fixer commit or NeedsHuman.

---

### M7 — Notifications + human inbox

**Ships**
- Notification service: **email always**; **Telegram bot if setup is easy** (skip cleanly if not); PR @mentions; dashboard inbox; MCP `factory_inbox`.
- Events: gate request, stuck/failed, PR ready, SLA breach, budget overrun.
- Ack tracking; escalation to Chris only (solo); no PagerDuty.
- Deep links in email/Telegram to dashboard gate actions and MCP-friendly IDs.

**Done when**
- Forced stuck run emails Chris within watchdog window; answering via dashboard or MCP clears the gate; unacked critical re-notifies per SLA.

**Chris provides:** SMTP (or transactional email) credentials; optional Telegram bot token + chat id.

---

### M8 — Dashboard (TypeScript) + workflows UI

**Ships**
- Next.js dashboard: overview, task board (NeedsHuman prominent), task detail, basic run transcript (link out to Langfuse), usage & cost, providers, routing rules, agent profiles, **workflows** (YAML editor + validate), repositories, approvals inbox, kill switches (global + per-repo).
- Workflow authoring: only `operator` (Chris) can edit; activate requires **PR-style review** (open PR on `factory/workflows/*.yaml` in config git mirror, or dual-ack in UI for solo: “propose” then “activate” with diff).
- Custom step: register allowlisted container image only.
- OTel export → **Langfuse** project.

**Done when**
- Chris can operate the factory from the dashboard without CLI for day-to-day; kill switch stops spend within seconds (gateway rejects keys).

---

### M9 — Ops hardening + MVP complete

**Ships**
- Postgres WAL / PITR configured for **RPO ≤ 15 min**; restore runbook targeting **RTO ≤ 4 h**; Temporal persistence in backup set; MinIO versioning; config git mirror.
- Health checks + alerts to email/Telegram.
- Audit log (basic append-only) for config, approvals, kills, data-policy overrides.
- Structured feedback taxonomy on PR close / changes requested / outcome_review.
- At least one org custom workflow using a **container** step.
- Acceptance suite (§7) green on pilot repo.
- Docs: operator runbook (up/down, restore, add provider, onboard repo, kill switch).

**Done when**
- Exit criteria in §7 met; Chris has run ≥ N real tasks (target 50, or 20 if pilot is small — see “Needs Chris”); restore drill documented (dry-run OK if no second env yet).

---

## 2. Repo / service layout

Suggested monorepo `factory/`:

```
factory/
  README.md
  Makefile
  docker-compose.yml          # local/dev single-box
  docker-compose.prod.yml     # optional hardened
  .env.example
  docs/                       # or symlink to Project docs
  proto/ or api/openapi.yaml

  cmd/
    factory-api/              # Go HTTP API
    factory-worker/           # Temporal worker
    factory-runner/           # sandbox supervisor (can be same binary with subcommands)
    factory/                  # CLI

  internal/                   # Go packages
    domain/                   # task, run, gate, repo…
    store/                    # Postgres
    orchestrator/             # Temporal workflows + activities
    intake/github/
    router/
    gateway/                  # virtual keys, budget, LiteLLM client
    policy/
    notify/                   # email, telegram
    artifacts/
    audit/

  adapters/                   # may be Go calling out, or TS sidecars
    claude-code/
    cursor-cli/
    native/

  services/
    mcp-server/               # TypeScript MCP (Claude Code + Cursor)
    dashboard/                # Next.js

  workflows/                  # shipped YAML templates
    standard.yaml
    plan-then-execute.yaml

  deploy/
    helm/                     # later
    backup/

  tests/
    acceptance/
    fixtures/repos/
```

**Bootstrapping steps**
1. `git init && go mod init github.com/<you>/factory`
2. Copy Compose + `.env.example`; fill `ANTHROPIC_API_KEY`, `GITHUB_*`, `SMTP_*`, optional `TELEGRAM_*`.
3. `make up` → Postgres, Temporal (dev server), LiteLLM, MinIO, Langfuse, mailhog (dev), API, worker, dashboard, MCP.
4. `make migrate`
5. Create local admin user + API token.
6. Install GitHub App on pilot repo; set webhook to API `/hooks/github`.
7. Point Claude Code / Cursor MCP at `http://localhost:<mcp-port>`.
8. `factory repo init <pilot>` → merge draft `factory.yaml` → run baseline.
9. Label a bug issue `factory` and watch the board.

---

## 3. Docker Compose (dev)

**Services (minimum)**
| Service | Image / build | Purpose |
|---|---|---|
| `postgres` | postgres:16 | Tasks, config, ledger (early MVP) |
| `temporal` + `temporal-ui` | temporalio/auto-setup | Orchestrator |
| `litellm` | ghcr.io/berriai/litellm | LLM gateway |
| `minio` | minio/minio | Transcripts, diffs |
| `langfuse` (+ db) | langfuse/langfuse | Trace UI |
| `mailhog` | mailhog/mailhog | Dev email catcher |
| `api` | build `cmd/factory-api` | Control plane |
| `worker` | build `cmd/factory-worker` | Temporal activities |
| `runner` | build + Docker socket or DinD | Sandboxes (gVisor later) |
| `mcp` | build `services/mcp-server` | MCP for Claude Code / Cursor |
| `dashboard` | build `services/dashboard` | UI |
| `telegram-bridge` | optional | Only if Telegram enabled |

**Make targets:** `up`, `down`, `migrate`, `logs`, `spike`, `acceptance`, `kill-all` (global kill switch smoke).

**Prod note:** same binaries; Postgres PITR (WAL to object store); no Docker socket on API — runners on dedicated nodes; secrets in Vault/env; no Mailhog.

---

## 4. Phase 1 data model subset

Implement these entities first (columns = MVP minimum):

| Entity | Key fields |
|---|---|
| `tenant` | id (single row for Chris) |
| `user` | id, email, role (`operator`/`developer`/`viewer`), api_token_hash |
| `repo` | id, github_id, full_name, classification (`confidential` default), allow_cursor_cloud (bool default false), factory_yaml_rev, readiness |
| `provider` | id, kind, base_url, data_policy tags, price_book_rev, enabled |
| `agent_profile` | id, adapter, model/tier, caps, rev |
| `workflow_def` | id, name, yaml, rev, status (`draft`/`active`), authored_by |
| `routing_rule` | id, match, workflow, profile, tier, ladder, rev |
| `task` | id, repo_id, type, status, external_ref, title, body, budget_cap_usd (nullable), workflow_rev, classification_snapshot, pr_url |
| `run` | id, task_id, role, profile_rev, tier, status, cost_estimated, branch, adapter |
| `task_event` | id, task_id, type, actor, payload, at |
| `gate` | id, task_id, type, status, assignees, sla_at, decided_by, decision |
| `notification` | id, task_id, channel, status (`sent`/`acked`), dedup_key |
| `usage_ledger` | id, run_id, model, tokens_*, cost_usd, cost_source, price_book_rev |
| `artifact` | id, run_id, kind, object_key, expires_at |
| `audit_event` | id, actor, action, payload, at |

Skip for Phase 1: multi-tenant RLS, SCIM, eval suites, fan-out parent/child graphs, hybrid worker pools, ClickHouse (Postgres ledger OK until volume hurts).

---

## 5. Claude Code + Cursor integration deliverables

### Claude Code CLI
| Deliverable | Detail |
|---|---|
| MCP server package | Tools listed in M2; stdio + optional SSE |
| Project `.mcp.json` snippet | Documented in README |
| Slash commands | `/factory-fix`, `/factory-implement`, `/factory-status` |
| Optional hook | “Promote session to factory task” (never auto-merge) |
| Headless adapter | `claude -p` (or Agent SDK) inside sandbox via gateway |

### Cursor app
| Deliverable | Detail |
|---|---|
| Same MCP server | `.cursor/mcp.json` |
| Project rules | When to call factory vs local agent |
| Cursor CLI adapter | Sandbox default path |
| Cursor Cloud adapter | **Disabled unless** `repo.allow_cursor_cloud`; estimated cost labeled |

### Shared
- `factory` CLI parity with MCP tools.
- Inbox UX: both surfaces show gates / stuck tasks waiting on Chris.

---

## 6. Sequencing & dependencies

```mermaid
flowchart TD
  M0[M0 Spike] --> M1[M1 Skeleton]
  M1 --> M2[M2 Intake GitHub+MCP]
  M1 --> M3[M3 Runner+Adapters]
  M2 --> M4[M4 Orchestrator+Gates]
  M3 --> M4
  M4 --> M5[M5 Router+Budgets+Class]
  M4 --> M6[M6 Verify+Scanners+CI]
  M5 --> M7[M7 Notifications]
  M6 --> M7
  M5 --> M8[M8 Dashboard+Workflows]
  M6 --> M8
  M7 --> M9[M9 Ops+MVP Done]
  M8 --> M9
```

**Critical path:** M0 → M1 → M3 → M4 → M6 → M9.  
**Parallelizable:** M2 with M3; M5 with M6; M7 with M8 after M4.

**External dependencies**
- Anthropic / OpenAI keys (and optional self-hosted endpoint).
- GitHub App credentials + pilot repo with branch protection.
- SMTP (or Resend/SES) for email.
- Optional Telegram bot.
- Docker capable host (16+ GB RAM recommended for Temporal + sandboxes).

---

## 7. Definition of done & acceptance tests

### MVP exit criteria
1. Chris can create tasks from **GitHub label**, **Claude Code MCP**, **Cursor MCP**, and **CLI**.
2. A task produces a **PR**; factory **cannot** merge; merge is human-only.
3. Failed/stuck task → `NeedsHuman` + notification (email at minimum) → Chris ack via dashboard or MCP.
4. Hard budget stop → ask Chris; no silent failure.
5. Confidential default enforced; Cursor Cloud off unless per-repo opt-in.
6. Scanners run (gitleaks/Semgrep/OSV/Trivy); secret finding blocks.
7. Concurrency caps respected (3 / 10).
8. Langfuse shows traces for gateway-routable runs.
9. Transcripts expire ~30 days.
10. At least one **container** custom workflow step used successfully.
11. Kill switch stops new spend/runs.
12. Backup/restore runbook exists for RPO/RTO targets.
13. **Zero** tasks reach a terminal success/fail state without a human path (PR or outcome_review).

### Acceptance tests (`tests/acceptance`)
| ID | Test |
|---|---|
| A1 | Issue labeled `factory` → task created with external_ref |
| A2 | MCP `factory_create_task` → same |
| A3 | Spike fixture: Claude Code adapter green + ledger rows |
| A4 | Native loop adapter green on same fixture |
| A5 | PR opened; GitHub App merge attempt denied / no merge API call in code |
| A6 | Inject stuck heartbeat → NeedsHuman + email |
| A7 | `outcome_review` ack closes failure path |
| A8 | Budget gate fires when cap set and exceeded |
| A9 | Repo classification `restricted` blocks cloud providers |
| A10 | `allow_cursor_cloud=false` refuses Cloud Agents adapter |
| A11 | gitleaks finding blocks PR |
| A12 | Fourth concurrent task on same repo stays queued |
| A13 | Kill switch → gateway 403 on virtual keys |
| A14 | Workflow YAML activate requires review/propose step |
| A15 | Custom container step runs and returns typed output |

---

## 8. Explicit out of scope (Phase 2 / 3)

| Deferred | Phase |
|---|---|
| Fan-out / integration-branch multi-PR orchestration | 2 |
| Linear / Jira / Slack intake; interactive Slack/Teams gates | 2 |
| Full RBAC, SSO/SCIM, multi-team | 2 |
| Eval mining from merged PRs; eval gate on config promote | 2 |
| Custom agent trace viewer (diff evolution, fork-from-step) | 2 |
| ACP / Codex / Aider adapters as first-class | 2 |
| OPA/Cedar policy engine (typed YAML enough for MVP) | 2 |
| Hybrid cloud worker pools | 3 (“maybe later”) |
| Notional / GPU-hour self-hosted pricing | 2–3 |
| ClickHouse-scale analytics | 2+ |
| Best-of-N + judge, scout defaults | 2 |
| Webhook custom steps; in-process TS workflow SDK | never for SDK — webhooks in 2 |
| Mandated work scanners (Snyk/Sonar/GHAS) | when needed |
| On-call (PagerDuty/Opsgenie) | when not solo |
| GitLab / Bitbucket | later |
| Managed SaaS control plane | not default |
| Auto-merge of any kind | **never** |

---

## 9. Needs Chris (build-time, not design blockers)

1. **Pilot repo(s)** and GitHub App install + branch protection confirmation.
2. **Provider keys** (Anthropic and/or OpenAI; optional self-hosted base URL).
3. **Email path** (SMTP or hosted transactional email).
4. **Telegram:** yes/no; if yes, bot token + chat id (skip if friction).
5. **MVP volume target:** keep 50-task exit criteria, or lower for first pilot (e.g. 20).
6. **Config git remote** for workflow YAML PR-style review (GitHub repo for `factory/workflows`).
7. Confirm whether first pilot enables any **Cursor Cloud** repo flag (default all off).

Nothing in this list reopens locked product decisions.

---

## 10. Suggested first week of coding

| Day | Focus |
|---|---|
| 1 | Compose + Postgres + migrate + Temporal hello workflow |
| 2 | M0 spike: LiteLLM + Claude Code headless + ledger |
| 3 | API create/get task + CLI; wire Temporal |
| 4 | GitHub webhook intake on pilot issue |
| 5 | Runner sandbox + push factory branch |
| 6–7 | Open PR path + no-merge invariant test; MCP stub create/status |

After week 1: land M4–M6 before polishing dashboard (M8 can trail notifications).
