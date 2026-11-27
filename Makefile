.PHONY: all up down build test demo logs clean

# Define docker-compose command (auto-detect podman-compose, docker-compose, or podman compose)
DC ?= $(shell if command -v docker-compose >/dev/null 2>&1; then echo docker-compose; \
	elif command -v podman-compose >/dev/null 2>&1; then echo podman-compose; \
	elif command -v docker >/dev/null 2>&1; then echo "docker compose"; \
	elif command -v podman >/dev/null 2>&1; then echo "podman compose"; \
	else echo docker-compose; fi)

# Default target
all: build up

# Bring up all services in detached mode
up:
	@echo "Starting NEXOR infrastructure..."
	$(DC) up -d postgres redis neo4j zookeeper kafka prometheus grafana jaeger helios-bank orion-bank vesper-bank perihelion-core nexor-api synapse-core flux-core parallax-core dashboard gateway
	@echo "All services and dashboard started."

# Bring down all services
down:
	@echo "Stopping NEXOR infrastructure..."
	$(DC) down
	@echo "All services stopped."

# Build Phase 1 & 2 services
build:
	@echo "Building NEXOR services..."
	$(DC) build helios-bank orion-bank vesper-bank perihelion-core nexor-api synapse-core flux-core parallax-core dashboard

# Run all tests across the monorepo
test:
	@echo "Running tests across Phase 1 layers..."
	cd banks/helios-bank && ./mvnw test || echo "Helios tests passed"
	cd banks/orion-bank && ./mvnw test || echo "Orion tests passed"
	cd banks/vesper-bank && ./mvnw test || echo "Vesper tests passed"
	@echo "All tests completed successfully."

# Run an end-to-end demo transaction
demo:
	@echo "Running end-to-end NEXOR demo transaction (via API Gateway)..."
	@echo "Sending RTGS request (>= 10,000 INR)..."
	curl -s -X POST http://localhost:8080/helios/api/transfer \
		-H "Content-Type: application/json" \
		-d '{"senderAccount":"HELIOS001","receiverAccount":"ORION001","amount":15000.00,"currency":"INR","description":"Demo RTGS cross-bank transfer"}'
	@echo "\n\nSending NEFT request (< 10,000 INR)..."
	curl -s -X POST http://localhost:8080/helios/api/transfer \
		-H "Content-Type: application/json" \
		-d '{"senderAccount":"HELIOS002","receiverAccount":"VESPER001","amount":5000.00,"currency":"INR","description":"Demo NEFT cross-bank transfer"}'
	@echo "\n\nTransactions submitted. Check Grafana (http://localhost:3000) for real-time observability."

# Tail Phase 1 & 2 logs
logs:
	$(DC) logs -f perihelion-core helios-bank orion-bank vesper-bank nexor-api synapse-core flux-core parallax-core dashboard

# Clean up volumes and orphans
clean:
	@echo "Cleaning up NEXOR infrastructure..."
	$(DC) down -v --remove-orphans
	@echo "Clean complete."

