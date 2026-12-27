PROJECT_ROOT := $(abspath $(dir $(lastword $(MAKEFILE_LIST))))

VERSION := $(shell git describe --tags --exact-match 2>/dev/null || git rev-parse --abbrev-ref HEAD)
BUILD_TIME := $(shell date +"%Y-%m-%d %H:%M:%S")
GIT_COMMIT := $(shell git rev-parse --short HEAD)
GO_VERSION := $(shell go version | awk '{print $$3}')
FEATURES := $(or $(ENV_LUBRICANT_ENABLE_FEATURES),$(shell git rev-parse --abbrev-ref HEAD))
BUILD_HOST_PLATFORM := $(shell uname -s | tr '[:upper:]' '[:lower:]')/$(shell uname -m)
ifeq ($(shell uname -s),Linux)
PLATFORM_VERSION := $(shell grep -E '^(NAME|VERSION)=' /etc/os-release | tr -d '"' | awk -F= '{print $$2}' | paste -sd ' ' -)
else ifeq ($(shell uname -s),Windows)
PLATFORM_VERSION := $(shell systeminfo | findstr /B /C:"OS Name" /C:"OS Version" | awk -F: '{print $$2}' | paste -sd ' ' -)
else
PLATFORM_VERSION := unknown
endif

GOAMD64 ?= v1
PGO ?= auto

.PHONY: help docker-build build-apiserver openapi test test-coverage clean

help:
	@echo "Available targets:"
	@echo "  docker-build       Build Docker images"
	@echo "  build-apiserver    Build the apiserver binary"
	@echo "  openapi            Generate OpenAPI document"
	@echo "  test               Run unit tests"
	@echo "  test-coverage      Run tests with coverage"
	@echo "  clean              Clean build artifacts"
	@echo "  help               Show this help"
	@echo ""
	@echo "build-apiserver options:"
	@echo "  GOAMD64=v1        Target AMD64 instruction set level"
	@echo "  PGO=auto          Go CPU profile path, auto or off"

docker-build:
	docker build -f cmd/apiserver/Dockerfile -t gojxust-app:nightly .

build-apiserver:
	GOOS=linux GOARCH=amd64 GOAMD64="$(GOAMD64)" CGO_ENABLED=0 \
		go build -v -trimpath -pgo="$(PGO)" -ldflags="-w -s" -tags=sonic \
		-o ./bin/apiserver ./cmd/apiserver

openapi:
	go run ./scripts/generate_openapi

test:
	go test -v $(shell go list ./... | grep -v /integration)

test-coverage:
	go test -race -v -coverprofile=coverage.out -covermode=atomic $(shell go list ./... | grep -v /integration)

clean:
	rm -rf ./bin
	rm -rf ./out
	rm -f coverage.out
