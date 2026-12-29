# Opens a tunnel to the test database until you press Ctrl+C. Then connect in a different terminal:
#   pgcli 'postgres://readonly@127.0.0.1:55433/app'
# The port is not 5432, so that a local tool does not use the shared database by accident.
.PHONY: db-test-tunnel
db-test-tunnel:
	kubectl --context vps-prod -n test port-forward svc/pg-test-rw 55433:5432
