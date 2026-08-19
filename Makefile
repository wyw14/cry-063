GOFLAGS ?=
GOCACHE ?= $(CURDIR)/.gocache

test:
	GOCACHE=$(GOCACHE) go test ./...

race:
	GOCACHE=$(GOCACHE) go test -race ./...

vet:
	GOCACHE=$(GOCACHE) go vet ./...

run:
	go run ./cmd/server
