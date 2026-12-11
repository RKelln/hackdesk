.PHONY: build test test-js vet fmt fmt-check ci clean

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=$(VERSION)" -o hackdesk ./cmd/hackdesk

test:
	go test ./...

test-js:
	@if command -v node >/dev/null; then node --test internal/board/engine_test.mjs; else echo "node not found: skipping the board engine tests"; fi

vet:
	go vet ./...

fmt:
	gofmt -w .

fmt-check:
	@out="$$(gofmt -l .)"; if [ -n "$$out" ]; then echo "needs gofmt:"; echo "$$out"; exit 1; fi

ci: fmt-check vet test test-js build

clean:
	rm -f hackdesk
