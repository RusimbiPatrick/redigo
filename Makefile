BINARY=redigo
VERSION=0.1.0
GO_VERSION=$(shell go version | cut -d' ' -f3)

.PHONY: build run test clean release lint bench tidy docker docker-up docker-down help

help:  ## Show this help message
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

build:  ## Build the redigo binary
	go build -o ${BINARY} ./cmd/redigo-server

run: build  ## Build and run the server
	./${BINARY}

test:  ## Run all tests
	go test -v ./...

test-race:  ## Run tests with race detector
	go test -race -count=1 ./...

bench:  ## Run benchmarks
	go test -bench=. -benchmem ./internal/storage/

lint:  ## Run golangci-lint
	golangci-lint run ./...

fmt:  ## Format Go source files
	gofmt -w .

vet:  ## Run go vet
	go vet ./...

tidy:  ## Tidy Go modules
	go mod tidy

docker:  ## Build Docker image
	docker build -t redigo:${VERSION} .

docker-up:  ## Start with docker-compose
	docker-compose up -d

docker-down:  ## Stop docker-compose
	docker-compose down

ci: fmt vet lint test-race  ## Run full CI pipeline locally

release:  ## Cross-platform release builds
	GOOS=linux   GOARCH=amd64 go build -o ${BINARY}-linux-amd64
	GOOS=darwin  GOARCH=amd64 go build -o ${BINARY}-darwin-amd64
	GOOS=windows GOARCH=amd64 go build -o ${BINARY}-windows-amd64.exe

clean:  ## Remove build artifacts
	go clean
	rm -f ${BINARY} ${BINARY}-*
