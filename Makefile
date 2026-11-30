# psts — build and check entry points. Everything is Go.

GO ?= go
GOFUMPT := go run mvdan.cc/gofumpt@v0.11.0
# staticcheck 0.8 reads go1.27 export data; build it with the module's toolchain.
STATICCHECK := GOTOOLCHAIN=$(shell $(GO) env GOVERSION) go run honnef.co/go/tools/cmd/staticcheck@v0.8.2

BUILD_DIR := .build
BIN := $(BUILD_DIR)/psts
REF := $(BUILD_DIR)/kennel

# VERSION is the release version reported by 'psts version'. Release
# pipelines override it; development builds keep the -dev suffix.
VERSION ?= 0.1.0-dev
LDFLAGS := -s -w -X github.com/baalimago/product-story-testsuite/internal/app.Version=$(VERSION)

# Spec versions the reference implementation covers so far.
REF_VERSIONS := 1.0.0 1.1.0 1.1.1
SPEC ?= 1.1.1
PORT ?= 18080

GO_SOURCES := go.mod go.sum $(shell find . -path ./$(BUILD_DIR) -prune -o -name '*.go' -print)

.PHONY: all build test lint fmt specs check check-all qa clean

all: qa

build: $(BIN) $(REF)

$(BIN): $(GO_SOURCES)
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $@ .

$(REF): $(GO_SOURCES)
	$(GO) build -trimpath -o $@ ./reference/kennel

# test — the Go unit tests of the suite itself.
test:
	$(GO) test -race -count=1 -timeout=60s ./...

# specs — validate every spec in specs/.
specs: $(BIN)
	$(BIN) specs lint

# check — the hidden suite against the reference at one spec version.
check: build
	@PORT=$(PORT) KENNEL_VERSION=$(SPEC) $(REF) >/dev/null 2>&1 & pid=$$!; \
	$(BIN) test -version $(SPEC) -base-url http://localhost:$(PORT); rc=$$?; \
	kill $$pid; exit $$rc

# check-all — every version the reference covers.
check-all: build
	@for v in $(REF_VERSIONS); do $(MAKE) --no-print-directory check SPEC=$$v || exit 1; done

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
qa: lint test specs check-all

clean:
	rm -rf .build
