# emp-backend

Go backend of the Events Platform. It uses PostgreSQL and runs in Kubernetes. The manifests are in the repository `emp-infra`.

## Rules

- This repository is public. Never add a secret value, an email address or a private IP address. Secrets are in Doppler.
- `dev` and `main` accept changes only through a pull request. Only `dev` can go into `main`, with a merge commit and never with a squash.
- A merge to `dev` changes `test`. A merge to `main` changes production. Ask user before each merge.
- Run the checks below before each commit.

## Checks

```bash
actionlint            # for a change in .github/workflows
gofmt -l .            # must print nothing
go vet ./...
make test             # needs Docker. Plain "go test" skips the database tests
```

The database tests delete the schema `public`. They accept only the database `app_tests_only` on localhost, which `docker-compose.yml` and CI make. Only `internal/migrator` can use this database, because Go tests the packages at the same time. Do not weaken this check, and never set `TEST_DATABASE_URL` in Doppler. Never use the port of `make test-db-tunnel` (55433) for them or for `DATABASE_URL`: that is the shared `test` database.

## Structure

- `cmd/api`: start and stop of the process. No business logic.
- `internal/config`: settings from the environment. `APP_ENV` comes from Doppler, `DATABASE_URL` from CloudNativePG. On a developer computer, both come from the Doppler config `local`. To add a setting, add a tagged field to the struct of its area. Before the merge, add a required variable to Doppler or to the Deployment, because without it the new pod does not start. Never return or log an error of `caarlos0/env` directly, because it can contain the value.
- `internal/database`: the connection pool.
- `internal/migrator`: applies the migrations at the start of the service.
- `internal/httpapi`: the HTTP routes. `observe` makes one log line and one trace for each request.
- `internal/telemetry`: the start of the traces, and the `trace_id` in the logs. `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` comes from the Deployment or the `Makefile`. If it is empty, there are no traces, and the service works as usual.

## Conventions

- **Contract with the cluster:** port 8080, user 65532, a read-only root file system, `/healthz` and `/readyz`. `/healthz` never uses the database.
- **Errors:** add context with `fmt.Errorf("...: %w", err)`. Log an error one time, at the top. Do not send internal errors to the client.
- **Logs:** use `log/slog`. Use the functions with a context (`slog.InfoContext`), because they add the `trace_id`. Never log a secret, a token, a URL with a password or personal data.
- **Traces:** give the `ctx` of the request to each function, so that a database query is part of its trace. The same rule as for logs applies to span attributes. Never put a secret or personal data in a URL path, because the path is saved. Do not turn on query parameters in `otelpgx`. Make a span by hand only for a slow step that is not a request or a query.
- **Context:** each function that does I/O takes a `context.Context` first. Each external call has a timeout.
- **SQL:** use parameters (`$1`). Never make SQL from strings that contain input. Close all rows.
- **Connections:** the pool has a maximum of 12 for each copy. `pg-prod` permits 100, and up to 5 copies run during an update. Do not increase the pool without this calculation.
- **Dependencies:** add one only if the standard library is not sufficient.
- **Names:** package-level names have no `_` prefix. This is different from the Uber guide.

## Migrations

- Files are in `internal/migrator/ddls/YYYY`, with the name `NNNNN_name.sql` and the goose format. Never change a file that is in `dev` or `main`. Add a new one.
- The numbers continue in a new year: `2026/00014`, then `2027/00015`. goose sorts by the number and ignores the folder.
- Each file needs a Down section that reverts its Up section. The tests run the Down section, but the service never does. A Down section restores the schema, not deleted data.
- The old and the new version run together during an update. Thus each migration must work with both versions (expand and contract):
  1. Expand: add the new column or table. The code writes to both.
  2. Contract, in a later release: remove the old one when no version uses it.
- Never rename or remove a column in the release that stops its use.
- A new column with `NOT NULL` needs a default value.
- The migration and the wait for the lock must be shorter than 165 seconds (`migrateTimeout`). After that, the service stops with an error.
- A rollback of the image does not roll back the database.
