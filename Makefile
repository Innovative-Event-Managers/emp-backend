# Local development. README.md tells how to prepare the computer.
.PHONY: local-up local-down run test

# Starts the local databases and MinIO, and waits until they are ready.
local-up:
	docker compose up --detach --wait

# Stops them. The development data stays.
local-down:
	docker compose down

# Runs the backend on http://localhost:8080. The settings come from Doppler, always from "local".
run: local-up
	doppler run --project be --config local -- go run ./cmd/api

# Runs all tests. The address is fixed here, so that the tests cannot use a different database by accident.
test:
	docker compose up --detach --wait local-db-tests-only
	TEST_DATABASE_URL='postgres://app:local-only@localhost:15434/app_tests_only?sslmode=disable' \
		go test -race -count=1 ./...

# Opens a tunnel to the test database until you press Ctrl+C. Then connect in a different terminal:
#   pgcli 'postgres://readonly@127.0.0.1:55433/app'
# The port is not 5432, so that a local tool does not use the shared database by accident.
.PHONY: db-test-tunnel
db-test-tunnel:
	kubectl --context vps-prod -n test port-forward svc/pg-test-rw 55433:5432
