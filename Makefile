# psts — build and check entry points. Everything is Go.

GO ?= go
GOFUMPT := go run mvdan.cc/gofumpt@v0.11.0
# staticcheck 0.8 reads go1.27 export data; build it with the module's toolchain.
STATICCHECK := GOTOOLCHAIN=$(shell $(GO) env GOVERSION) go run honnef.co/go/tools/cmd/staticcheck@v0.8.2

BUILD_DIR := .build
BIN := $(BUILD_DIR)/psts

# VERSION is the most recent tag, e.g. v1.0.0; past the tag
# v1.0.0-3-gabc1234 (three commits on, at abc1234), with -dirty for
# uncommitted changes. It is go_away_boilerplate's BuildVersion: what
# 'psts version' reports when the Go toolchain recorded no version itself
# (a tree without .git).
VERSION ?= $(shell git describe --tags --dirty 2>/dev/null)
LDFLAGS := -s -w -X github.com/baalimago/go_away_boilerplate/pkg/cmd/version.BuildVersion=$(VERSION)

.PHONY: all build test lint fmt qa clean site deploy

all: qa

# build — always runs: go build does its own change detection, embedded
# files included.
build:
	$(GO) build -trimpath -ldflags '$(LDFLAGS)' -o $(BIN) .

# site — the leaderboard page in site/, from the archive in leaderboard/.
# SITEFLAGS: extra flags, e.g. -fetch for the deployed page.
site: build
	$(BIN) site $(SITEFLAGS)

# deploy — build psts and the page, then publish the page to Wasmer Edge
# (wasmer.toml, app.yaml). Needs 'wasmer login'.
deploy: site
	wasmer deploy --non-interactive --publish-package --bump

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
