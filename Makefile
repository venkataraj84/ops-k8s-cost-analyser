.PHONY: help ui build run dev mongo migrate migrate-status docker-api docker-ui docker helm-dev helm-staging helm-prod tidy clean

BIN := bin/ops-engine
API_IMAGE := ops-engine-api:latest
UI_IMAGE := ops-engine-ui:latest
NAMESPACE := ops-engine

help:
	@echo "ops-engine targets:"
	@echo "  make ui           - build the React UI into web/dist"
	@echo "  make build        - build UI + Go binary into $(BIN)"
	@echo "  make run          - build and run combined binary with mock data"
	@echo "  make dev          - run Go backend (mock) on :8080 (run 'cd web && npm run dev' separately)"
	@echo "  make mongo        - run a local MongoDB in Docker for multi-tenant testing"
	@echo "  make docker-api   - build the API image ($(API_IMAGE))"
	@echo "  make docker-ui    - build the UI image ($(UI_IMAGE))"
	@echo "  make docker       - build both images"
	@echo "  make helm-dev     - helm upgrade --install (dev values)"
	@echo "  make helm-staging - helm upgrade --install (staging values)"
	@echo "  make helm-prod    - helm upgrade --install (prod values)"

ui:
	cd web && npm install && npm run build

build: ui
	CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BIN) ./cmd/server

# Combined local run (binary serves API + WS + UI). Set OPS_MONGO_URI to enable
# multi-tenant persistence (see `make mongo`).
run: build
	OPS_MOCK_DATA=true OPS_CLUSTER_NAME=local ./$(BIN)

dev:
	OPS_MOCK_DATA=true OPS_CLUSTER_NAME=local go run ./cmd/server

mongo:
	docker run -d --rm --name ops-mongo -p 27017:27017 mongo:7

# Apply DB migrations. Requires OPS_MONGO_URI (defaults to local mongo).
migrate:
	OPS_MONGO_URI=$${OPS_MONGO_URI:-mongodb://localhost:27017} go run ./cmd/migrate

migrate-status:
	OPS_MONGO_URI=$${OPS_MONGO_URI:-mongodb://localhost:27017} go run ./cmd/migrate status

docker-api:
	docker build -f Dockerfile.api -t $(API_IMAGE) .

docker-ui:
	docker build -f Dockerfile.ui -t $(UI_IMAGE) .

docker: docker-api docker-ui

helm-dev:
	helm upgrade --install dev deploy/helm/ops-engine -n $(NAMESPACE) --create-namespace -f deploy/helm/ops-engine/values-dev.yaml

helm-staging:
	helm upgrade --install staging deploy/helm/ops-engine -n $(NAMESPACE) --create-namespace -f deploy/helm/ops-engine/values-staging.yaml

helm-prod:
	helm upgrade --install prod deploy/helm/ops-engine -n $(NAMESPACE) --create-namespace -f deploy/helm/ops-engine/values-prod.yaml

tidy:
	go mod tidy

clean:
	rm -rf bin web/dist
