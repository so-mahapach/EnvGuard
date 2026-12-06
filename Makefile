VERSION ?= dev

.PHONY: build test lint install
build:
	go build -ldflags "-X main.version=$(VERSION)" -o envguard ./cmd/envguard
test:
	go vet ./... && go test -race -cover ./...
lint:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)
install:
	go install ./cmd/envguard
