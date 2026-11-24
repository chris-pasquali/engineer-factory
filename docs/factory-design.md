# AI Agent Software Engineering Factory — Architecture & Design

Status: Draft v0.4 · Owner: Chris · Date: 2026-11-20  
v0.4: open-questions interview locked (§16 items 5–28 → Decided); body aligned (gateway LiteLLM, Temporal, Go+TS, Langfuse, budgets, notifications, fan-out, scanners, retention, hybrid deferred). Decisions summary: [`decisions-log.md`](./decisions-log.md). Source of truth for locked answers: Project `preferences.md`.  
v0.3: orchestrator fully specified (§4.1–4.9: custom workflows per case type, agent roles, fan-out, retries, conflicts, human gates, stuck detection + notifications); MVP gaps closed — data classification (§3.5), repo onboarding, dev environments, CI fix loop, security scanning, change risk scoring (§7), review feedback capture (§10.4), backups/DR (§12). Gap analysis: [`requirements-gap-review.md`](./requirements-gap-review.md).  
v0.2: locked decisions from Chris (auto-merge, hosting, data rules, Claude Code + Cursor integration). Companion write-up: [`hosting-security-integration.md`](./hosting-security-integration.md).

> **TL;DR.** A **self-hosted / bring-your-own-infra control plane** (hybrid cloud workers deferred — none for now) that turns engineering tasks into reviewed pull requests by dispatching them to *any* coding agent (Claude Code, Cursor, Codex, Aider, OpenHands, a native loop, future tools) through a thin **adapter layer**, while a **router** picks the cheapest model tier likely to succeed and escalates on failure. All model traffic that we can intercept flows through an **LLM gateway** (LiteLLM behind our interface for MVP), which gives one source of truth for tokens, cost, policy, and traces. **Human review is always required before merge — never auto-merge.** Secure-first data defaults (zero-retention where possible, no training on customer code, secrets stay in vault, egress controls, full audit). Primary developer surfaces: **Claude Code CLI** and the **Cursor app**. A **dashboard** gives full control: routing rules, providers (including self-hosted OpenAI-compatible / Ollama / vLLM), budgets, review gates, traces/replay, evals, audit, and kill switches. An **orchestrator** (Temporal) runs each task as a durable, **per-case-type workflow** (planner → implementer → verifier → reviewer roles, extendable by each org), and **every task outcome reaches a human**: successes as PRs to review, failures and stuck runs as notifications that need a human decision. First user is Chris solo (RBAC/SSO post-MVP).

Opinionated choices are marked **[Decision]**; alternatives worth debating are marked **[Flag]**. Decided items from Chris are marked **[Decided]**.

---

## 1. Goals and non-goals

### Goals

1. **Tool agnostic.** Treat agent harnesses (Claude Code, Cursor, …) as interchangeable *executors* behind one interface. Adding a new tool is writing one adapter, not changing the core.
2. **Cost-aware model routing.** Classify task difficulty and route to the cheapest model/agent combination that meets a target success rate; escalate automatically; enforce budgets.
3. **Full developer control.** Every routing rule, prompt, agent profile, policy, and provider is configurable, versioned, and auditable from a dashboard and an API/CLI (config-as-code).
4. **Complete observability.** Every task is traceable end to end: classification → routing → agent steps → model calls → tool calls → verification → PR → human review. Token usage and cost are attributed per task, repo, team, model, and provider.
5. **Safe by default.** Sandboxed execution, scoped secrets, network egress policy, **human review required before every merge** (auto-merge is never allowed), global and scoped kill switches.
6. **Quality you can measure.** Built-in evals and production quality metrics (merge rate, rework rate, CI pass rate, reviewer acceptance) feed back into routing.
7. **Self-hosted first, multi-tenant capable.** Control plane runs on customer-controlled infra (single box → org cluster). Hybrid cloud workers are **deferred** (none for now). Scales later to an org with teams and RBAC (SSO/RBAC post-MVP while Chris is solo).
8. **Secure-first data handling.** Zero-retention provider defaults where possible, no training on customer code, secrets never enter sandboxes, PII/code egress controls, audit everything.

### Non-goals (for v1)

