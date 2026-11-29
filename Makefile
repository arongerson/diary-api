
-include .env

export

DATABASE_URL = mysql://$(DB_USER):$(DB_PASSWORD)@tcp($(DB_HOST):$(DB_PORT))/$(DB_NAME)

.PHONY: run build test test-race coverage fmt vet \
        db-up db-stop db-status db-logs \
        migrate-up migrate-down migrate-version \
        generate check

run:
	go run ./cmd/api

build:
	mkdir -p bin
	go build -o bin/diary-api ./cmd/api

test:
	go test -v ./...

test-race:
	go test -race ./...

coverage:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

fmt:
	go fmt ./...

vet:
	go vet ./...

db-up:
	docker compose up -d

db-stop:
	docker compose stop mysql

db-status:
	docker compose ps

db-logs:
	docker compose logs -f mysql

migrate-up:
	migrate -path migrations -database "$(DATABASE_URL)" up

migrate-down:
	migrate -path migrations -database "$(DATABASE_URL)" down 1

migrate-version:
	migrate -path migrations -database "$(DATABASE_URL)" version

generate:
	sqlc generate

check: fmt vet vet-integration test

.PHONY: test-integration test-integration-race test-all

test-integration:
	go test -tags=integration -count=1 -v -timeout=10m ./tests/integration/...

test-integration-race:
	go test -race -tags=integration -count=1 -v -timeout=10m ./tests/integration/...

test-all: test test-integration

.PHONY: vet-integration

vet-integration:
	go vet -tags=integration ./...
