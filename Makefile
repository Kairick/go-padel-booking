.PHONY: build vet test lint run up down

# make run uses the local database from compose.yaml (local-only password).
# Override from the environment: env DATABASE_URL=... make run
# The shell applies the default, not make: make prints a recipe before running
# it, so an expanded URL would show its password, and make would eat any "$".
LOCAL_DATABASE_URL = postgres://padel:padel@localhost:5432/padel?sslmode=disable

build:
	go build -o bin/api ./cmd/api

vet:
	go vet ./...

test:
	go test -race ./...

lint:
	golangci-lint run

run:
	DATABASE_URL="$${DATABASE_URL:-$(LOCAL_DATABASE_URL)}" go run ./cmd/api

up:
	docker compose up --build -d

down:
	docker compose down
