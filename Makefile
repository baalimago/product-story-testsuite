# Run the hidden suite against the reference implementation.
#   make check VERSION=1.1.1
#   make check-all
VERSION ?= 1.1.1
PORT    ?= 18080
V1      := 1.0.0 1.1.0 1.1.1

.PHONY: build check check-all specs lint vet

build:
	go build -o bin/psts ./cmd/psts
	go build -o bin/kennel ./reference/kennel

check: build
	@PORT=$(PORT) KENNEL_VERSION=$(VERSION) bin/kennel >/dev/null 2>&1 & pid=$$!; \
	bin/psts test -version $(VERSION) -base-url http://localhost:$(PORT); rc=$$?; \
	kill $$pid; exit $$rc

check-all:
	@for v in $(V1); do $(MAKE) --no-print-directory check VERSION=$$v || exit 1; done

specs:
	python3 tools/build_specs.py

lint:
	npx @redocly/cli@1 lint specs/*/openapi.yaml

vet:
	gofmt -l . && go vet ./...
