BINARY := mononym
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.Version=$(VERSION)

.PHONY: build test lint fmt demo clean install

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) ./cmd/mononym

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/mononym

test:
	go test ./...

lint:
	@test -z "$$(gofmt -l . | tee /dev/stderr)" || (echo "run gofmt -w ." && exit 1)
	go vet ./...

fmt:
	gofmt -w .

demo: build
	./mononym demo

clean:
	rm -rf $(BINARY) dist
