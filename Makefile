# psts — build and check entry points. Everything is Go.

GO ?= go
GOFUMPT := go run mvdan.cc/gofumpt@v0.11.0
# staticcheck 0.8 reads go1.27 export data; build it with the module's toolchain.
STATICCHECK := GOTOOLCHAIN=$(shell $(GO) env GOVERSION) go run honnef.co/go/tools/cmd/staticcheck@v0.8.2

BUILD_DIR := .build
BIN := $(BUILD_DIR)/psts

# VERSION is the release version reported by 'psts version'. Release
# pipelines override it; development builds keep the -dev suffix.
VERSION ?= 0.1.0-dev
LDFLAGS := -s -w -X github.com/baalimago/product-story-testsuite/internal/app.Version=$(VERSION)

GO_SOURCES := go.mod go.sum $(shell find . -path ./$(BUILD_DIR) -prune -o -name '*.go' -print)

.PHONY: all build test lint fmt qa clean

all: qa

build: $(BIN)

$(BIN): $(GO_SOURCES)
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $@ .

# test — the Go tests of the suite itself, including the spec lint
# (internal/speclint).
test:
	$(GO) test -race -count=1 -timeout=60s ./...

lint:
	@echo "== gofumpt =="
	@files="$$($(GOFUMPT) -l .)"; test -z "$$files" || { echo "gofumpt: unformatted files:"; echo "$$files"; exit 1; }
	@echo "== go vet =="
	$(GO) vet ./...
	@echo "== staticcheck =="
	$(STATICCHECK) ./...

fmt:
	$(GOFUMPT) -w -l .

# qa — everything a change must pass.
qa: lint test

clean:
	rm -rf .build
