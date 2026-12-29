# emp-backend

Go backend of the Events Platform.

| Route | Result |
|---|---|
| `/healthz` | `200` while the process runs, with the version |
| `/readyz` | `200` when the database answers, otherwise `503` |

A merge to `dev` installs the backend in `test`. A merge to `main` installs it in `prod`. GitHub Actions builds the image and writes its tag to `emp-infra`, then Flux installs it.

Development rules are in [AGENTS.md](AGENTS.md).
