NOQERI ?= noqeri

check:
	python3 scripts/verify_registry.py
	$(NOQERI) check src/stashes_registry.noqeri
	$(NOQERI) check src/stashes_server.noqeri
	$(NOQERI) check tests/stashes_registry.noqeri

test: check
	@echo "Stashes Noqeri source checks passed"

api-build:
	$(CXX) -std=c++20 -O2 -Wall -Wextra -Wpedantic server/stashes_api.cpp -lcurl -o stashes-api

docker-build:
	docker build -t stashes-api:local .

run:
	$(NOQERI) run src/stashes_server.noqeri

