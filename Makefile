TEST_COMPOSE := docker compose -p campaign-composer-test -f compose.test.yaml

# The browser test. It writes the screenshot of a failure into e2e/results, as
# the user who runs make.
BROWSER_TEST := mkdir -p e2e/results && $(TEST_COMPOSE) run --rm --user "$$(id -u):$$(id -g)" \
	-v "$(CURDIR)/e2e/results:/results" browser-test

.PHONY: test
# Runs every test in Docker and removes the containers, networks and images it
# made, whether the tests pass or not.
test:
	@trap '$(TEST_COMPOSE) down --volumes --remove-orphans --rmi local' EXIT; \
	trap 'exit 130' INT TERM; \
	$(TEST_COMPOSE) build && \
	$(TEST_COMPOSE) run --rm web-test && \
	$(TEST_COMPOSE) run --rm go-test && \
	$(BROWSER_TEST)

MUTATION_COMPOSE := docker compose -p campaign-composer-mutation -f compose.test.yaml

.PHONY: test-chaos
# Runs the chaos test with many seeds: 10 new ones, SEEDS=30 for more, SEED=7 for
# one. A seed that fails is printed with the command that runs it again; nothing
# is repeated. `make test` runs it with one fixed seed.
SEEDS ?= 10
CHAOS_COMPOSE := docker compose -p campaign-composer-chaos -f compose.test.yaml
test-chaos:
	@trap '$(CHAOS_COMPOSE) down --volumes --remove-orphans --rmi local' EXIT; \
	trap 'exit 130' INT TERM; \
	$(CHAOS_COMPOSE) build go-test && \
	$(CHAOS_COMPOSE) run --rm -e CHAOS_SEED=$(SEED) -e CHAOS_SEEDS=$(SEEDS) go-test \
		go test -race -count=1 -timeout 60m -v -run '^TestLoginChaos$$' ./internal/chaos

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

EVAL_COMPOSE := docker compose -p campaign-composer-eval -f compose.eval.yaml

.PHONY: eval
# Measures the segments, behavior and texts of 25 briefs; the report goes to
# eval/results. With a key in .env it calls Claude and costs money: it shows the
# cost and sends nothing unless SPEND=yes. MOCK=1 takes the mock in spite of a key.
# BRIEFS=unseen takes the 20 briefs nothing was tuned for.
eval:
	@trap '$(EVAL_COMPOSE) down --volumes --remove-orphans --rmi local' EXIT; \
	trap 'exit 130' INT TERM; \
	mkdir -p eval/results && $(EVAL_COMPOSE) build && \
	SPEND=$(SPEND) MOCK=$(MOCK) BRIEFS=$(BRIEFS) $(EVAL_COMPOSE) run --rm --user "$$(id -u):$$(id -g)" \
		-v "$(CURDIR)/eval/results:/results" eval

AUDIT_COMPOSE := docker compose -p campaign-composer-audit -f compose.test.yaml --profile audit

.PHONY: audit
# Looks for known vulnerabilities in the Go and npm packages. It needs the
# network, so it is not part of `make test`. All checks run, and it fails if
# one of them fails or cannot ask.
audit:
	@trap '$(AUDIT_COMPOSE) down --volumes --remove-orphans --rmi local' EXIT; \
	trap 'exit 130' INT TERM; \
	$(AUDIT_COMPOSE) build go-audit web-audit e2e-audit || exit 1; \
	$(AUDIT_COMPOSE) run --rm go-audit; go=$$?; \
	$(AUDIT_COMPOSE) run --rm web-audit; npm=$$?; \
	$(AUDIT_COMPOSE) run --rm e2e-audit; e2e=$$?; \
	echo "govulncheck: exit $$go, npm audit: exit $$npm (web), $$e2e (e2e)"; \
	[ $$go -eq 0 ] && [ $$npm -eq 0 ] && [ $$e2e -eq 0 ]
