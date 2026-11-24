# Hosting, Security & Integration — Decision Write-up for Chris

Status: v1 · Date: 2026-11-18  
Parent design: [`factory-design.md`](./factory-design.md)

> Direct answers to your three open areas: **where to host**, **data/security defaults**, and **how to use the factory from Claude Code CLI and the Cursor app**. Secure-first over convenience. Auto-merge is out of scope forever — humans always merge.

---

## 1. Hosting recommendation

### Verdict

**Self-hosted / bring-your-own-infra for the control plane**, with **optional hybrid cloud workers**. Do **not** default to a managed multi-tenant SaaS control plane.

### Why (secure-first)

| Concern | Self-hosted / hybrid | Managed SaaS control plane |
|---|---|---|
| Task text, audit, routing, policies | Stay in your VPC / on-prem | Live in vendor DB |
| Secrets (Vault/KMS, provider keys) | Never leave your boundary | Vendor must hold or proxy them |
| Repo clones | Customer sandboxes by default | Easy to accidentally centralize |
| Blast radius | Your ops, your isolation | Shared-tenant risk unless dedicated |
| Convenience | You operate Compose/K8s | Faster day-1 |

For an engineering factory that touches private repos, **control of orchestration + secrets + audit outweighs convenience**. Hybrid keeps that control while allowing burst sandboxes.

### Recommended topologies

**A. Default — fully self-hosted**

```
Developer laptop / team VPC
├── Control plane (API, orchestrator, gateway, Postgres, dashboard)
├── Vault / cloud KMS (secrets stay here)
├── Runner workers + sandboxes (Docker/gVisor or K8s)
└── Outbound only to: code host, zero-retention model providers (or self-hosted vLLM/Ollama)
```

- **Solo / spike:** Docker Compose on one machine.
- **Team:** Helm chart on your Kubernetes; private network; SSO later.

**B. Optional hybrid — same control plane, burst workers**

```
Your VPC: control plane + Vault + Postgres + audit
        │ mTLS job pull
        ▼
Ephemeral cloud sandboxes (only for repos labeled allow-cloud-worker)
```

- Workers authenticate to *your* control plane; they do not own policy.
- **No** hybrid for repos marked `data:customer-only` / regulated.
- Provider API keys still only in *your* gateway — sandboxes get virtual keys only.

**C. Not recommended as default — managed SaaS control plane**

Only if you later want a convenience tier for non-sensitive open/internal projects. Even then: same merge rule (human only), same no-training rule, prefer zero-retention providers.

### What you run vs what agents run

| Component | Where |
|---|---|
| Dashboard, API, router, orchestrator, policy, audit | **Your** infra |
| LLM gateway + provider API keys | **Your** infra |
| Sandboxes (git worktree + Claude Code / Cursor CLI / …) | **Your** workers by default; optional approved cloud workers |
| Cursor Cloud Agents (remote) | Cursor infra — **opt-in per project policy only** |
| Self-hosted models (vLLM/Ollama) | **Your** GPU/CPU — required path when code must not leave |

### Packaging (actionable)

1. Phase 0/1: `docker compose up` → control plane + gateway + one worker.
2. Point `factory` CLI / MCP at `https://factory.internal` (or localhost).
3. Phase 2+: Helm + gVisor; optional worker pools with mTLS.

---

## 2. Security & data rules (defaults)

### Hard locks (do not relax)

| Rule | Default |
|---|---|
| **Auto-merge** | **Never.** Factory never merges. Humans merge after review. |
| **No training on customer code** | Enforce via provider settings + contracts; reject providers that train by default. |
| **Secrets in sandboxes** | **Never** mount Vault secrets or raw provider keys. Only: short-lived git token (branch-scoped) + gateway virtual key. |
| **Audit** | Mandatory for config, approvals, secret access, kills, policy overrides, routing decisions. |

### Strict defaults (relax only with explicit, audited override)

