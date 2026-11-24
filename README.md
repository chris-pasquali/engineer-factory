# engineer-factory

Self-hosted AI Engineering Factory (Phase 1). Turns engineering tasks into reviewed PRs via sandboxed agents. **Never auto-merges** — humans always merge.

Design: [`docs/factory-design.md`](docs/factory-design.md) · Build plan: [`docs/phase-1-build-plan.md`](docs/phase-1-build-plan.md)

## Status (this branch)

| Milestone | Scope | Status |
|---|---|---|
| **M0** Spike | Compose stack, LiteLLM, Claude Code + native adapters, usage ledger, `make spike` | Implemented (mock path verified in CI; live needs your keys) |
| **M1** Skeleton | `factory-api`, Postgres schema v1, Temporal `TaskWorkflow` stub, CLI, `factory.yaml` | Implemented (unit-tested; full Temporal path needs `make up`) |

## Quick start

```bash
cp .env.example .env
make up          # Postgres, MinIO, LiteLLM, Temporal (+ UI on :8088)
make build
make run-api     # :8080
make run-worker  # Temporal worker
```

```bash
export FACTORY_TOKEN=dev-admin-token-change-me
./bin/factory task create --title "Fix flake"
./bin/factory task list
./bin/factory task status <id>
```

## M0 spike

Default is a **mock OpenAI-compatible gateway** (no provider keys, no Docker required for the harness itself):

```bash
make spike
# → .tmp/spike/summary.json + usage_ledger.jsonl
```

### Live spike (Chris's keys)

1. Put keys in `.env` (never commit): `ANTHROPIC_API_KEY` and/or `OPENAI_API_KEY`.
2. `make up` so LiteLLM is on `:4000`.
3. Optionally install Claude Code CLI and set `CLAUDE_CLI`.
4. Run:

```bash
export SPIKE_MODE=live
export SPIKE_GATEWAY_URL=http://localhost:4000
export SPIKE_VIRTUAL_KEY=sk-spike-virtual   # or a LiteLLM virtual key you create
export ANTHROPIC_API_KEY=...               # used by LiteLLM host only
make spike
```

Sandbox env gets **only** the virtual key (+ optional scoped git token later). Provider keys stay on the gateway host.

Build the sandbox image:

```bash
docker build -f deploy/sandbox/Dockerfile -t factory-sandbox:dev .
```

## Make targets

| Target | Purpose |
|---|---|
| `make up` / `make down` | Compose stack |
| `make spike` | M0 fixture via both adapters |
| `make test` | Unit tests |
| `make lint` | `go vet` + `gofmt` |
| `make build` | API, worker, CLI, spike binaries |

## Layout

See `docs/phase-1-build-plan.md` §2. Go control plane under `cmd/` + `internal/`; adapters under `adapters/`; TypeScript MCP/dashboard arrive in later milestones.

## Auth

Single admin API token: `FACTORY_ADMIN_TOKEN` (default in `.env.example` for local only). Send `Authorization: Bearer <token>`.

## Invariants

- No merge API or Temporal activity.
- Default repo classification: `confidential`.
- Cursor Cloud: off unless per-repo opt-in (later).
