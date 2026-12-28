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
# project name lets it run beside `make test`. PKG=internal/provider plants only
# the faults of that package. caught.tsv keeps the test that caught each fault, so
# that the next run starts with it; it is the only file the container can change.
test-mutation:
	@trap '$(MUTATION_COMPOSE) down --volumes --remove-orphans --rmi local' EXIT; \
	trap 'exit 130' INT TERM; \
	$(MUTATION_COMPOSE) build go-mutation && \
	$(MUTATION_COMPOSE) run --rm \
		-v "$(CURDIR)/tools/mutation/caught.tsv:/caught.tsv" -e MUTATION_CAUGHT=/caught.tsv \
		go-mutation $(PKG)

AUDIT_COMPOSE := docker compose -p campaign-composer-audit -f compose.test.yaml --profile audit

.PHONY: audit
# Looks for known vulnerabilities in the Go and npm packages. It needs the
# network, so it is not part of `make test`. Both checks run, and it fails if
# either of them fails or cannot ask.
audit:
	@trap '$(AUDIT_COMPOSE) down --volumes --remove-orphans --rmi local' EXIT; \
	trap 'exit 130' INT TERM; \
	$(AUDIT_COMPOSE) build go-audit web-audit || exit 1; \
	$(AUDIT_COMPOSE) run --rm go-audit; go=$$?; \
	$(AUDIT_COMPOSE) run --rm web-audit; npm=$$?; \
	echo "govulncheck: exit $$go, npm audit: exit $$npm"; \
	[ $$go -eq 0 ] && [ $$npm -eq 0 ]
