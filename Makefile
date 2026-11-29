NOQERI ?= noqeri

check:
	python3 scripts/verify_registry.py
	$(NOQERI) check src/nodules_registry.noqeri
	$(NOQERI) check src/nodules_server.noqeri
	$(NOQERI) check tests/nodules_registry.noqeri

test: check
	@echo "Nodules Noqeri source checks passed"

api-build:
	$(CXX) -std=c++20 -O2 -Wall -Wextra -Wpedantic server/nodules_api.cpp -lcurl -o nodules-api

docker-build:
	docker build -t nodules-api:local .

run:
	$(NOQERI) run src/nodules_server.noqeri

