GO ?= go
DATABASE_URL ?=
MIGRATE_VERSION ?= v4.18.3

.PHONY: build test run fmt vet migrate-up migrate-down lint tidy

build:
	$(GO) build ./...

test:
	$(GO) test ./...

run:
	$(GO) run ./cmd/api

fmt:
	gofmt -w .

vet:
	$(GO) vet ./...

migrate-up:
	$(if $(DATABASE_URL),,$(error DATABASE_URL is required))
	$(GO) run -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@$(MIGRATE_VERSION) -path migrations -database "$(DATABASE_URL)" up

migrate-down:
	$(if $(DATABASE_URL),,$(error DATABASE_URL is required))
	$(GO) run -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@$(MIGRATE_VERSION) -path migrations -database "$(DATABASE_URL)" down 1

lint:
	golangci-lint run

tidy:
	$(GO) mod tidy
