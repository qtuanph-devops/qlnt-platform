GO ?= go

.PHONY: build run test vet fmt lint tidy

build:
	$(GO) build ./...

run:
	$(GO) run ./cmd/api

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

lint:
	golangci-lint run

tidy:
	$(GO) mod tidy
