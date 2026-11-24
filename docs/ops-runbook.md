# Ops runbook

Targets: recovery point **15 minutes**, recovery time **4 hours**. The dry-run in `make exit-bar` checks a fake manifest. It does not restore a second environment.

## Up and down

```bash
cp .env.example .env
make up          # Postgres, MinIO, LiteLLM, Temporal, Temporal UI
make migrate
make run-api     # separate terminal
make run-worker  # separate terminal
```

`make down` stops Compose and drops volumes.

Liveness: `GET /healthz`. Readiness: `GET /readyz` pings Postgres when the API was started with `FACTORY_DATABASE_URL`. A failed ready check notifies email and Telegram when those channels are configured. Deduped for one hour.

## Kill switch

The switch is a row in `kill_switch` (migration `000005`) and an audit row in `audit_log`. The API and the worker both read that table. A global or `team` scope makes the gateway client return **403** before a chat completion and makes `CheckCapacity` refuse new runs.

```bash
factory kill global on --reason "stop spend"
factory kill repo owner/name on --reason "stop this repo"
factory kill global off
make kill-all
```

Clearing a scope deletes the active row and appends `kill_clear`. It does not delete audit history. The in-memory book used by unit tests is not the production store. Postgres itself was not running in CI, so the SQL book is unverified against a live server. `FileBook` is the tested persistence double.

This does **not** call LiteLLM to revoke virtual keys. A process that already holds a key stops on its next gateway call only if it is using this client.

## Backup and restore

| Data | Method |
|---|---|
| Factory Postgres | `deploy/postgres/pitr.conf`: `archive_mode=on`, `archive_timeout=300` (inside 15 minutes). Ship WAL and a nightly base backup to bucket `factory-backups`. |
| Temporal | Same Postgres. It is in the same backup set. |
| MinIO | Compose `minio-init` enables versioning on `factory-artifacts` and `factory-backups`. |
| Config | Git: `workflows/`, `routing/`, `factory.yaml`. |

`make backup` only writes a fake manifest under the test. Production `pg_dump` and `mc mirror` were not executed here.

Restore drill, budgeted at 3h 50m:

1. Declare the incident and turn the global kill switch on (5m).
2. Provision a replacement host (30m).
3. Restore the Postgres base backup and WAL (90m).
4. Confirm Temporal uses that database (15m).
5. Restore MinIO object versions (30m).
6. Clone the config git mirror (10m).
7. `make migrate`, start API and worker, leave the kill switch on (20m).
8. Move anything in flight to NeedsHuman, then turn the kill switch off (30m).

## Retention

Transcripts, diffs, and command logs expire after **30 days** (`ops.TranscriptRetention`, same value as `runner.TranscriptRetention`). `ops.RunRetention` deletes due objects. Schedule it hourly next to the API. The job was tested with an in-memory bucket, not MinIO.

## Upgrade

1. Read `migrations/*.up.sql` in numeric order. Each up file has a down file (`ops.CheckMigrations`).
2. Take a backup manifest first.
3. `make migrate` (`factory-api --migrate-only`).
4. Roll API, then worker. In-flight Temporal workflows stay on the revision they started.
5. `GET /readyz` before turning a kill switch off.

To roll back one migration, apply the matching `.down.sql` only after the newer binaries are stopped. Do not edit an applied up file in place.

## Load limits

`MaxRunningPerRepo` is 3. `MaxOpenFactoryPRs` is 10 for the team (one team while this is single-tenant). `Admit` refuses the next run. A fourth concurrent task on a repo stays queued.

## Container and secrets review

`ops.ReviewTree` checks, and CI runs it:

- Compose services are not privileged.
- Postgres and MinIO have healthchecks.
- The LiteLLM config mount is read-only.
- API and worker images set `USER nonroot`. The sandbox image sets `USER factory`.
- `.env.example` contains no `sk-ant-`, `ghp_`, or `AKIA` value.
- `deploy/postgres/pitr.conf` keeps `archive_timeout` inside 15 minutes.

Sandbox env may carry a short-lived git token and a gateway virtual key. `runner.ForbiddenEnvKeys` drops provider keys, GitHub app keys, database URLs, and admin tokens. Raw provider keys stay on the LiteLLM host.

Reviewed, not executed: the MinIO curl healthcheck inside the image, and a non-root Postgres image (the upstream `postgres:16-alpine` image still starts as root).
