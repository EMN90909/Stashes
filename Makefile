NOQERI ?= noqeri

check:
	python3 scripts/verify_registry.py
	$(NOQERI) check src/nodules_registry.noqeri
	$(NOQERI) check src/nodules_server.noqeri
	$(NOQERI) check tests/nodules_registry.noqeri

test: check
	@echo "Nodules Noqeri source checks passed"

run:
	$(NOQERI) run src/nodules_server.noqeri

