# emp-backend

Go backend of the Events Platform.

| Route | Result |
|---|---|
| `/healthz` | `200` while the process runs, with the version |
| `/readyz` | `200` when the database answers, otherwise `503` |

A merge to `dev` installs the backend in `test`. A merge to `main` installs it in `prod`. GitHub Actions builds the image and writes its tag to `emp-infra`, then Flux installs it.

Development rules are in [AGENTS.md](AGENTS.md).

## Read the test database

You need `kubectl` access to the cluster and the password of the user `readonly` from Doppler. Keep the tunnel open in one terminal:

```bash
make db-test-tunnel
```

Connect in a different terminal. `pgcli` asks for the password:

```bash
pgcli 'postgres://readonly@127.0.0.1:55433/app'
```

The user can only read. There is no tunnel to `prod`.
Test of the branch policy. Do not merge.
