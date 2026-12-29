# .PHONY declares targets that don't represent actual files
# This prevents conflicts if files with these names exist and ensures targets always run
.PHONY: all build test test-race test-coverage bench vuln lint fmt clean install deps run docker test-docker docker-run
# Build variables
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo "none")
BUILD_DATE ?= $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
LDFLAGS := -ldflags "-X github.com/danmartuszewski/hop/internal/cmd.Version=$(VERSION) \
	-X github.com/danmartuszewski/hop/internal/cmd.Commit=$(COMMIT) \
	-X github.com/danmartuszewski/hop/internal/cmd.BuildDate=$(BUILD_DATE)"

# Default target
all: build

# Build the binary
build:
	go build $(LDFLAGS) -o bin/hop ./cmd/hop

# Run tests
test:
	go test -v ./...

# Run concurrency checks, matching CI
test-race:
	go test -race ./...

# Measure one package at a time to avoid contention between benchmarks.
bench:
	go test -run '^$$' -bench . -benchmem -p 1 ./...

# Scan reachable vulnerabilities using the tool version pinned in go.mod
vuln:
	go tool govulncheck ./...

# Run tests with coverage
test-coverage:
	go test -v -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html

# Run linter
lint:
	golangci-lint run ./...

# Format code
fmt:
	go fmt ./...

# Clean build artifacts
clean:
	rm -rf bin/
	rm -f coverage.out coverage.html

# Install to $GOPATH/bin
install:
	go install $(LDFLAGS) ./cmd/hop

# Download dependencies
deps:
	go mod download
	go mod tidy

# Run the application
run:
	go run ./cmd/hop $(ARGS)

# Build Docker image
docker:
	docker build -t hop .

# Run tests in Docker (isolated environment)
test-docker:
	docker build --target tester -t hop-test-runner .

# Run interactive container for testing
docker-run:
	docker run -it --rm hop
