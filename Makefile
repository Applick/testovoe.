.PHONY: run migrate test test-integration up down cover

run:
	go run ./cmd/server

migrate:
	go run ./cmd/migrate

test:
	go test ./...

test-integration:
	go test -tags=integration ./...

cover:
	go test ./... -coverprofile=coverage.out
	go tool cover -func=coverage.out

up:
	docker compose up -d --build

down:
	docker compose down -v

