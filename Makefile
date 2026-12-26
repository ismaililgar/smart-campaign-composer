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

MUTATION_COMPOSE := docker compose -p campaign-composer-mutation -f compose.test.yaml

.PHONY: test-mutation
# Plants faults in a copy of the code and fails if the tests miss one. Its own
# project name lets it run beside `make test`.
test-mutation:
	@trap '$(MUTATION_COMPOSE) down --volumes --remove-orphans --rmi local' EXIT; \
	trap 'exit 130' INT TERM; \
	$(MUTATION_COMPOSE) build go-mutation && \
	$(MUTATION_COMPOSE) run --rm go-mutation
