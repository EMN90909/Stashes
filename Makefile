NOQERI ?= noqeri

check:
	$(NOQERI) check src/nodules_registry.noqeri
	$(NOQERI) check src/nodules_server.noqeri
	$(NOQERI) check tests/nodules_registry.noqeri

test: check
	@echo "Nodules Noqeri source checks passed"

run:
	$(NOQERI) run src/nodules_server.noqeri

