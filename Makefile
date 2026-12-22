BINARY  := technes-bench
MODULE  := github.com/nodelogicau/technes-bench
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X $(MODULE)/internal/impl.Version=$(VERSION)
DIST    := dist

# The reference builds, which scenarios/manifest.yaml pins too: technes-cli
# with find-reasons-before-drafting, until a release after v0.5.0 carries it,
# and particulars-cli.
TECHNES     := 50780fe40cd3bb30bccd3edfdb9560b4f4a39491
PARTICULARS := v0.26.0

REF := $(DIST)/ref/technes serve --mcp --workspace {workspace} --claims {claims}

export CGO_ENABLED := 0

.PHONY: all build test lint fmt vet tidy clean refs check-scenarios

all: build

build:
	go build -trimpath -ldflags '$(LDFLAGS)' -o $(DIST)/$(BINARY) ./cmd/$(BINARY)

# Installs the pinned reference CLIs in dist/ref.
refs:
	GOBIN=$(abspath $(DIST)/ref) go install github.com/nodelogicau/technes-cli/cmd/technes@$(TECHNES)
	GOBIN=$(abspath $(DIST)/ref) go install github.com/nodelogicau/particulars-cli/cmd/particulars@$(PARTICULARS)

# Unit tests only: no test calls a model. Tests that need the reference CLIs
# run when `make refs` has built them and are skipped otherwise.
test:
	go test ./... -count=1

fmt:
	gofmt -l -w .

vet:
	go vet ./...

lint: vet
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run ./...; else echo "golangci-lint not installed; ran go vet only"; fi

tidy:
	go mod tidy

# Checks every seed with the pinned reference CLIs and starts both arms once,
# calling no model.
check-scenarios: build
	$(DIST)/$(BINARY) run --dry-run --impl ref='$(REF)' --impl prose

clean:
	rm -rf $(DIST)
