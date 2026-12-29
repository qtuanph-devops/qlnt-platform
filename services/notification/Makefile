GO ?= go
DATABASE_URL ?=
TEST_DATABASE_URL ?=
MIGRATE_VERSION ?= v4.18.3

.PHONY: build test test-integration run migrate-up migrate-down lint tidy

build:
	$(GO) build ./...

test:
	$(GO) test ./...

test-integration:
	$(if $(TEST_DATABASE_URL),,$(error TEST_DATABASE_URL is required))
	TEST_DATABASE_URL=$(TEST_DATABASE_URL) $(GO) test ./... -count=1

run:
	$(GO) run ./cmd/api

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
