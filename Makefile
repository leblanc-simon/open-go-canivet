.PHONY: build run test test-race test-verbose test-cover fmt fmt-check vet tidy clean ci sample release

BINARY  := bin/canivet
PKG     := ./cmd/server
DB_PATH := ./canicross.db
ADDR    := :8080
BASEURL := http://localhost:8080

VERSION   := $(shell git describe --tags --abbrev=0 2>/dev/null || echo "develop")
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64

build:
	@mkdir -p bin
	go build -o $(BINARY) $(PKG)

# Binaires statiques publiés par .github/workflows/release.yml.
release:
	@mkdir -p build
	@set -e; for platform in $(PLATFORMS); do \
		os=$${platform%/*}; arch=$${platform#*/}; ext=; \
		if [ "$$os" = windows ]; then ext=.exe; fi; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags="-s -w" \
			-o build/open-go-canivet-$(VERSION)-$$os-$$arch$$ext $(PKG); \
	done
	@echo "Release $(VERSION) done"

run:
	go run $(PKG) -addr=$(ADDR) -db=$(DB_PATH) -base-url=$(BASEURL)

test:
	go test ./...

test-race:
	go test -race ./...

test-verbose:
	go test -v ./...

test-cover:
	@mkdir -p bin
	go test -coverprofile=bin/coverage.out ./...
	go tool cover -func=bin/coverage.out | tail -1

fmt:
	gofmt -w .

fmt-check:
	@diff=$$(gofmt -l .); \
	if [ -n "$$diff" ]; then \
		echo "gofmt violations:"; echo "$$diff"; exit 1; \
	fi

vet:
	go vet ./...

tidy:
	go mod tidy

sample:
	go run ./cmd/gen-sample testdata/canivet-sample.xlsx

# Pipeline CI : ordre = ce qui échoue le plus vite d'abord.
ci: fmt-check vet test-race

clean:
	rm -rf bin $(DB_PATH)
