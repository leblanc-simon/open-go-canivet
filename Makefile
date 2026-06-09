.PHONY: build run test test-race test-verbose test-cover fmt fmt-check vet tidy clean ci sample

BINARY  := bin/canivet
PKG     := ./cmd/server
DB_PATH := ./canicross.db
ADDR    := :8080
BASEURL := http://localhost:8080

build:
	@mkdir -p bin
	go build -o $(BINARY) $(PKG)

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
