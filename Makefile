.PHONY: build vet test lint run up down

# Local database from compose.yaml (local-only password). Override:
# env DATABASE_URL=... make run
DATABASE_URL ?= postgres://padel:padel@localhost:5432/padel?sslmode=disable

build:
	go build -o bin/api ./cmd/api

vet:
	go vet ./...

test:
	go test -race ./...

lint:
	golangci-lint run

run:
	DATABASE_URL='$(DATABASE_URL)' go run ./cmd/api

up:
	docker compose up --build -d

down:
	docker compose down
