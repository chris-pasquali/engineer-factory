# Factory MCP server

TypeScript MCP server for Claude Code and Cursor. Talks to `factory-api` over HTTP.

## Tools

| Tool | Purpose |
|---|---|
| `factory_create_task` | Create a task |
| `factory_task_status` | Get task by id |
| `factory_list_tasks` | List tasks |
| `factory_inbox` | Open gates + NeedsHuman |
| `factory_answer_gate` | Answer a gate |
| `factory_cancel` | Cancel a task |
| `factory_tail_run` | Recent task events |

## Dev

```bash
cd services/mcp-server
npm install
npm run build
npm test
FACTORY_URL=http://127.0.0.1:8080 FACTORY_TOKEN=dev-admin-token-change-me npm start
```

Repo samples: `/.mcp.json`, `/.cursor/mcp.json`, `/.claude/commands/`, `/.cursor/rules/factory.mdc`.
