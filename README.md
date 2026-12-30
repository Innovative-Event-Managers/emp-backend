# emp-backend

Go backend of the Events Platform.

| Route | Result |
|---|---|
| `/healthz` | `200` while the process runs, with the version |
| `/readyz` | `200` when the database answers, otherwise `503` |

A merge to `dev` installs the backend in `test`. A merge to `main` installs it in `prod`. GitHub Actions builds the image and writes its tag to `emp-infra`, then Flux installs it.

Development rules are in [AGENTS.md](AGENTS.md).

## Run the backend on your computer

You need Go, Docker with Compose, `make` and the Doppler CLI, with access to the Doppler project `be`. Sign in one time with `doppler login`.

| Command | Result |
|---|---|
| `make run-local-app` | Starts the local services and the backend on `http://localhost:8080`. Ctrl+C stops the backend |
| `make test` | Runs all tests with their own database |
| `make local-storage-up` | Starts only the local services |
| `make local-storage-down` | Stops the local services. The development data stays |

| Local service | Address | Use |
|---|---|---|
| `local-db` | `localhost:15432`, database `app_dev` | Development data |
| `tests-only-db` | `localhost:15434`, database `app_tests_only` | Only for `make test`, which deletes all its data |
| `local-s3` | `localhost:9000`, console on `http://localhost:9001` | S3-compatible storage. The backend does not use it yet |
| `local-traces` | `http://localhost:10428/select/vmui` | Traces of the local backend. A trace appears after approximately one minute |

The settings come from the Doppler config `local`. Do not make `.env` files. The local users and passwords are in `docker-compose.yml`. They are not secrets.

To delete all local data and start again, run `docker compose down --volumes`.

## Logs and traces

Each request makes one log line and one trace. The log line has the field `trace_id`. Health checks of Kubernetes make none.

| Data | Address | How to select the environment |
|---|---|---|
| Logs, 14 days | `https://logs.eventmanagers.fyi/select/vmui` | `{kubernetes.pod_namespace="test",kubernetes.container_name="be"}` |
| Traces, 7 days | `https://traces.eventmanagers.fyi/select/vmui` | `"resource_attr:deployment.environment.name":="test"` |

Use `prod` in place of `test` for production. To go from a log line to its trace, copy the `trace_id` and select **TraceID** in the menu of the traces page. On your computer, the logs are only in the terminal.

## Read the test database in the cluster

You need `kubectl` access to the cluster and the password of the user `readonly` from Doppler. Keep the tunnel open in one terminal:

```bash
make test-db-tunnel
```

Connect in a different terminal. `pgcli` asks for the password:

```bash
pgcli 'postgres://readonly@127.0.0.1:55433/app'
```

The user can only read. There is no tunnel to `prod`.
