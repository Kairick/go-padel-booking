.PHONY: build vet test lint run up down

build:
	go build -o bin/api ./cmd/api

vet:
	go vet ./...

test:
	go test -race ./...

lint:
	golangci-lint run

run:
	go run ./cmd/api

up:
	docker compose up --build -d

down:
	docker compose down