| Rule | Default | Example later relaxation |
|---|---|---|
| **Provider retention** | Zero-retention / no-log providers only for private repos | Allow retained providers on `sensitivity:low` projects |
| **Code residency** | Clones + agent execution on customer-controlled compute when self-hosted models or residency require it | Allow Cursor Cloud / hybrid workers for labeled repos |
| **Network egress** | Default-deny; allowlist code host, gateway, package registries, approved MCP | Add specific APIs per project |
| **PII / secret egress** | Gateway redaction; secret scan on diffs; block exfil paths | Narrow exceptions for known-safe tools |
| **Transcript / artifact retention** | Short (recommend **30 days**), encrypted, tenant-scoped | Longer for compliance or incident debug |
| **Remote vendor agents** | Off | On per repo with `allow_remote_agent: true` |

### Concrete control checklist

1. **Vault/KMS** holds GitHub App private key + Anthropic/OpenAI/etc. keys.
2. **Gateway** issues per-run virtual keys with budget + model allowlist; meters and redacts.
3. **Sandbox** env: `GIT_TOKEN` (short-lived), `ANTHROPIC_BASE_URL`/`OPENAI_BASE_URL` → gateway, `VIRTUAL_KEY`, MCP config — nothing else sensitive.
4. **Branch protection** on GitHub: factory App can push `factory/**` branches and open PRs; **cannot** merge; required reviewers ≥ 1.
5. **Router** refuses non-compliant providers for high-sensitivity repos *before* cost optimization.
6. **Kill switches** at orchestrator + gateway + runners.

### What “good” looks like for a sensitive repo

- Self-hosted control plane + workers in your VPC.
- Models: self-hosted vLLM **or** cloud provider with zero-retention + no-training.
- No Cursor Cloud Agents / no hybrid workers.
- Human plan gate (optional) + always human PR merge.
- Full audit export to your SIEM.

---

## 3. Integration guide — Claude Code CLI & Cursor app

Goal: a developer should invoke the factory **without leaving** Claude Code or Cursor for routine work. The factory still runs agents in sandboxes and opens PRs; **you** merge.

### Shared piece: Factory MCP server

Expose one MCP server (HTTP or stdio bridge) that both Claude Code and Cursor attach to:

| Tool | Purpose |
|---|---|
| `factory_create_task` | Create task from title/body/repo/branch; optional tier override |
| `factory_task_status` | Lifecycle, cost so far, PR URL |
| `factory_list_tasks` | My open factory tasks |
| `factory_answer_gate` | Answer `ask_human` / approve plan (if permitted) |
| `factory_cancel` | Cancel a run/task |
| `factory_tail_run` | Recent events / summary for a run |

Auth: personal API token or SSO-backed device flow; scoped to the developer’s tenant/projects.

Also ship a `factory` CLI that calls the same API (fallback when MCP isn’t configured).

---

### 3.1 Claude Code CLI (primary surface)

#### A. One-time setup

1. Deploy/reach the factory control plane (`FACTORY_URL`, e.g. `http://127.0.0.1:8080`).
2. Create an API token in the dashboard (`Developer` role is enough to create tasks).
3. Add Factory MCP to the project or user MCP config (illustrative):

```json
{
  "mcpServers": {
    "factory": {
      "command": "factory",
      "args": ["mcp", "serve"],
      "env": {
        "FACTORY_URL": "http://127.0.0.1:8080",
        "FACTORY_TOKEN": "${FACTORY_TOKEN}"
      }
    }
  }
}
```

4. Add slash commands under `.claude/commands/` (repo or personal):

- `/factory-fix` → “Create a factory task to fix: $ARGUMENTS”
- `/factory-implement` → “Create a factory task to implement: $ARGUMENTS”
- `/factory-status` → “Check status of my latest factory task for this repo”

5. Optional hooks: on session end, offer “Promote this session to a factory run” (copies summary into task body). **Never** auto-merge; hooks only create tasks / open PRs via the API.

6. Commit a thin `CLAUDE.md` note (or rely on factory-generated rules in sandboxes) so Claude knows: multi-file CI-backed work → prefer factory; local edits OK for tiny chores.

