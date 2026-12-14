.PHONY: build vet test lint run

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
