TEST_COMPOSE := docker compose -p campaign-composer-test -f compose.test.yaml

.PHONY: test
# Runs every test in Docker and removes the containers, networks and images it
# made, whether the tests pass or not.
test:
	@trap '$(TEST_COMPOSE) down --volumes --remove-orphans --rmi local' EXIT; \
	trap 'exit 130' INT TERM; \
	$(TEST_COMPOSE) build && \
	$(TEST_COMPOSE) run --rm web-test && \
	$(TEST_COMPOSE) run --rm go-test