#### B. Day-to-day (interactive)

```text
cd my-repo
claude
# in Claude Code:
 /factory-fix flaky test in auth/session.refresh
# Claude calls factory_create_task via MCP
# … later …
 /factory-status
# → PR URL when ready → you review & merge on GitHub
```

#### C. What the factory does with Claude Code (unattended)

Inside a sandbox, the **Claude Code adapter** runs headless, e.g.:

```bash
claude -p --output-format stream-json \
  --mcp-config /run/factory/mcp.json \
  --allowedTools ... \
  "$TASK_INSTRUCTIONS"
```

With `ANTHROPIC_BASE_URL` + virtual key pointing at **your** gateway. That path is for workers, not for how you usually kick off work.

#### D. Headless from CI / scripts (optional)

```bash
factory task create \
  --repo org/my-repo \
  --title "Fix flaky auth test" \
  --body-file ./task.md \
  --wait-for-pr
```

---

### 3.2 Cursor app

#### A. One-time setup

1. Same `FACTORY_URL` + API token as above.
2. Register Factory MCP in Cursor (Settings → MCP, or project `.cursor/mcp.json`) using the same `factory mcp serve` command/env.
3. Add a project rule (`.cursor/rules/factory.mdc` or team rules), illustrative intent:

```text
When the user asks to "factory" a change, or the work needs an isolated
sandbox/CI verification, call factory_create_task via MCP instead of
editing everything locally. Do not merge PRs; humans merge.
```

4. Ensure GitHub PR UI (or Cursor’s PR view) is how you merge — factory will not.

#### B. Day-to-day (in Cursor Chat / Agent)

```text
You: Factory: add rate limiting to the billing API; open a PR
Cursor (via MCP): factory_create_task(...)
You: What's the status?
Cursor: factory_task_status → In review, PR #452
You: review PR on GitHub → merge yourself
```

#### C. How the factory uses Cursor as an executor (behind the scenes)

| Mode | Secure-first default? | Notes |
|---|---|---|
| **Cursor CLI in your sandbox** | **Yes — preferred** | You control network/secrets; cost may be estimated (Cursor-billed). |
| **Cursor Cloud Agents API** | **No — opt-in** | Code runs on Cursor infra; allow only if project policy permits egress. |

Developers do **not** need to pick this; routing/profiles do. You only decide org policy: “Cursor Cloud allowed on which repos?”

#### D. Cursor without MCP

Still works: dashboard, `factory` CLI in the integrated terminal, or GitHub issue label `factory`. MCP is the smooth path, not the only path.

---

### 3.3 Side-by-side cheat sheet

| Action | Claude Code | Cursor app |
|---|---|---|
| Attach tools | MCP config / `--mcp-config` | Cursor MCP settings / `.cursor/mcp.json` |
| Shortcuts | `.claude/commands/` slash cmds | Rules + natural language (“Factory: …”) |
| Promote local work | Optional hooks | Ask Chat to create task from selection |
| Unattended executor | Headless `claude -p` in sandbox | Cursor CLI in sandbox (default) or Cloud API (opt-in) |
| Merge | Human on code host | Human on code host |

---

## 4. What we still need from you

Already locked: **no auto-merge**; **self-hosted/hybrid hosting recommendation**; **secure-first data defaults**; **Claude Code + Cursor as primary surfaces**.

Still useful to confirm:

1. First users: solo vs one team vs org (RBAC/SSO timing).
2. OK with **estimated cost** for Cursor-billed runs?
3. Any repos that may use **Cursor Cloud Agents** / hybrid workers, or sandbox-only everywhere?
4. Transcript retention baseline (30 days OK?).
5. Primary intake besides MCP: GitHub issues first?
6. LiteLLM gateway + Temporal vs simpler MVP queue — OK with recommendations?

---

## 5. Pointers

- Full architecture, adapters, router, dashboard: [`factory-design.md`](./factory-design.md)
- Hosting detail in design: §3.2 · Data defaults: §3.3 · Integration: §5.6 · Security: §12 · Open questions: §16
