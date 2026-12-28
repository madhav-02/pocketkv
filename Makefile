.PHONY: build run test fuzz

build:
	go build -o bin/pocketkv ./cmd/pocketkv

run: build
	./bin/pocketkv

test:
	go vet ./...
	go test -race ./...

fuzz:
	go test ./internal/resp -run '^$$' -fuzz FuzzReadCommand -fuzztime 15s -fuzzminimizetime 1x
