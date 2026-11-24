# Operator command reconciliation (M0–M8)

The store copy of `factory-operator-manual.md` still marks several commands as *available once Mx ships*. Those milestones are merged. This file is the command list that matches the repo. The store manual was not edited.

`make up` starts Postgres, MinIO, LiteLLM, Temporal, and Temporal UI. It does not start Langfuse, Mailhog, the API, the worker, or the dashboard. API and worker images are behind the Compose profile `full`. The dashboard is `npm run dev` in `services/dashboard` (port 3310). Health is `GET /healthz` (process up) and `GET /readyz` (dependencies). There is no `/health` route.

| Manual text | What shipped |
|---|---|
| `factory task create --body-file ./task.md` | `factory task create --title … --body … --repo owner/name`. There is no `--body-file` flag. |
| `factory inbox` | `factory task inbox` |
| `factory gate answer <id> --decision approve` | No CLI subcommand. `POST /v1/gates/{id}/answer` with `{"decision","comment"}`, the dashboard Approvals page, or MCP `factory_answer_gate`. |
| `factory task create --budget-usd` and `factory task set-budget` | Not on the CLI. Budgets are enforced in the router and the workflow budget gate. |
| `factory kill global on` | `factory kill global on --reason "…"`. Per repo: `factory kill repo owner/name on --reason "…"`. Off: `factory kill global off`. Emergency: `make kill-all` against a running API. |
| `factory provider add …` | No CLI. Providers are edited in the dashboard. Rows store a secret ref, not a raw key. |
| `factory repo init org/pilot` | No CLI. `verify.InitDraft` writes a confidential `factory.yaml` in process. Branch protection is still a GitHub setting. |
| `factory mcp serve` | The MCP server is `services/mcp-server` (`make mcp-build`). It is not a subcommand of `factory`. |
| `make up` includes Langfuse, Mailhog, api, worker, runner, mcp, dashboard | See the first paragraph. |
| Dashboard “Test connection” for providers | Not built. The providers page edits name and kind locally. |

Gates the API and workflow know: `plan_approval`, `ask_human`, `budget`, `pr_review`. `outcome_review` is named in the manual and is not a separate gate type in the workflow.
