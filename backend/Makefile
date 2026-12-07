# Backend dev helpers. Run `make help`.
# The Docker targets build from ./Dockerfile; no compose required.

IMAGE ?= song-recommendation-server-backend:dev
CONTAINER ?= song-recommendation-server-backend
PORT ?= 8080
BINARY ?= bin/api
DOCKER_RUN_ARGS ?=

.DEFAULT_GOAL := help
.PHONY: help dev run build test vet fmt docker-build docker-run docker-stop clean

help: ## Show this help
	@awk 'BEGIN {FS = ":.*## "; printf "\nUsage:\n  make <target>\n\nTargets:\n"} /^[a-zA-Z0-9_-]+:.*## / {printf "  %-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

dev: docker-build docker-run ## Build and run the backend image

run: ## Run the API locally
	go run ./cmd/api

build: ## Build the API binary into bin/api
	go build -o $(BINARY) ./cmd/api

test: ## Run all Go tests
	go test ./...

vet: ## Run go vet
	go vet ./...

fmt: ## Format Go source
	go fmt ./...

docker-build: ## Build the dev image from ./Dockerfile
	docker build -t $(IMAGE) .

docker-run: ## Run the image on PORT (default 8080)
	docker run --rm --name $(CONTAINER) -p $(PORT):8080 $(DOCKER_RUN_ARGS) $(IMAGE)

docker-stop: ## Stop the running dev container
	docker rm -f $(CONTAINER)

clean: ## Remove the local binary and dev image
	rm -rf bin
	-docker image rm -f $(IMAGE)
