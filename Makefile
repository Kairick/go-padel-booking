.PHONY: build test lint run

build:
	go build -o bin/api ./cmd/api

test:
	go test -race ./...

lint:
	golangci-lint run

run:
	go run ./cmd/api
