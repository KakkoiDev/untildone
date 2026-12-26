.PHONY: all build lint test e2e speed demo

all: lint test

build:
	go build -o bin/untildone-tui ./cmd/untildone-tui

lint:
	go vet ./...
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "run: gofmt -w ."; exit 1; }

# everything, with the race detector; the end-to-end tests start the real screen, the real untildone and a fake model
test:
	go test -race -timeout 20m ./...

e2e:
	go test -race -timeout 20m -v ./e2e

# real numbers: first screen, keys, CPU, memory, size
speed:
	go test -run Speed -count=1 -v ./e2e | grep -E 'NUMBER|FAIL|^ok'

# a fake model server to try the screen by hand; it prints its address for UNTILDONE_URL
demo:
	go run ./e2e/fakemodel/cmd