- **Building a new coding agent harness.** We orchestrate existing ones. (A minimal native loop exists only as a fallback and an eval baseline.)
- **Building an IDE.** Humans keep using their editors; the factory produces branches/PRs and review surfaces.
- **Training or fine-tuning models.** We may export data for it later, but not in scope.
- **Autonomous deploy to production.** The factory stops at "PR ready for human merge". CD stays in existing pipelines.
- **Auto-merge of any kind.** **[Decided]** Never. A human must merge (or explicitly merge via the code host after review).
- **Replacing the code host.** GitHub/GitLab remain the system of record for code and reviews; we mirror, not replace.
- **Perfect cost accounting for opaque tools.** Where a tool bills internally (e.g. Cursor's own model usage), we record what it reports and mark cost as *estimated*.

---

## 2. Core concepts

| Term | Meaning |
|---|---|
| **Task** | A unit of requested work ("fix flaky test X", "add endpoint Y"). Has a type, repo, difficulty, budget, lifecycle. |
| **Run** | One attempt at a task by one agent profile on one model. A task has 1..N runs (retries, escalations, best-of-N). |
| **Agent adapter** | Plugin that knows how to drive one harness (Claude Code, Cursor CLI, ACP agent, …). |
| **Agent profile** | Versioned config: adapter + model (or model tier) + system prompt/rules + tools/MCP servers + limits. |
| **Model provider** | An endpoint that serves models (Anthropic, OpenAI, Google, Bedrock, Azure, OpenRouter, Ollama, vLLM, any OpenAI-compatible URL). |
| **Model tier** | Abstract capability class (T0 trivial … T3 frontier). Routing rules target tiers; tiers map to concrete models. |
| **Gateway** | LLM proxy all intercepted model calls go through; does metering, policy, caching, fallback. |
| **Gate** | A checkpoint requiring automated checks and/or human approval (plan approval, PR review, budget overrun). |
| **Workspace** | Isolated sandbox (container/microVM) with a git worktree where a run executes. |
| **Case type** | A category of work with its own process (e.g. `bugfix`, `feature`, `dep-bump`, `security-fix`, `migration`, org-defined types). Determined by the classifier or labels; selects a workflow. |
| **Workflow** | Versioned, declarative definition of the steps a task of a given case type goes through (plan, implement, verify, review, gates, custom steps). Executed by the orchestrator. See §4.2. |
| **Role** | The job an agent run performs inside a workflow: `planner`, `implementer`, `reviewer`, `fixer`, `judge`, `summarizer`. Each role binds to an agent profile. |
| **Data classification** | Sensitivity label on a repo (`public` / `internal` / `confidential` / `restricted`) that constrains providers, workers, and retention. See §3.5. |

---

## 3. High-level architecture

```mermaid
flowchart LR
  subgraph Intake["Intake"]
    GH[GitHub / GitLab issues & PR comments]
    LIN[Linear / Jira]
    SL[Slack / chat]
    API[REST / CLI / Dashboard]
    SCHED[Schedules & webhooks]
  end

  subgraph CP["Control plane"]
    INGEST[Task intake & normalizer]
    CLS[Difficulty classifier]
    RTR[Router & budget engine]
    ORCH[Orchestrator<br/>durable workflows]
    POL[Policy engine]
    GATES[Review gates & approvals]
    CFG[Config registry<br/>versioned profiles, prompts, rules]
    EVAL[Eval service]
  end

  subgraph EXEC["Execution plane"]
    RUNQ[(Run queue)]
    WRK[Runner workers]
    subgraph SBX["Sandbox per run"]
      AD[Agent adapter]
      AG[Agent harness<br/>Claude Code / Cursor CLI / Codex / ACP agent / native]
      MCPS[Factory MCP server<br/>progress, ask-human, context]
      WT[Git worktree + toolchain]
    end
    VER[Verifier<br/>lint, types, tests, LLM review]
  end

  subgraph GW["LLM gateway"]
    PROXY[OpenAI/Anthropic-compatible proxy]
    METER[Metering & price book]
  end

  subgraph PROV["Model providers"]
    CLOUD[Anthropic / OpenAI / Google / Bedrock / Azure / OpenRouter]
    SELF[Self-hosted: vLLM / Ollama / TGI / llama.cpp / any OpenAI-compatible]
  end

  subgraph DATA["Data & observability"]
    PG[(Postgres<br/>tasks, runs, config, RBAC, audit)]
    CH[(ClickHouse<br/>usage ledger, spans, events)]
    OBJ[(Object store<br/>transcripts, diffs, artifacts)]
    OTEL[OTel collector]
  end

  DASH[Dashboard / control panel]
  CODEHOST[Code host: branches, PRs, CI]

  GH & LIN & SL & API & SCHED --> INGEST --> CLS --> RTR --> ORCH
  ORCH <--> POL
  ORCH --> RUNQ --> WRK --> AD --> AG
  AG <--> MCPS
  AG --> WT
  AG -- model calls --> PROXY --> CLOUD & SELF
  PROXY --> METER --> CH
  WRK --> VER --> ORCH
  ORCH <--> GATES
  ORCH --> CODEHOST
  CODEHOST -- CI results, review events --> ORCH
  WRK & PROXY & ORCH --> OTEL --> CH
  WRK --> OBJ
  ORCH & CFG & GATES --> PG
  DASH <--> PG & CH & OBJ & ORCH & CFG
  EVAL --> ORCH
  CFG --> RTR & AD
```

### 3.1 Components

**Intake & normalizer.** Converts any source into a canonical `Task` (title, body, repo, base branch, labels, requester, links, attachments). Deduplicates, resolves repo, applies tenant/project defaults. Source integrations are plugins too (same pattern as adapters).

**Difficulty classifier.** Produces `{difficulty, task_type, risk, confidence, rationale}` (see §5). Cheap and fast; runs before any expensive work.

**Router & budget engine.** Applies routing rules to choose agent profile + model tier + strategy (single run, best-of-N, plan-then-execute), reserves budget, and defines the escalation ladder.

**Orchestrator.** Durable workflow per task (**[Decided]** Temporal). Executes the task's **case-type workflow** (§4.2), sequences agent roles, owns the lifecycle state machine, retries, escalation, conflict handling, timeouts, gate waits (which can last days), stuck detection, notifications, and PR creation. It is the only component that changes task state. Full spec: §4.1–4.9.

**Notification service.** Delivers "needs a human" events (gate requests, stuck/failed runs, PR ready, SLA breaches) to **email (always)**, **Telegram for MVP if easy**, code-host comments, the dashboard inbox, the factory MCP tools (so Claude Code / Cursor show "needs you"), and webhooks. Slack/Teams are configurable later; **no on-call tool** (PagerDuty/Opsgenie) while solo. Handles routing, escalation chains, dedup, and acknowledgement tracking (§4.8).

**Policy engine.** Evaluates declarative policies at decision points: may this task run autonomously? which paths may it touch? which tools/network are allowed? is a human gate required? (**[Decision]** OPA/Rego or Cedar; **[Flag]** start with a typed YAML rules DSL and adopt OPA when needed.)

**Review gates.** Human-in-the-loop checkpoints: plan approval, PR approval, budget overrun approval, risky-action approval (e.g. agent wants to modify CI config or migrations), and outcome review of failed/stuck tasks (§4.7). Delivered via dashboard, email/Telegram deep links, code-host review, and the factory MCP tools (interactive Slack/Teams later).

**Config registry.** Stores versioned, immutable revisions of agent profiles, prompts/rules files, routing rules, policies, price books. Every run records the exact revision IDs it used → reproducibility and A/B comparisons. Syncable with a `factory/` directory in git (config-as-code).

**Runner workers & sandboxes.** Pull runs from the queue, provision a sandbox (container or microVM), clone/worktree the repo, install the harness, inject scoped credentials, start the adapter, stream events back, collect the diff and artifacts, tear down.

**Factory MCP server.** Exposed *to* every agent running in a sandbox so all harnesses get the same factory-native tools regardless of vendor: `report_progress`, `ask_human` (blocks on a gate), `get_task_context`, `search_prior_runs`, `request_escalation`, `record_decision`. This is how we get uniform human-in-the-loop across tools that support MCP.

**Verifier.** Runs deterministic checks (build, lint, typecheck, tests — repo-defined in `factory.yaml`), diff-scope checks (touched forbidden paths? diff too large?), and optionally an LLM reviewer agent. Output is a structured verdict used for escalation and gate decisions.

**LLM gateway.** OpenAI- and Anthropic-compatible proxy. Agents are pointed at it via `ANTHROPIC_BASE_URL` / `OPENAI_BASE_URL` and a per-run virtual key. It does metering, price lookup, per-run/task/tenant budget enforcement (hard stop), provider fallback, rate limiting, redaction, response caching (optional), and emits OTel GenAI spans. (**[Decided]** **LiteLLM Proxy for MVP behind our own gateway interface**; revisit/replace later only if it becomes a constraint.)

**Data stores.** Postgres for transactional state; ClickHouse for high-volume usage ledger, spans, and events; S3-compatible object store for transcripts, diffs, logs, screenshots.

**Dashboard.** Web control panel (§8), backed by the same public API the CLI uses.

### 3.2 Hosting model **[Decided — recommend; Chris asked for best approach]**

**Recommendation accepted: self-hosted / bring-your-own-infra control plane.** Secure-first over convenience. **[Decided]** Hybrid cloud workers: **none for now** (maybe later).

| Mode | Control plane | Workers / sandboxes | When |
|---|---|---|---|
| **A. Fully self-hosted (default / MVP)** | Customer VPC / on-prem / laptop | Same cluster or adjacent | Default for Chris / all secure-first tenants |
| **B. Hybrid (deferred)** | Self-hosted | Optional cloud worker pools (e.g. ephemeral sandboxes) that pull jobs over mTLS; **no repo clone to vendor SaaS unless explicitly allowed** | Not in MVP; revisit later for burst capacity |
| **C. Managed SaaS control plane** | Vendor-hosted | Vendor or customer workers | **Not recommended as default.** Only if Chris later opts in for non-sensitive projects; still no auto-merge; still zero-retention providers |

**Rationale (secure-first):**
- Task text, routing decisions, audit logs, virtual keys, and policy live on **customer-controlled infra**.
- Repo clones and sandboxes stay in customer compute; code does not have to sit in a multi-tenant vendor control plane.
- Secrets never leave Vault/KMS into sandboxes or third-party agent clouds by default.
- Hybrid workers remain architecturally possible but are **off until Chris opts in**, then policy-gated.
- Convenience (fully managed SaaS) can be offered later as a **relaxed** profile; it is not the default.

Deployment packaging targets: Docker Compose / single-box for a developer; Kubernetes Helm chart for teams. See companion doc for concrete topology.

### 3.3 Data & privacy defaults **[Decided — secure-first]**

Strict defaults; relaxations are explicit per-tenant/project overrides (audited):

| Rule | Default | May relax later? |
|---|---|---|
| **Provider retention** | Prefer **zero-retention** / no-log providers; flag and block non-compliant providers for sensitive repos | Yes — allow retained providers for non-sensitive projects |
| **Training on customer code** | **Never.** Contractual + technical: disable provider training flags; prefer providers that guarantee no training | No for customer code |
| **Secrets in sandboxes** | **Never.** Vault/KMS refs only; short-lived GitHub App tokens + gateway virtual keys; provider API keys stay in gateway | No |
| **Repo code location** | When self-hosted models are required (or data residency mandates), **code stays in customer-controlled infra**; router must not send those repos to remote/vendor agents | Yes — allow remote Cursor Cloud / vendor agents for labeled low-sensitivity repos |
| **PII / code egress** | Default-deny network; allowlist package registries, gateway, code host, approved MCP; DLP/redaction at gateway for prompts; block paste of secrets | Yes — expand allowlist per project |
| **Transcripts / diffs retention** | Configurable retention (**[Decided]** default **30 days**); encrypted at rest; tenant keys | Yes — longer retention for compliance/debug |
| **Audit** | **Everything:** config, approvals, secret access, kills, routing, provider calls metadata | No — audit is mandatory |

Full operational detail: [`hosting-security-integration.md`](./hosting-security-integration.md).

### 3.4 Data flow for one task

1. Issue labeled `factory` on GitHub → webhook → intake creates `Task(status=received)`.
2. Classifier → `difficulty=2 (moderate), type=bugfix, risk=low, confidence=0.78`.
3. Router matches rule `bugfix & difficulty<=2 → workflow "bugfix-standard", profile "claude-code-std" on tier T1`, budget $1.50, ladder `[T1 → T2 → T3 + human]`.
4. Policy: repo classification `confidential` → only zero-retention providers; repo `payments-*` requires plan approval → not matched; autonomous OK.
5. Orchestrator starts the `bugfix-standard` workflow and enqueues `Run#1` (role `implementer`). Worker spins up sandbox, creates branch `factory/T-123-r1`, launches Claude Code headless via adapter, pointed at gateway with virtual key bound to `Run#1`.
6. Agent streams events (messages, tool calls, file edits); gateway meters every model call to the ledger with `run_id`, `task_id`, `tenant_id`.
7. Agent finishes → verifier runs tests: 2 failures → verdict `fail(tests)` → router escalates to T2 with the failure summary and previous diff as context → `Run#2` succeeds.
8. A `reviewer` role run (different model family) comments on the diff; security scanners run; risk score computed (§7.4). Orchestrator rebases on the latest base, opens PR with summary, cost, risk score, trace link, and verifier report → gate `pr_review` awaits human approval in GitHub or dashboard; requester and suggested reviewers are notified. Code-host CI goes red → a bounded `fixer` run pushes a fix (§7.3).
9. Reviewer requests changes in a PR comment → intake treats it as a follow-up on the same task → `Run#3` (same profile, warm context) → human approves → **human merges** (factory never merges).
10. Outcome signals (merged, review rounds, later reverts) are written back and feed router stats and evals.

### 3.5 Data classification **[New in v0.3 — MVP]**

Every repository carries one classification label (set at onboarding, §7.1; default `confidential` for work repos). The router and policy engine enforce it **before** cost optimization.

| Level | Allowed model providers | Allowed execution | Transcript retention default | Examples |
|---|---|---|---|---|
| `public` | Any enabled provider | Customer workers, approved hybrid workers, remote vendor agents if opted in | 30 days | OSS repos |
| `internal` | Zero-retention + no-training cloud providers, self-hosted | Customer workers; hybrid only with `allow-cloud-worker` | 30 days | Internal tools |
| `confidential` (default) | Zero-retention + no-training providers on an approved list, self-hosted | Customer workers only; no remote vendor agents | **30 days** (org baseline) | Product code |
| `restricted` | **Self-hosted models only** | Customer workers only, dedicated node pool | 7 days, transcripts optionally disabled | Regulated, customer data, security-critical |

Rules: classification can only be lowered by `org-admin` with an audited reason; a task touching multiple repos uses the strictest level; the classification is recorded on every run and shown in the PR body. Provider records carry `data_policy` tags (`zero_retention`, `no_training`, `region`) that the router matches against these levels.

---

## 4. Orchestrator, workflows, and task lifecycle

```mermaid
stateDiagram-v2
  [*] --> Received
  Received --> Triaged: classify + select workflow
  Triaged --> AwaitingPlanApproval: workflow/policy requires plan gate
  Triaged --> Queued: autonomous allowed
  AwaitingPlanApproval --> Queued: approved
  AwaitingPlanApproval --> Rejected: rejected
  Queued --> Running
  Running --> Verifying: agent done
  Running --> NeedsInput: ask_human / risky action
  NeedsInput --> Running: answered
  Verifying --> Escalating: verdict fail & ladder remains
  Escalating --> Queued: next rung
  Verifying --> AwaitingReview: verdict pass -> rebase -> PR opened
  Verifying --> NeedsHuman: ladder exhausted
  Running --> NeedsHuman: stuck / budget hard stop
  Queued --> NeedsHuman: no capacity past SLA
  NeedsHuman --> Queued: human retries / re-routes
  NeedsHuman --> Failed: human closes (acknowledged)
  AwaitingReview --> Queued: changes requested / CI red (fixer)
  AwaitingReview --> Merged: human approved and human merged
  AwaitingReview --> Abandoned: PR closed
  Running --> Cancelled: kill switch / human cancel
  Queued --> Cancelled
  Merged --> [*]
  Failed --> [*]
  Rejected --> [*]
  Cancelled --> [*]
  Abandoned --> [*]
```

Every transition is an event (`task_events` table + audit log) with actor (system/user/agent), reason, and config revision. **[Decided — v0.3]** There is no terminal state a task can reach without a human: success ends in human merge or PR close, and every failure goes through `NeedsHuman`, where a person acknowledges it (§4.7).

### 4.1 What the orchestrator does

The orchestrator is the factory's **conductor**. The router decides *what* to use (workflow, profiles, tier, budget, ladder); the orchestrator decides *when and in what order* things happen and is the **only writer of task state**.

| Responsibility | Detail |
|---|---|
| Execute the workflow | Runs the case-type workflow (§4.2) step by step: plan → implement → verify → review → PR, plus any custom steps. |
| Sequence agent roles | Starts each role's run, passes handoff artifacts between roles (§4.3). |
| Fan-out and join | Splits approved plans into child tasks when allowed, tracks dependencies, joins results (§4.4). |
| Retries, fallback, escalation | Retries infrastructure failures, defers provider fallback to the gateway, climbs the quality ladder (§4.5). |
| Concurrency and conflicts | Applies per-repo / per-team limits, detects overlapping work, rebases before PR (§4.6). |
| Human gates | Opens gates, waits durably (days if needed), applies decisions, enforces SLAs (§4.7). |
| Stuck detection and notification | Watchdogs on every run, gate, and PR; notifies and escalates to humans (§4.8). |
| Code-host actions | Creates branches and PRs, posts status comments, reacts to CI and review events. **Never merges.** |
| Budget and kill checks | Checks reservations and kill switches before every step. |

### 4.2 Workflows per case type (extensibility) **[Decided — locked preference]**

Chris's requirement: at work, each case type can have its own process and agent workflow, and orgs can add their own. Workflows are **declarative, versioned config** stored in the config registry and synced from `factory/workflows/*.yaml` (org level) or `.factory/workflows/*.yaml` (repo level, which may only *tighten* an org workflow).

```yaml
workflow: security-fix
version: 3
applies_to: { case_type: [security-fix], labels: ["sec:*"] }
roles:
  planner:     { profile: claude-code-max, tier: T3 }
  implementer: { profile: claude-code-std, tier: T2, ladder: [T3, human] }
  reviewer:    { profile: cursor-cli-review, tier: T2, model_family: different_from_implementer }
steps:
  - id: plan
    role: planner
    mode: plan
    output: plan            # structured plan artifact (§4.3)
  - id: plan-gate
    gate: plan_approval
    approvers: { codeowners: true, min: 1, not_requester: true }
  - id: implement
    role: implementer
    input: [plan]
  - id: verify
    verifier: default       # repo factory.yaml checks + security scanners (§7.3)
    on_fail: escalate
  - id: cve-check           # org-defined custom step
    custom: { container: "registry.internal/sec/cve-verify:1.4", timeout: 600 }
    on_fail: escalate
  - id: review
    role: reviewer
    mode: review
    on_findings: { severity_gte: high, action: fix_then_rereview, max_rounds: 2 }
  - id: notify-sec
    notify: { channel: "slack:#sec-eng", template: pr_ready }
  # pr_review gate is implicit and always last; workflows cannot remove it
limits: { max_total_budget_usd: 20, max_wall_clock_h: 8, max_fix_rounds: 3 }
```

**Step types:** `role` (an agent run in a mode: plan / execute / review / fix-feedback), `verifier`, `gate`, `fanout` (§4.4), `custom` (**[Decided]** container image only — no in-process TypeScript SDK; typed input/output contract), `notify`, `wait_for` (external event, e.g. a ticket approval), `branch` (condition on risk, classifier output, or a previous step result). Webhook custom steps are Phase 2+.

**Built-in workflows** (shipped as editable templates): `standard` (implement → verify → review → PR), `plan-then-execute`, `best-of-n`, `scout`, `review-only` (reviews a human PR, no code changes), `dep-bump`. Scope beyond coding (review-only, docs, incident triage) is phased — not all day-one MVP unless explicitly enabled.

**Invariants a workflow cannot override** (enforced by the orchestrator, not by the YAML): the final `pr_review` human gate; the absence of any merge step type; policy-engine decisions (paths, data classification, egress); kill switches; budget hard stops; stuck-detection watchdogs and notifications.

**Lifecycle of a workflow change:** **[Decided]** `operator` role authors YAML → schema validation + static checks (gates present, roles bound, step types allowed) → **PR-style human review** of the YAML → activate. Eval gate on workflow changes is optional/deferred (eval mining itself is deferred past MVP). Custom container steps must come from an allowlisted registry and pass the same image-signing rules as harnesses (§12).

**Selection:** routing rules (§6.3) name a `workflow`; if none matches, the case type's default workflow is used; if no case type matches, `standard`.

### 4.3 Agent roles and handoffs

A role is a **run with a purpose**. Each run records its `role`, and each role binds to an agent profile (any adapter, any tier), so a planner on Claude Code and an implementer on Cursor CLI can be combined freely.

| Role | Mode | Input | Output artifact | Default tier |
|---|---|---|---|---|
| `planner` | plan (no edits) | task, repo context (§7.5), prior runs | `plan.json`: goal, acceptance criteria, files/symbols to touch, steps, test plan, risks, proposed sub-tasks | T2–T3 |
| `implementer` | execute | task + plan + escalation brief (if any) | diff on the factory branch + run summary | from router |
| `reviewer` | review (read-only) | diff, plan, verifier report | `review.json`: findings (severity, file, line, rationale), verdict | T1–T2, **different model family from the implementer by default** |
| `fixer` | fix-feedback | diff + reviewer findings / CI failures / human PR comments | follow-up commits on the same branch | same as implementer |
| `judge` | review | N candidate diffs + verifier reports (best-of-N) | ranking + rationale | T2 |
| `summarizer` | (cheap, no tools) | transcripts, verifier output | escalation briefs, PR description, stuck-run summaries for humans | specialist pool |

Handoff artifacts are stored in the object store, referenced on the task, and exposed to later runs via the factory MCP tool `get_task_context`. Roles never share a sandbox; the branch is the shared medium for code, artifacts are the shared medium for intent.

**MVP:** `implementer`, `reviewer` (LLM review, advisory), `fixer` (review comments + CI failures), `summarizer`; `planner` only when a workflow or policy requires a plan gate. Phase 2: `judge` (best-of-N), planner-by-default for T2+.

### 4.4 Sub-task fan-out

- **MVP: no automatic fan-out.** **[Decided]** A plan's steps are executed sequentially by one implementer on one branch → one PR. Large tasks are flagged by the classifier (`est_files_touched`, diff limit) and sent to a human with the plan, who can split them manually.
- **Phase 2: `fanout` step.** The planner proposes sub-tasks with dependencies (a DAG). If the count is over a threshold (default 3) or any sub-task touches gated paths, a `plan_approval` gate is required. Each child is a real task (`parent_task_id`) with its own run, budget slice (child budgets sum to ≤ parent budget), and branch.
- **Integration strategies** (set per workflow): **[Decided]** Phase 2 default is **`integration-branch`** (children merge into `factory/T-123-integration` by the orchestrator — this is not a merge to a protected branch — and **one** PR goes to human review). Alternatives remain `stacked-prs` (each child reviewed) and `independent` (unrelated PRs). Parent completes when all children are terminal; a failed child moves the parent to `NeedsHuman`.
- **Limits:** max depth 1 (no recursive fan-out) in phase 2; max children per task; fan-out counts against per-repo concurrency (§4.6).

### 4.5 Retries, fallback, and escalation

| Failure | Mechanism | Owner | Counts as a quality attempt? | Limit |
|---|---|---|---|---|
| Provider error, rate limit, timeout, context overflow | **Fallback** to next model in tier | Gateway | No | Tier list length |
| Worker crash, sandbox provisioning failure, harness crash, code-host API error | **Infra retry**, same rung, fresh sandbox, exponential backoff | Orchestrator | No | 2 retries, then `NeedsHuman` with diagnosis |
| Verifier fail, diff-scope violation, loop/no-progress, agent `request_escalation`, rung budget exhausted | **Escalation** to next rung with escalation brief | Orchestrator + router | Yes | Ladder length + task budget |
| Reviewer findings ≥ threshold | `fixer` round, then re-review | Orchestrator | Yes | `max_fix_rounds` (default 2) |
| Code-host CI red after PR | `fixer` round on the PR branch | Orchestrator | Yes | default 2, then notify the PR reviewer |
| Human "changes requested" | `fixer` round | Orchestrator | Yes | default 3, then `NeedsHuman` |
| Policy violation | **Stop**, no retry, alert | Policy engine | — | — |

All orchestrator activities are idempotent (keyed by `run_id` + step id) so a retried step never opens two PRs or double-charges a reservation.

### 4.6 Concurrency and conflicts across parallel runs

- **Limits:** max concurrent running tasks per repo (default 3), per team, and per tenant; plus max open factory PRs awaiting review per team (**WIP limit**, default 10). Over-limit tasks wait in `Queued` with fair scheduling (round-robin across teams, priority within a team).
- **Duplicate detection:** at intake, embedding + external-ref match against open tasks; probable duplicates are linked and the requester is asked to confirm.
- **Overlap detection:** before starting, compare predicted files (classifier / plan) with files touched by running tasks and open factory PRs in the same repo. Overlap policy per workflow: `serialize` (default for overlap > 0 on the same files), `warn`, or `allow`.
- **Base freshness:** before verification and again before opening the PR, the orchestrator rebases the factory branch on the latest base. A clean rebase re-runs verification; a conflict triggers a `fixer` run with the conflict as input, then `NeedsHuman` if it still fails. When an open factory PR goes stale (its base moved and it now conflicts), the PR is marked and the author/reviewer is notified; it is never force-updated while a human review is in progress.
- **Branch hygiene:** branch names `factory/<task>-r<run>`; one open PR per task; branches of failed or cancelled runs are deleted after retention.

### 4.7 Human gates and "every run is human-reviewed" **[Decided — locked preference]**

Gate types: `plan_approval`, `pr_review` (always, final), `budget` (overrun approval), `risky_action` (agent wants to touch gated paths, add dependencies, change CI config), `ask_human` (agent question), and **`outcome_review`** (new in v0.3).

How the locked preference is met:
1. **Successful tasks** → `pr_review` on the code host; only a human merges.
2. **Failed, stuck, or budget-stopped tasks** → `NeedsHuman` + `outcome_review` gate. The human sees the summarizer's brief, the last diff, the verifier output, and cost, and picks one: *retry with…* (profile / tier / instructions), *take over* (branch handed to the human, task closed as `handed_off`), or *close* (with a reason from the feedback taxonomy, §10.4). Nothing closes silently.
3. **Intermediate runs** inside a task (escalation rungs, review rounds) are recorded and visible in the task view but don't each need their own sign-off. **[Decided]** Per-task human review is enough (PR on success, `outcome_review` ack on failure); not every intermediate run.

Gate mechanics: each gate has assignees (requester, CODEOWNERS, team reviewers, or a named group), an SLA, and an escalation chain. Separation of duties: on high-risk repos the requester can't be the only approver. Gates can be answered from the dashboard, code-host review, or the factory MCP tools; interactive Slack/Teams gate answers are Phase 2.

### 4.8 Stuck detection and notifications **[Decided — locked preference]**

Watchdogs run in the orchestrator (durable timers), independent of the agent, so they fire even when a harness hangs.

| Signal | Default threshold | Automatic action | Then notify |
|---|---|---|---|
| No agent events (heartbeat lost) | 5 min | Cancel sandbox, infra retry (§4.5) | After retries exhausted |
| No progress (no file edits / identical tool calls) | K = 15 turns or 10 min | Escalate one rung with brief | If on last rung |
| Run wall-clock exceeded | Profile `maxWallClockSec` | Cancel, escalate or `NeedsHuman` | Yes |
| Queued without capacity | 30 min | — | Operator + requester |
| Gate unanswered | Gate SLA (default 4 business hours) | — | Assignee, then escalation chain |
| `NeedsInput` / `ask_human` unanswered | 2 business hours | — | Requester, then team channel |
| Code-host CI pending | 60 min | Re-trigger once | PR author/reviewer |
| PR awaiting review | 2 business days | — | Reviewer reminder, then team lead |
| Provider/adapter outage (error-rate spike) | Alert rule | Gateway fallback; optional auto-pause of that adapter | Operator |

**Notification routing:** **[Decided]** event → recipients by role (requester, task owner, gate assignees, CODEOWNERS, operator) → channels: **email always**; **Telegram for MVP if easy**; code-host PR comment / @mention; dashboard inbox; factory MCP "needs you" list in Claude Code / Cursor; webhook. Slack/Teams configurable later. **No on-call tool** (PagerDuty/Opsgenie) while Chris is solo.

**Escalation chain:** primary recipient → (SLA) → backup reviewer / email → (SLA) → Chris (solo operator). **[Decided]** Default SLAs accepted: gate 4 business hours, `ask_human` 2 h, PR review reminder 2 days. Every notification carries a plain-language summary (from the summarizer), cost so far, links, and one-click actions (approve, answer, retry, take over, cancel — deep links in MVP, interactive buttons in phase 2). Notifications are deduplicated per task + signal, batched into digests for low-severity items, respect quiet hours, and are **tracked until acknowledged**. An unacknowledged critical notification escalates, it never just expires.

### 4.9 Implementation notes

- **Temporal mapping:** **[Decided]** Temporal is the MVP workflow engine. One workflow per task; one child workflow per run (role); activities for sandbox, verifier, code-host calls (idempotent); **signals** for gate decisions, human messages, kill switches, and code-host events; **timers** for SLAs and watchdogs; workflow versioning (Temporal patching) so in-flight tasks finish on the workflow revision they started with.
- **Single writer:** only the orchestrator updates `task.status`; other components emit events it consumes. Every run pins the workflow revision used (`workflow_rev_id`).

---

## 5. Adapter layer

### 5.1 Design principles

- **Thin, capability-declaring adapters.** The core never assumes a feature; adapters declare capabilities and the router/orchestrator only uses what's declared.
- **Normalize events, keep the raw.** Adapters translate tool-native streams into a canonical event schema, and also store the raw stream for replay/debugging.
- **Model injection via gateway when possible.** If a harness lets us set its base URL and model, we route through the gateway (full metering + policy). If not (opaque billing), we record tool-reported usage and mark cost as `estimated`.
- **Same sandbox contract.** Adapters run *inside* the sandbox; the worker supervises them via a small local RPC (gRPC/stdio), so a crashing harness can't take down the worker.

### 5.2 Integration styles (an adapter picks one)

| Style | How | Examples (verify exact flags/APIs at build time) |
|---|---|---|
| **Headless CLI wrapper** | Spawn the CLI non-interactively, parse streaming JSON output | Claude Code (`claude -p --output-format stream-json`, `--mcp-config`, `--allowedTools`, `ANTHROPIC_BASE_URL`); Cursor CLI (`cursor-agent -p --output-format stream-json --model …`); Codex CLI (`codex exec --json`); Aider (`--message`, `--yes`) |
| **SDK** | Embed the vendor's agent SDK in the adapter process | Claude Agent SDK (TS/Python); OpenAI Agents SDK; Cursor's agent SDK/APIs where available |
| **ACP (Agent Client Protocol)** | Act as the *client* (the role an editor normally plays) and speak JSON-RPC over stdio to any ACP-compliant agent | Gemini CLI, Claude Code via ACP bridge, other ACP agents. **One ACP adapter covers many future tools** — high leverage. |
| **Remote agent API** | Call a vendor-hosted background/cloud agent, poll or receive webhooks | Cursor Background/Cloud Agents API, Devin, Codex cloud, GitHub Copilot coding agent |
| **Native loop** | Our own minimal agent loop (read/edit/run tools) calling the gateway directly | Baseline for evals; fallback for self-hosted models where commercial harnesses don't work well |

**MCP's role** is complementary: MCP is how we give *tools* to agents (factory MCP server, repo-specific MCP servers like DB schema or docs), not how we drive the agents. ACP / CLI / SDK is how we drive them.

### 5.3 Interface sketch (TypeScript)

```ts
// Capabilities let the core degrade gracefully per tool.
interface AdapterCapabilities {
  modelSelection: "any-via-gateway" | "vendor-list" | "fixed";
  gatewayRouting: boolean;          // can we set base URL / key?
  usageReporting: "gateway" | "self-reported" | "none";
  streaming: boolean;
  mcpClient: boolean;               // can attach our MCP servers
  interactiveInput: boolean;        // can receive mid-run messages (ask_human answers)
  resumeSession: boolean;           // can continue a prior session (review follow-ups)
  planMode: boolean;                // can produce a plan without editing
  toolAllowlist: boolean;           // can restrict tools/commands
  remoteExecution: boolean;         // runs in vendor cloud, not our sandbox
}

interface AgentAdapter {
  id: string;                       // "claude-code", "cursor-cli", "acp", "codex-cli", "native"
  version: string;
  capabilities(): AdapterCapabilities;
  listModels?(ctx: ProviderContext): Promise<ModelRef[]>;
  healthcheck(env: SandboxEnv): Promise<HealthResult>;

  prepare(env: SandboxEnv, spec: RunSpec): Promise<PreparedRun>;   // install, write rules/config files
  start(run: PreparedRun, sink: EventSink): Promise<RunHandle>;
}

interface RunHandle {
  send(msg: HumanMessage): Promise<void>;          // ask_human answers, reviewer feedback
  cancel(reason: string): Promise<void>;           // must be idempotent, hard-kill after grace period
  wait(): Promise<RunResult>;
}

interface RunSpec {
  runId: string; taskId: string; tenantId: string;
  workdir: string; branch: string;
  instructions: string;                             // rendered prompt (task + context + rules)
  mode: "plan" | "execute" | "review" | "fix-feedback";
  model: { provider: string; name: string; params?: Record<string, unknown> };
  gateway?: { baseUrl: string; virtualKey: string; protocol: "openai" | "anthropic" };
  mcpServers: McpServerSpec[];
  tools: { allow?: string[]; deny?: string[] };
  limits: { maxWallClockSec: number; maxTurns?: number; maxCostUsd: number };
  resumeFrom?: SessionRef;
}

type AgentEvent =
  | { t: "message"; role: "assistant" | "user" | "system"; text: string }
  | { t: "thinking"; text?: string; redacted: boolean }
  | { t: "tool_call"; id: string; name: string; input: unknown }
  | { t: "tool_result"; id: string; ok: boolean; output: string; truncated: boolean }
  | { t: "file_edit"; path: string; patch: string }
  | { t: "command"; cmd: string; exitCode?: number }
  | { t: "usage"; model: string; inputTokens: number; outputTokens: number;
      cacheReadTokens?: number; cacheWriteTokens?: number; source: "gateway" | "self-reported" }
  | { t: "progress"; summary: string; pct?: number }
  | { t: "needs_input"; question: string; options?: string[] }
  | { t: "error"; code: string; message: string; retryable: boolean }
  | { t: "raw"; payload: unknown };                 // always persisted to object store

interface RunResult {
  status: "completed" | "failed" | "cancelled" | "timeout" | "budget_exceeded";
  summary: string; diffRef?: string; sessionRef?: SessionRef; artifacts: ArtifactRef[];
}
```

### 5.4 Adapter notes per tool

- **Claude Code (primary interactive + headless path).** Best-supported path: headless CLI or Claude Agent SDK; gateway routing via `ANTHROPIC_BASE_URL`; can use non-Anthropic models through an Anthropic-compatible gateway translation (quality varies — eval before trusting). Rules via generated `CLAUDE.md`; MCP via `--mcp-config`; tool restrictions via allow/deny settings; session resume supported. **Developer UX priority:** slash commands / hooks / MCP so engineers invoke the factory *from inside Claude Code CLI* without leaving their terminal. See §5.6.
- **Cursor (app + optional CLI/cloud).** Three integration layers: (a) **in-app** — Cursor rules + MCP server so a developer can ask the Cursor agent to create/monitor factory tasks; (b) **Cursor CLI** headless in our sandbox — model from Cursor's catalog, usage billed by Cursor → **cost self-reported/estimated** (**[Decided]** estimated Cursor cost is OK for MVP and fine long-term; tighten metering later if useful); (c) **Cursor Cloud/Background Agents API** — `remoteExecution=true`, **[Decided]** **opt-in per repo only** when project policy allows code egress to Cursor infra. Rules via generated `.cursor/rules`. See §5.6.
- **ACP adapter.** Generic; drives any ACP agent. Gives us future-tool coverage for free and is the preferred path for new harnesses.
- **Codex CLI / Aider / OpenHands.** CLI wrappers; Aider and OpenHands accept arbitrary OpenAI-compatible endpoints, making them good harnesses for **self-hosted models**.
- **Native loop.** ~1–2k lines; edit/read/search/run tools; used for evals, for T0 trivial tasks (cheapest possible), and for self-hosted models.

### 5.5 Adapter conformance kit

Every adapter must pass a conformance suite (a fixed set of tiny repos + tasks) that checks event normalization, cancellation within N seconds, usage reporting, MCP attachment, and resume. Results shown on the Adapters screen. This is what keeps "agnostic" honest.

### 5.6 How developers invoke the factory (Claude Code + Cursor) **[Decided — prioritize these surfaces]**

Chris wants the factory **usable especially from Claude Code CLI**, and also from the **Cursor app**. Full step-by-step guide: [`hosting-security-integration.md`](./hosting-security-integration.md). Summary:

#### Claude Code CLI / hooks / MCP / slash commands / headless

| Mechanism | Role |
|---|---|
| **Factory MCP server** (attached via `.mcp.json` / `--mcp-config`) | Tools: `factory_create_task`, `factory_task_status`, `factory_inbox` (gates, stuck/failed tasks waiting on me), `factory_answer_gate`, `factory_cancel`, `factory_tail_run` — same tools the sandbox agent gets for progress/ask-human |
| **Slash commands** (project `.claude/commands/` or plugin) | `/factory-fix`, `/factory-implement`, `/factory-status` → call factory API with current repo/branch context |
| **Hooks** (`Stop` / `SessionStart` / custom) | Optional: after a local Claude session, offer "promote this to a factory run" with transcript snippet as task body; never auto-merge |
| **Headless (`claude -p`)** | What the **Claude Code adapter** uses inside sandboxes for unattended runs; not the primary human UX |
| **`factory` CLI** | Parallel path: `factory task create …` from any shell; Claude Code can shell out to it if MCP is unavailable |

**Typical developer flow:** open repo in terminal → Claude Code with factory MCP → `/factory-fix flaky auth test` → factory creates task, runs in sandbox, opens PR → human reviews & merges on GitHub.

#### Cursor app (MCP, rules, Cloud Agents vs CLI)

| Mechanism | Role |
|---|---|
| **Cursor MCP** | Same factory MCP server registered in Cursor MCP settings / `.cursor/mcp.json` so Chat/Agent can create and track tasks |
| **Cursor rules** (`.cursor/rules` or project rules) | Teach the in-app agent *when* to escalate to the factory (multi-file, needs CI sandbox, budgeted run) vs stay local |
| **Cursor CLI adapter** | Factory *drives* Cursor headless in a customer sandbox (secure-first default when Cursor is the chosen harness) |
| **Cursor Cloud Agents API** | Factory *dispatches* a remote Cursor agent; **opt-in only** when project policy allows code to leave customer infra |
| **Dashboard / `factory` CLI** | Always available; Cursor is not required to operate the factory |

**Typical developer flow:** in Cursor Chat → "Factory: add rate limiting to the billing API" → MCP creates task → PR appears → human merges in GitHub/Cursor PR UI.

---

## 6. Router design

### 6.1 Model tiers

**[Decision]** Rules target *tiers*, not model names, so swapping models is a one-line config change.

| Tier | Intended for | Example mapping (illustrative, changes over time) |
|---|---|---|
| **T0 – trivial** | typo, copy change, dependency bump, rename, config toggle | small/fast cloud model or self-hosted 7–32B coder model |
| **T1 – standard** | single-file bugfix, small feature, test addition | mid-tier model (Sonnet/GPT-mini class) |
| **T2 – complex** | multi-file features, refactors, unfamiliar code | strong model (Sonnet/GPT/Gemini top tier, high reasoning) |
| **T3 – frontier** | architecture changes, gnarly concurrency/perf bugs, security-sensitive | best available model, max reasoning, plan-first, often best-of-N |
| **Specialist pools** | classifier, summarizer, reviewer, embeddings | cheap models, often self-hosted |

Each tier is an ordered list of `(provider, model, params)` with fallbacks (e.g. T2 = `[anthropic/x, bedrock/x, openai/y]`).

### 6.2 Difficulty classification

Three signal layers, combined into a score 0–4 plus confidence:

1. **Explicit overrides (highest priority).** Labels (`factory:tier-3`), requester choice in UI, repo/path policy (e.g. anything in `migrations/` ⇒ ≥T2 + human gate).
2. **Static/heuristic features (free, instant).** Task type keywords; issue length; number of files/symbols mentioned; whether a stack trace is included; repo size and language; historical churn and test coverage of likely-affected files (via a repo index); presence of a reproducible failing test; cross-service references.
3. **LLM classifier (cheap model, ~1–3k tokens).** Given the task text, repo map summary, and retrieved candidate files, outputs structured JSON: `{task_type, difficulty, est_files_touched, risk, needs_plan, confidence, rationale}`.
4. **Historical priors.** Nearest-neighbor lookup (embeddings) over past tasks in the same repo: what tier finally succeeded, cost, review rounds. Strong signal once data accumulates.

`final_difficulty = max(override, calibrated_blend(heuristic, llm, history))`. Low confidence bumps up one tier *or* chooses a cheap "scout" run first (see below). The classifier's predictions are logged and evaluated against actual outcome (which tier succeeded) — this is the router's primary quality metric.

### 6.3 Routing rules

Declarative, versioned, first-match-wins, editable in UI or YAML:

```yaml
routing:
  version: 14
  defaults: { profile: claude-code-std, strategy: single, budget_usd: 2.00 }
  rules:
    - name: trivial-chores
      when: { task_type: [chore, docs, dep-bump], difficulty: { lte: 0 } }
      use: { profile: native-loop, tier: T0, budget_usd: 0.10 }
      ladder: [T1]
    - name: payments-high-risk
      when: { repo: "payments-*" }
      use: { workflow: plan-then-execute, profile: claude-code-std, tier: T2, budget_usd: 8 }
      gates: [plan_approval, pr_review]
      ladder: [T3, human]
    - name: complex
      when: { difficulty: { gte: 3 } }
      use: { profile: claude-code-max, tier: T3, strategy: best-of-n, n: 2, budget_usd: 15 }
    - name: cursor-team-pref
      when: { team: web, task_type: [feature, bugfix] }
      use: { profile: cursor-cli-std, tier: T1 }
      ladder: [T2, T3, human]
```

A rule may name a `workflow` (§4.2); the strategies below are shipped as built-in workflows, and `strategy:` remains as shorthand for them.

**Strategies:** `single`; `plan-then-execute` (strong model plans, cheaper model executes — often the best cost/quality trade); `best-of-n` (parallel runs, verifier + LLM judge picks); `scout` (cheap model attempts with tight budget first; on fail, escalate with its findings as context).

### 6.4 Escalation and fallback

Two different mechanisms — keep them separate:

- **Fallback (infrastructure).** Provider error, rate limit, timeout, context-length overflow → same tier, next provider/model in the tier list. Handled in the gateway, transparent to the agent, logged.
- **Escalation (quality).** Triggered by: verifier fail (tests/lint/types), diff-scope violation, agent self-reported "stuck" (`request_escalation`), loop detection (repeated identical tool calls, no file progress for K turns), budget exhausted on current rung, reviewer "changes requested" more than M times. → next rung in the ladder, with an **escalation brief** (what was tried, failing output, previous diff) so the stronger model doesn't start cold. Final rung is always `human` (task moves to `NeedsHuman` with a summary and an `outcome_review` gate, §4.7).

Guardrails on escalation: max rungs, max total task budget, and no escalation for policy violations (those stop and alert).

### 6.5 Budgets

Hierarchical, checked at reservation time and enforced live by the gateway:

`org → team → project/repo → task → run`, each with period (daily/monthly) caps.

- **[Decided]** **No default per-task spend cap** — set a cap per task when creating/routing it. Soft/hard org/team caps still apply when configured.
- **Soft limit** (e.g. 80%): alert, continue.
- **Hard limit:** **[Decided]** gateway rejects further calls for that virtual key; adapter receives `budget_exceeded`; orchestrator opens a `budget` gate and **stops and asks Chris to approve more spend** (never silently fails a task without a human seeing it).
- **Reservation:** router reserves the expected cost (from historical distribution, p75, or the per-task cap if set) before starting; released on completion.
- **Opaque-billing tools** (Cursor-billed usage): enforced via turn/time caps and reconciled/estimated cost; flagged in UI.

### 6.6 Learning loop (phase 3)

Per `(repo, task_type, difficulty, profile, tier)` keep success rate, cost, latency distributions. Use a contextual bandit (Thompson sampling) to occasionally try a *cheaper* tier than the rule suggests on low-risk tasks, and promote rules when the cheaper tier's success rate is statistically within tolerance. Always opt-in per project, with a cap on exploration share (e.g. 10%).

---

## 7. Execution, sandboxing, and verification

- **Sandbox [Decision]:** Containers (gVisor runtime) on Kubernetes for MVP; Firecracker microVMs (e.g. via Kata or a managed provider like E2B/Modal/Daytona) for stronger isolation in multi-tenant mode. **[Flag]** local single-box mode uses Docker.
- **Workspace:** shallow clone + worktree on a factory branch; dependency caches per repo (warm images built nightly from `factory.yaml` / devcontainer).
- **Network egress:** default-deny with allowlist (package registries, gateway, code host, MCP servers). All egress via a proxy that logs destinations. Package registries should point at an internal mirror/proxy (Artifactory, Nexus, Verdaccio) where available.
- **Repo contract (`factory.yaml` in repo):** classification, environment source, setup commands, service dependencies, test/lint/typecheck commands, forbidden paths, max diff size, required gates, default workflows per case type, preferred profiles, MCP servers, context sources.
- **Artifacts:** final diff, full transcript (raw + normalized), command logs, test reports, scanner reports, screenshots/videos for UI tasks.

### 7.1 Repo onboarding **[New in v0.3 — MVP]**

`factory repo init` (CLI, MCP tool, or dashboard wizard):
1. Install the GitHub App on the repo; verify branch protection (factory can't merge, ≥ 1 required reviewer). **Onboarding fails if branch protection would let the factory merge.**
2. Detect the stack (languages, package managers, existing `.devcontainer/`, CI config, test commands) and **generate a draft `factory.yaml`** opened as a PR for human review.
3. Ask for the repo's data classification (§3.5) and owning team; default `confidential`.
4. Build the environment image and run a **baseline check**: setup + build + tests on the default branch, recording duration and pre-existing failing/flaky tests (so agents aren't blamed for them).
5. Index the repo for context (§7.5) and register it in the dashboard with a readiness score (environment builds, tests green, CODEOWNERS present, protection OK).

### 7.2 Environments per repo **[Strengthened in v0.3 — MVP]**

- **Environment source, in priority order:** `.devcontainer/devcontainer.json` (reuse what developers already maintain) → `factory.yaml` `environment.image` + `setup` → auto-detected base image.
- **Service dependencies:** databases, queues, and caches declared in `factory.yaml` (or a compose file) start as sidecars inside the sandbox network with **synthetic data only**; no connection to shared dev/staging environments by default.
- **Test secrets:** none by default; tests that need credentials use fakes/mocks or a per-repo **test-only** secret scope that a human approves at onboarding and that is never visible to the agent process (injected only into the verifier step).
- **Warm images:** rebuilt nightly and on lockfile changes; images are signed; build failures notify the repo owner.

### 7.3 Verification, security scanning, and CI integration **[Strengthened in v0.3 — MVP]**

**Verification pipeline** (in sandbox, before any PR): `setup → build → lint → typecheck → targeted tests → full tests (optional) → diff-scope checks → security scans → LLM review (reviewer role)`. Known-flaky tests from the baseline are rerun once and reported separately. Produces a structured `VerificationReport` attached to the run and PR.

**Security scanning (self-hostable tools, secure-first):**

| Scan | Default tool (replaceable) | MVP behavior |
|---|---|---|
| Secrets in diff | gitleaks / trufflehog | Block PR; never pushed |
| SAST on changed files | Semgrep CE (org rulesets) | High severity → `fixer` round, then flagged in PR |
| Dependency vulnerabilities on new/changed deps | OSV-Scanner / Trivy | Known-exploited or critical → block; others flagged |
| License of new dependencies | OSV/ScanCode or package metadata vs org allowlist | Disallowed license → `risky_action` gate |
| IaC / container config (if touched) | Trivy / Checkov | Flagged; gated paths already need a human |

Scanner results feed the verdict, the risk score (§7.4), and the PR body. Org-specific scanners plug in as `custom` workflow steps (§4.2).

**Code-host CI integration:** after the PR is opened the orchestrator subscribes to check-run / pipeline events. CI red → the failing job logs are fetched and summarized → a bounded `fixer` round (default 2) pushes commits to the PR branch → still red → the PR reviewer and requester are notified. CI results and minutes are recorded on the task. The factory never re-runs or bypasses required checks to make a PR mergeable.

### 7.4 Change risk scoring **[New in v0.3 — MVP]**

After verification, each diff gets a **risk score** (low / medium / high) computed from deterministic signals first, LLM second: gated or sensitive paths touched (auth, billing, migrations, infra), diff size, new dependencies, scanner findings, test coverage of changed lines, historical revert rate of touched files, data classification, and the reviewer role's findings. The score sets the **minimum number of human approvals**, adds CODEOWNERS / security reviewers for high risk, appears as a PR label, and can make a workflow `branch` step add extra checks. Risk never enables merging; it only adds scrutiny.

### 7.5 Codebase context and memory **[Strengthened in v0.3 — MVP minimal]**

- **Repo index (MVP):** per-repo symbol map (tree-sitter / ctags), file-level summaries, ownership (CODEOWNERS), churn and test mapping, refreshed on merge to the default branch. Used by the classifier, the planner, overlap detection (§4.6), and the factory MCP tools `get_task_context` / `search_code`. Optional embeddings in pgvector; index data inherits the repo's classification (embeddings for `restricted` repos come from self-hosted models only).
- **Task context assembly:** linked issues/PRs, referenced files, recent related commits, and repo rules (`AGENTS.md`, `CLAUDE.md`, `.cursor/rules`) are packed into the run's instructions within a token budget.
- **Memory (phase 2):** `search_prior_runs` over past tasks in the repo (what worked, review feedback received); a curated **repo memory** of learned conventions proposed by the summarizer from recurring review feedback and **accepted by a human** before it is added to the generated rules files. No unreviewed self-modifying prompts.

---

## 8. Dashboard / control panel

Single web app; every action also available via API and CLI (`factory …`). Screens:

1. **Home / Overview.** Active tasks by state, today's spend vs budget, success rate, queue depth, alerts, kill-switch status banner.
2. **Task queue & board.** Kanban/list by lifecycle state (with a prominent `NeedsHuman` column); filters (repo, team, type, tier, adapter, requester); bulk actions (cancel, re-prioritize, re-route, retry with different profile). Create task form (repo, description, override tier/profile, budget, gates).
3. **Task detail.** Timeline of state transitions; runs (side by side for best-of-N); classifier output with rationale; routing decision explanation ("matched rule `complex` v14"); cost breakdown; gates and approvals; links to PR/issue; buttons: approve plan, answer agent question, escalate now, re-run with…, cancel.
4. **Run trace viewer / replay.** Step-by-step transcript (messages, tool calls, file edits, commands) with token/cost/latency per step, collapsible spans, the diff as it evolved, raw stream toggle. "Replay" re-renders the recorded session; "Fork from step N" starts a new run from that point with a different model/prompt (where adapter supports resume; otherwise replays context).
5. **Diff & PR review.** In-dashboard diff viewer with verifier annotations, LLM-review comments, risk flags (touched sensitive paths, big diff, new deps), approve/request changes (synced to code host), "send feedback to agent".
6. **Approvals inbox.** All pending gates for me/my team (plan approvals, budget overruns, risky actions, ask_human questions) with SLA timers.
7. **Routing.** Tier → model mapping editor; routing rules editor (form + YAML) with **dry-run simulator** ("how would the last 200 tasks have been routed and what would it cost?"); classifier settings; escalation ladders; version history and diff; rollback.
8. **Model providers (CRUD).** Add/edit/disable providers: type (Anthropic, OpenAI, Azure, Bedrock, Vertex, OpenRouter, **OpenAI-compatible**, **Ollama**, **vLLM**, TGI, LM Studio), base URL, auth (secret reference, never shown), model list (auto-discovered via `/v1/models` or Ollama tags), per-model pricing (or cost model for self-hosted), context window, capabilities (tools, vision, reasoning), rate limits, region/data-residency tags, health checks and latency. **Test connection** button runs a tool-calling smoke test. Per-provider usage panel: requests, tokens, errors, p50/p95 latency, cost, which tasks used it.
9. **Agent profiles & adapters.** Profiles (adapter, model/tier, prompt template, rules files, MCP servers, tool allow/deny, limits) with versioning and diff; adapter registry with installed versions, capability matrix, conformance results, health.
10. **Prompts & rules.** Versioned prompt templates and rules snippets, shared across adapters (rendered into `CLAUDE.md`, `.cursor/rules`, `AGENTS.md`, etc.); preview with variables; eval results per version.
11. **Usage & cost.** Spend over time, grouped by any dimension (tenant, team, repo, task type, tier, model, provider, adapter, user); tokens split input/output/cache-read/cache-write; cost per merged PR, cost per successful task, escalation cost share; actual vs estimated cost; export CSV; invoice reconciliation status.
12. **Budgets & alerts.** Hierarchical budgets editor; alert rules (spend %, anomaly: cost/task 3σ above norm, failure-rate spikes, provider error spikes); channels (Slack, email, webhook, PagerDuty).
13. **Quality & evals.** Production metrics (see §10) by profile/tier/repo; eval suites, runs, comparisons between profile versions or models, regression alerts; classifier accuracy (predicted vs. actual successful tier).
14. **Policies & guardrails.** Policy list (editor + test bench), which policies fired recently, violations.
15. **Secrets & integrations.** Code host apps, issue trackers, Slack, MCP servers, secret references (to Vault/cloud KMS), scoped per project.
16. **Admin: Users, teams, RBAC, tenants.** Roles, SSO/SCIM, API tokens.
17. **Audit log.** Immutable, filterable record of every config change, approval, kill-switch action, secret access, and agent privileged action.
18. **Kill switches.** Global stop, per-tenant/team/repo/adapter/provider/model stop, "pause new intake", "drain" (finish running, start nothing new). Two-click with reason; audited; shows affected runs.
19. **Workflows.** Case types and their workflows (§4.2): visual step graph + YAML editor, validation errors, dry-run against recent tasks, version history/diff/rollback, which repos override them, per-workflow success/cost/latency.
20. **Needs attention & notifications.** Stuck, failed, and `NeedsHuman` tasks with the summarizer's brief and one-click dispositions; watchdog thresholds and SLAs; notification routing, escalation chains, channel preferences, quiet hours; delivery/acknowledgement log.
21. **Repositories.** Onboarding wizard (§7.1), classification, readiness score, environment image status, baseline test health, index freshness, concurrency/WIP limits.

---

## 9. Data model (key entities)

Postgres unless noted. All tables carry `tenant_id`; IDs are ULIDs.

| Entity | Key fields |
|---|---|
| `tenant` | id, name, plan, data_residency, settings |
| `team`, `user`, `membership` | role bindings (see RBAC), sso_subject |
| `project` | id, tenant_id, team_id, name, default_budget, policy_set_id |
| `repository` | id, project_id, host, full_name, default_branch, factory_yaml_rev, criticality, classification, owning_team_id, readiness (jsonb), env_image_ref, index_rev, max_concurrent_tasks |
| `integration` | type (github, gitlab, linear, jira, slack), config, secret_ref |
| `task` | id, repo_id, parent_task_id?, source, external_ref, title, body, task_type (case type), workflow_rev_id, difficulty, risk, risk_score, classifier_output (jsonb), routing_decision (jsonb: rule_id, rule_rev, profile_rev, tier, strategy, ladder), status, priority, budget_usd, spent_usd, requester_id, pr_url, outcome |
| `task_event` | task_id, ts, from_status, to_status, actor_type, actor_id, reason, payload |
| `run` | id, task_id, workflow_step_id, role, attempt, rung, retry_of_run_id?, adapter_id, adapter_version, profile_rev_id, provider_id, model, mode, status, started_at, ended_at, tokens_in/out/cache, cost_usd, cost_source (gateway/self-reported/estimated), session_ref, diff_ref, transcript_ref, sandbox_id, exit_reason |
| `verification_report` | run_id, checks (jsonb), verdict, llm_review_ref |
| `gate` | id, task_id, run_id?, type (plan, pr_review, budget, risky_action, ask_human, outcome_review), status, assignee(s), requested_at, decided_at, decided_by, decision, comment, sla, escalation_level |
| `workflow` + `workflow_rev` | name, scope (org/repo), case_types, body (YAML), author, validation_result, active flag; revs immutable |
| `case_type` | name, description, default_workflow_id, classifier hints |
| `artifact` | task_id, run_id, kind (plan, review, escalation_brief, verification, scanner_report, summary), object_ref |
| `watchdog_event` | task_id, run_id?, gate_id?, signal (heartbeat_lost, no_progress, wall_clock, queue_wait, gate_sla, ci_pending, review_idle), detected_at, action_taken, resolved_at |
| `notification` | id, task_id, event_type, severity, recipient (user/group/channel), channel, sent_at, escalation_level, acknowledged_at, acknowledged_by, dedup_key |
| `notification_policy` | scope, event_type, recipients, channels, sla, escalation_chain, quiet_hours |
| `review_feedback` | task_id, run_id?, pr_url, reviewer_id, kind (approve, changes_requested, closed, outcome_disposition), reason_codes[], free_text, created_at |
| `provider` | id, tenant_id, type, base_url, auth_secret_ref, region, tags, enabled, health |
| `model` | id, provider_id, name, context_window, capabilities, rate_limits, enabled |
| `price_book` (versioned) | model_id, effective_from, input/output/cache_read/cache_write per 1M tokens, per_request, or self-hosted cost model (gpu_hour_usd, est_tokens_per_hour) |
| `tier` | name, ordered list of model_ids with params |
| `agent_profile` + `agent_profile_rev` | adapter_id, tier_or_model, prompt_template_rev, rules_rev, mcp_servers, tool_policy, limits; revs immutable |
| `prompt_template` + `prompt_template_rev` | body, variables, checksum |
| `routing_ruleset_rev` | YAML/JSON body, author, created_at, active flag |
| `policy` + `policy_rev` | language (rego/dsl), body, scope |
| `budget` | scope_type/scope_id, period, soft_limit, hard_limit, reserved, spent |
| `alert_rule`, `alert` | condition, channel, state |
| `virtual_key` | run_id, budget_cap, expires_at, allowed_models (issued to gateway) |
| `eval_suite`, `eval_case`, `eval_run`, `eval_result` | case = repo snapshot + task + checker; result = pass/fail, cost, latency, profile_rev |
| `kill_switch` | scope, state, reason, actor, ts |
| `audit_log` | append-only, hash-chained; actor, action, target, before/after, ip, ts |
| **ClickHouse** `usage_ledger` | ts, tenant/team/project/repo/task/run ids, provider, model, request_id, tokens (in/out/cache_r/cache_w/reasoning), latency, status, cost_usd, price_book_rev, cost_source |
| **ClickHouse** `spans`, `agent_events` | OTel spans; normalized agent events (large payloads in object store) |

Key invariant: **a run references immutable revisions of everything it used** (workflow, profile, prompt, ruleset, policy, price book, adapter version). That is what makes replay, A/B comparison, and audit meaningful.

---

## 10. Observability, cost accounting, and quality

### 10.1 Tracing

- **OpenTelemetry everywhere** using the GenAI semantic conventions for model spans. Trace hierarchy: `task` → `classify` / `route` → `run` → `agent_step` → (`llm_call` | `tool_call` | `command`) → `verify` → `gate`.
- `task_id`/`run_id` propagate via W3C trace context and as gateway virtual-key metadata, so gateway spans join the agent's trace even though the harness doesn't know about OTel.
- Exportable to the user's existing stack (Datadog, Honeycomb, Grafana Tempo, Langfuse/Phoenix for LLM-specific views). **[Decided]** **Langfuse** is the MVP built-in trace UI (Phoenix/Helicone are alternatives; can swap later). Custom agent trace viewer (diff evolution, fork-from-step) is Phase 2.

### 10.2 Logs & replay

- Raw adapter streams + normalized events stored per run (object store, compressed JSONL), retained per policy.
- **Replay** = deterministic re-render of the recorded session (no model calls).
- **Re-run / fork** = new run using recorded context up to step N with a different profile/model; tagged as experiment, excluded from production metrics.

### 10.3 Cost accounting

- **Source of truth: the usage ledger.** One row per model request, written by the gateway (`cost_source=gateway`) or derived from adapter-reported usage (`self-reported`) or estimated from tokens/time (`estimated`).
- **Price books are versioned** and cost is computed at write time with `price_book_rev` recorded; re-pricing is a batch job producing a new column, never mutation.
- **Token classes** tracked separately: input, output, cache read, cache write, reasoning. Cache economics matter a lot for agents — show cache hit rate per profile.
- **Self-hosted cost model.** **[Decided]** MVP shows self-hosted usage as **free** (tokens only, no $). Later options remain `per-token` (notional) or `gpu-hour amortized` for comparing against cloud T0.
- **Non-model costs** (optional): sandbox compute minutes and CI minutes per run, so "cost per merged PR" is honest.
- **Reconciliation.** Monthly job compares ledger totals against provider invoices/usage APIs; diff shown on Usage screen.
- **Unit metrics:** cost per task, per successful task, per merged PR, per LOC merged (with caveats), escalation overhead %, wasted spend (failed/abandoned runs).

### 10.4 Quality metrics (production)

- Task success rate (reached PR with passing verification), **merge rate**, review rounds per PR, time to PR, time to merge, human edit ratio (lines changed by humans after agent PR), **revert/rework within 14 days**, CI pass rate on first push, escalation rate, classifier accuracy, cost per merged PR.
- Sliced by profile rev, workflow rev, tier, model, adapter, repo, task type → drives routing rule changes.
- **Structured human feedback (MVP).** Every PR close, "changes requested", and `outcome_review` disposition records reason codes from a small taxonomy (`wrong-approach`, `incomplete`, `broke-tests`, `style/conventions`, `too-large`, `security-concern`, `misunderstood-task`, `not-worth-it`, `other`) plus free text. Captured with one click in the dashboard/Slack and parsed from PR review comments where possible. Feeds: router stats (§6.6), eval case mining (§10.5), prompt/rules revisions (proposed changes to profiles or repo memory, §7.5, always human-approved and eval-gated), and per-workflow quality dashboards.
- **Delivery metrics (phase 2):** DORA-style views for factory PRs vs human PRs (lead time from task to merge, change failure rate via reverts/hotfixes, review latency), reviewer load per person, and time saved estimates (clearly labeled as estimates).

### 10.5 Evals

- **Eval suites** = frozen repo snapshots + task + automated checker (hidden tests, like SWE-bench style). **[Decided]** Auto-mining eval cases from merged PRs is **deferred** (not MVP-critical); can be added later.
- Run on demand and (Phase 2+) on profile/prompt/model/tier mapping changes before promotion.
- LLM-as-judge only for subjective rubrics (code quality, PR description), always calibrated against human labels.

---

## 11. Policies and guardrails

Evaluated by the policy engine at: intake, routing, run start, each risky tool call (via factory MCP / harness hooks where supported), PR open, merge.

Examples:
- Autonomy levels per repo: `suggest-only` (plan/diff in dashboard, no branch push), `pr` (open PR, **human always merges**). **[Decided]** There is **no** `auto-merge` level — not even for low-risk chores. Branch protection + factory policy both refuse factory-initiated merges.
- Path rules: forbidden paths (e.g. `.github/workflows/**`, `infra/prod/**`), paths that force a human gate (migrations, auth, billing).
- Diff limits (files, lines), dependency-addition rules (license/vuln check), no secrets in diff (scanner), no disabling tests.
- Tool/command policy: deny `curl | sh`, deny force push, deny network except allowlist.
- Data policy (secure-first defaults, §3.3): which providers may see which repos (e.g. regulated repo ⇒ self-hosted or zero-retention providers only); remote/vendor agents blocked unless project opt-in. **This is a routing constraint the router must honor before cost.**
- Model output guardrails: redaction of secrets/PII in prompts at the gateway.

---

## 12. Security

- **Threat model highlights:** prompt injection via issue text / repo content / web pages → agent exfiltrates secrets or pushes malicious code; compromised harness or dependency; tenant data leakage; runaway spend; silent auto-merge of bad code (eliminated by policy — human merge only).
- **Secrets.** Stored in Vault / cloud KMS; DB stores only references. Runs get **short-lived, least-privilege credentials**: a GitHub App installation token scoped to one repo with `contents:write` on factory branches only (branch protection prevents pushing elsewhere **and prevents the App from merging**); a per-run gateway virtual key with budget cap and model allowlist. **Provider API keys never enter sandboxes — the gateway holds them. No secret material is mounted into agent env beyond the scoped git token and virtual key.**
- **Sandbox isolation.** One sandbox per run, no shared filesystem, gVisor/microVM, non-root, default-deny egress, resource quotas, auto-destroy. No access to the control-plane network.
- **Prompt-injection mitigations.** Treat task text and repo content as untrusted; no secrets in sandbox to steal; egress allowlist; risky-action gates; **human review + human merge**; diff scanners; provenance labels in PR ("authored by factory run X").
- **Data rules (secure-first).** See §3.3. Defaults: zero-retention providers, no training on customer code, customer-controlled code residency for self-hosted/regulated paths, PII/code egress controls, short transcript retention, mandatory audit.
- **Hosting.** Control plane on customer infra by default (§3.2); **[Decided]** hybrid workers none for now; managed SaaS not the default.
- **RBAC.** Roles: `org-admin`, `billing-admin`, `team-admin`, `operator` (manage routing/profiles), `developer` (create tasks, review), `reviewer` (approve gates), `viewer`. Permissions scoped to org/team/project. **[Decided]** First user is Chris solo — full RBAC/SSO wait past MVP; keep a simple admin/operator/developer/viewer model locally. Separation of duties (requester ≠ sole approver on high-risk repos) remains configurable for later.
- **Multi-tenancy.** Tenant ID on every row with Postgres row-level security; per-tenant encryption keys for object store; per-tenant sandbox node pools optional; per-tenant gateway keys and quotas. Single-tenant self-host mode is just one tenant.
- **Audit.** Append-only, hash-chained audit log; exportable to SIEM; covers config changes, approvals, secret access, kill switches, impersonation, data-policy overrides, merge events (recorded when detected from code host — factory itself never merges).
- **Kill switches.** Implemented as checks in three places so they work even if one component misbehaves: orchestrator (stop scheduling), gateway (reject keys in scope — stops spend within seconds), runner (SIGTERM → SIGKILL sandboxes in scope).
- **Supply chain.** Pinned harness versions per adapter, checksums, images built in CI and signed (cosign); upgrades go through eval gate.
- **Compliance-friendly:** data classification per repo (§3.5), data residency tags on providers, retention policies for transcripts, zero-retention provider flags, exportable audit.
- **Backups and disaster recovery (MVP, self-hosted means we own this):** Postgres with WAL archiving / point-in-time recovery (**[Decided]** target **RPO ≤ 15 min, RTO ≤ 4 h**); Temporal persistence backed up with the same policy; object store versioning + lifecycle rules matching retention (**[Decided]** transcript retention default **30 days**); config registry mirrored to git (`factory/` config-as-code) as a second source of truth; Vault backups per its own runbook; ClickHouse ledger rebuildable from gateway logs where possible. After a restore, the orchestrator reconciles in-flight tasks against the code host (open PRs, branches) and moves anything uncertain to `NeedsHuman`. Restore drill each quarter.
- **Factory self-monitoring:** health checks and SLOs for API, orchestrator, gateway, runners, and notification delivery; alerts go to Chris (email / Telegram), not an on-call tool. A failing notification channel falls back to email.

---

## 13. Suggested tech stack

| Layer | Choice | Notes / alternatives |
|---|---|---|
| Control plane / runners | **Go** (API, orchestrator workers, runner agents) | **[Decided]** Prefer Go for control plane and runners; **TypeScript where SDK alignment needs it** (dashboard, MCP server, adapter glue to Claude Agent SDK / ACP). |
| Dashboard / MCP | **TypeScript** (Next.js dashboard; MCP server) | Agent SDK / ACP libs are TS-first. |
| Workflows | **Temporal** **[Decided]** | Durable long waits for gates, retries, cancellation. |
| LLM gateway | **LiteLLM Proxy** (MVP) behind our gateway interface **[Decided]** | Revisit later if needed. |
| Transactional DB | **Postgres** (+ RLS later, pgvector for task similarity) | |
| Analytics / ledger / spans | **ClickHouse** (or Postgres for early MVP) | |
| Object store | S3 / MinIO | Transcripts, diffs, artifacts; **30-day** transcript retention default. |
| Tracing | OpenTelemetry Collector; **Langfuse** for LLM trace UI **[Decided]** | Phoenix/Helicone alternatives. |
| Sandboxes | Docker Compose single-box → Kubernetes + gVisor | No hybrid cloud workers for now. |
| Policy | Typed YAML DSL → **OPA/Rego** or **Cedar** later | |
| Secrets | HashiCorp Vault / cloud KMS / env for solo MVP | |
| Auth | Local user for solo MVP; OIDC SSO later | RBAC/SSO post-MVP. |
| Code host | **GitHub App only for MVP** **[Decided]** | GitLab later. |
| CLI | `factory` CLI (Go or TS client) | Config-as-code sync, task creation, tail logs. |
| Notifications | Email always; Telegram if easy **[Decided]** | Slack/Teams later; no PagerDuty while solo. |

---

## 14. MVP scope and phased roadmap

### Phase 0 — Spike (prove the adapter + gateway thesis)
- Claude Code headless adapter + native loop adapter; LiteLLM gateway; run one task end to end in Docker; ledger row per call.
- Exit: same task executed by two adapters with per-call cost attributed to the run.

### Phase 1 — MVP (Chris solo, self-hosted)
- Intake: **GitHub issues** (label trigger) + **MCP/CLI** task creation; PR comment follow-ups. Jira/Linear/Slack intake later.
- Code host: **GitHub only**.
- Adapters: **Claude Code**, **Cursor CLI**, **native loop**; Cursor Cloud Agents **opt-in per repo only**.
- Providers CRUD: Anthropic, OpenAI, OpenAI-compatible (vLLM, LM Studio), Ollama; LiteLLM gateway; self-hosted usage shown as **free (tokens only)**.
- Router: tiers T0–T3, classifier, YAML rules, escalation ladder; **no default per-task spend cap** (set per task); hard limit → stop + ask Chris to approve more spend. Estimated Cursor cost OK.
- Orchestrator (**Temporal**): lifecycle incl. `NeedsHuman`; declarative workflows; `role` / `verifier` / `gate` / `notify` / `custom` (**containers only**); roles `implementer`, `reviewer`, `fixer`, `summarizer` (+ `planner` when gated); **no fan-out**; PR creation; gates incl. `outcome_review`. Workflow authoring: **operator + PR-style YAML review**.
- **Stuck detection + notifications:** §4.8 watchdogs; **email always** + **Telegram if easy** + PR comments + dashboard inbox + `factory_inbox` MCP; **no on-call tool**.
- **Concurrency:** **3 running tasks/repo**, **10 open factory PRs/team**; overlap detection; rebase before PR.
- **Repo onboarding** + **data classification** (four levels, **`confidential` default**).
- **Verification:** Semgrep / gitleaks / OSV / Trivy; CI fix loop; change risk score. Mandated work scanners plug in later.
- Dashboard (TS): overview, queue, task detail, basic transcript, usage, providers, routing, profiles, workflows, needs-attention, repos, approvals, kill switch. Auth: local solo user (RBAC/SSO later).
- Observability: OTel + **Langfuse**; usage ledger; **30-day** transcript retention.
- Security: Docker sandbox, egress allowlist, GitHub App tokens, virtual keys, audit log (basic).
- **Ops:** Postgres PITR **RPO ≤ 15 min / RTO ≤ 4 h**; object-store versioning; config in git; health alerts to email/Telegram.
- Scope: code changes primary; review-only / docs / incident triage phased in as case types when ready. **Eval mining deferred.**
- Exit criteria: ≥ 50 real tasks; cost per merged PR visible; **zero tasks terminal without a human**; every stuck run → acknowledged notification; at least one custom container-step workflow; **never auto-merge**.

### Phase 2 — Team-ready
- ACP / Codex / Aider adapters; broader Cursor Cloud use where labeled.
- Linear/Jira/Slack intake; interactive Slack/Teams gate answers; Telegram already in MVP if shipped.
- Best-of-N (`judge`), scout; plan-then-execute default for T2+.
- Custom trace viewer; **eval mining from merged PRs**; eval gate on config changes; routing dry-run.
- Full budget hierarchy + anomaly detection; invoice reconciliation; notional/GPU self-hosted pricing options.
- Policy engine (OPA/Cedar); full RBAC + SSO; audit export.
- Orchestrator: `fanout` with **`integration-branch` → one human-reviewed PR**; webhook custom steps; `wait_for`.
- Memory, revert assist, DORA metrics, local `factory dev` mode.

### Phase 3 — Org scale & optimization
- Multi-tenant hardening; learning router; GPU cost modeling.
- Scheduled maintenance tasks (still human-merged).
- **Optional hybrid cloud worker pools** (deferred from MVP — "maybe later").
- Marketplace/SDK; docs generation case type; multi-region DR.

---

## 15. Key risks

| Risk | Mitigation |
|---|---|
| Vendor harnesses change CLI/output formats | Pinned versions, conformance kit in CI, raw-stream storage, ACP preference. |
| Opaque billing (Cursor-billed models) breaks unified budgets | Capability flags, time/turn caps, reconciliation, clearly labeled estimates; prefer BYO-key modes where offered. |
| Classifier mis-routes → cheap model wastes time, or everything gets T3 | Measure classifier accuracy; scout strategy; escalation briefs; bandit tuning. |
| Review burden shifts to humans (PR flood) | Per-team WIP limits, quality gates before PR, batching, reviewer load metrics. |
| Prompt injection / exfiltration | No secrets in sandbox, egress deny, gates, scanners. |
| Self-hosted models underperform in commercial harnesses | Route self-hosted only to T0/specialist roles by default; use native loop / Aider for them; eval before enabling. |
| Parallel runs collide (same files, stale bases) | Overlap detection + serialize, rebase before PR, conflict fixer, WIP limits (§4.6). |
| Stuck runs or unanswered gates go unnoticed | Orchestrator watchdogs independent of agents, acknowledged notifications with escalation chains (§4.8). |
| Custom workflows weaken safety | Orchestrator-enforced invariants (human PR gate, no merge step, policies, watchdogs), validation + dry-run + operator-only authoring (§4.2). |
| Notification fatigue → humans ignore alerts | Dedup, digests, quiet hours, severity levels, measuring ack latency per team. |

---

## 16. Decisions for Chris (locked)

Source of truth for locked answers: Project [`preferences.md`](../preferences.md). Summary: [`decisions-log.md`](./decisions-log.md). Canvas Open questions tab should mirror this section (coordinator-owned).

### Decided (locked) — earlier

1. **Autonomy / auto-merge — [Decided]** **NEVER.** No auto-merge under any circumstances. Human review required; human merges on the code host. Factory opens PRs and may request review; it does not merge.
2. **Hosting — [Decided]** Secure-first: **self-hosted / BYO-infra control plane**. Managed SaaS is not the default. Hybrid cloud workers: **none for now** (maybe later). See §3.2 and [`hosting-security-integration.md`](./hosting-security-integration.md).
3. **Data policy — [Decided]** Secure-first defaults: zero-retention where possible, no training on customer code, secrets never leave vault into sandboxes, repo code stays in customer-controlled infra when required, PII/code egress controls, audit everything. Relaxations are explicit, audited overrides. See §3.3.
4. **Primary tool surfaces — [Decided]** Optimize for **Claude Code CLI** (MCP, slash commands, hooks, headless for adapters) and the **Cursor app** (MCP + rules; CLI sandbox default; Cloud Agents API **opt-in per repo only**). See §5.6.
5. **Extensibility — [Decided]** Factory must be extendable with custom processes and agent workflows per case type. See §4.2.
6. **Human review of outcomes — [Decided]** Every run requires human review of the task outcome; stuck or blocked runs must notify a human. See §4.7–4.8.

### Decided (locked) — interview 2026-11-20

7. **First users — [Decided]** Chris solo. RBAC/SSO wait past MVP.
8. **Scope beyond coding — [Decided]** Includes code changes, review-only, docs, and incident triage (phased; not all day-one MVP unless stated).
9. **Cursor estimated cost — [Decided]** OK for MVP and fine long-term (esp. with subscriptions); tighten metering later if useful.
10. **Cursor Cloud Agents — [Decided]** Opt-in **per repo only**.
11. **MVP intake — [Decided]** GitHub issues + MCP/CLI; Jira later if needed.
12. **MVP code host — [Decided]** GitHub only.
13. **MVP gateway — [Decided]** LiteLLM behind our interface; revisit later if needed.
14. **MVP workflow engine — [Decided]** Temporal.
15. **Self-hosted cost display — [Decided]** Shown as free (tokens only, no $).
16. **Control-plane language — [Decided]** Prefer **Go** for control plane / runners; **TypeScript** where SDK alignment needs it (dashboard, adapters/MCP).
17. **MVP trace UI — [Decided]** Langfuse (Phoenix/Helicone alternatives; can swap later).
18. **Budget hard limit — [Decided]** Stop and ask Chris to approve more spend.
19. **Per-task spend cap — [Decided]** No default cap; set per task.
20. **Eval mining — [Decided]** Deferred; not MVP-critical.
21. **Transcript retention — [Decided]** Default 30 days.
22. **Human-reviewed scope — [Decided]** Per-task review is enough (PR on success, ack on failure); not every intermediate run.
23. **Notifications — [Decided]** Email always; Telegram for MVP if easy; Slack/Teams configurable later.
24. **On-call tool — [Decided]** None while solo (no PagerDuty/Opsgenie).
25. **SLAs — [Decided]** Accept defaults: gate 4h, `ask_human` 2h, PR reminder 2 days.
26. **Workflow authoring — [Decided]** Operator role + YAML/PR-style review.
27. **Custom workflow steps — [Decided]** Containers only (no in-process TypeScript SDK).
28. **Phase 2 fan-out — [Decided]** `integration-branch` → one human-reviewed PR. (MVP: no fan-out.)
29. **Cross-vendor reviewer — [Decided]** OK on confidential repos when both providers are zero-retention.
30. **Data classification — [Decided]** Four levels; `confidential` default for work repos.
31. **MVP scanners — [Decided]** Semgrep / gitleaks / OSV / Trivy; plug in mandated work tools later.
32. **Backup targets — [Decided]** RPO ≤ 15 min / RTO ≤ 4 h.
33. **Concurrency defaults — [Decided]** 3 running tasks/repo, 10 open factory PRs/team.
34. **Hybrid cloud workers — [Decided]** None for now; maybe later.

### Still open

None from the interview set. Implementation details (Telegram bot token, exact GitHub App permissions, first pilot repo) are build-time setup, not design blockers — track in the Phase 1 build plan.
