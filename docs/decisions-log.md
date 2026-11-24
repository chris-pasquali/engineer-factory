# Decisions log

Locked answers from Chris. **Source of truth:** Project [`preferences.md`](../preferences.md). Design body: [`factory-design.md`](./factory-design.md) §16 (v0.4).

| # | Topic | Decision | Date |
|---|---|---|---|
| 1 | Auto-merge | Never. Human must review and merge every change. | 2026-11-18 |
| 2 | Hosting / data | Secure-first: self-hosted / BYO control plane; private/work code must not leave company infra or be used for training; prefer zero-retention or self-hosted models. | 2026-11-18 |
| 3 | Primary surfaces | Claude Code CLI + Cursor app (MCP). | 2026-11-18 |
| 4 | Extensibility | Extendable with custom processes and agent workflows per case type. | 2026-11-18 |
| 5 | Human review of outcomes | Every run requires human review of the task outcome; stuck/blocked runs notify a human. | 2026-11-18 |
| 6 | First users | Chris solo; RBAC/SSO wait past MVP. | 2026-11-20 |
| 7 | Scope | Code changes, review-only, docs, incident triage (phased). | 2026-11-20 |
| 8 | Cursor estimated cost | OK for MVP and long-term; tighten metering later if useful. | 2026-11-20 |
| 9 | Cursor Cloud Agents | Opt-in per repo only. | 2026-11-20 |
| 10 | MVP intake | GitHub issues + MCP/CLI; Jira later if needed. | 2026-11-20 |
| 11 | MVP code host | GitHub only. | 2026-11-20 |
| 12 | MVP gateway | LiteLLM behind our interface; revisit later if needed. | 2026-11-20 |
| 13 | MVP workflow engine | Temporal. | 2026-11-20 |
| 14 | Self-hosted cost display | Free (tokens only, no $). | 2026-11-20 |
| 15 | Languages | Prefer Go for control plane / runners; TypeScript where SDK alignment needs it (dashboard, adapters). | 2026-11-20 |
| 16 | MVP trace UI | Langfuse (Phoenix/Helicone alternatives; can swap). | 2026-11-20 |
| 17 | Budget hard limit | Stop and ask Chris to approve more spend. | 2026-11-20 |
| 18 | Per-task spend cap | No default; set per task. | 2026-11-20 |
| 19 | Eval mining from merged PRs | Deferred; not MVP-critical. | 2026-11-20 |
| 20 | Transcript retention | Default 30 days. | 2026-11-20 |
| 21 | Human-reviewed scope | Per-task review enough (PR on success, ack on failure). | 2026-11-20 |
| 22 | Notifications | Email always; Telegram for MVP if easy; Slack/Teams later. | 2026-11-20 |
| 23 | On-call tool | None while solo. | 2026-11-20 |
| 24 | SLAs | Gate 4h, ask_human 2h, PR reminder 2 days. | 2026-11-20 |
| 25 | Workflow authoring | Operator role + YAML/PR-style review. | 2026-11-20 |
| 26 | Custom workflow steps | Containers only (no in-process TS SDK). | 2026-11-20 |
| 27 | Phase 2 fan-out | Integration branch → one human-reviewed PR. (MVP: no fan-out.) | 2026-11-20 |
| 28 | Cross-vendor reviewer | OK on confidential when both providers are zero-retention. | 2026-11-20 |
| 29 | Data classification | Four levels; confidential default for work repos. | 2026-11-20 |
| 30 | MVP scanners | Semgrep / gitleaks / OSV / Trivy; mandated work tools later. | 2026-11-20 |
| 31 | Backup targets | RPO ≤ 15 min / RTO ≤ 4 h. | 2026-11-20 |
| 32 | Concurrency defaults | 3 running tasks/repo, 10 open factory PRs/team. | 2026-11-20 |
| 33 | Hybrid cloud workers | None for now; maybe later. | 2026-11-20 |

Build sequencing: [`phase-1-build-plan.md`](./phase-1-build-plan.md).
