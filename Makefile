# Holdtemp developer tasks. `make help` lists them.

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMMIT  ?= $(shell git rev-parse HEAD 2>/dev/null)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
BUILD   ?= 0
PKG     := github.com/lobojoel2003/holdtemp/internal/version
LDFLAGS := -s -w -X $(PKG).Version=$(VERSION) -X $(PKG).Commit=$(COMMIT) -X $(PKG).Date=$(DATE) -X $(PKG).Build=$(BUILD)

.PHONY: help build test test-postgres lint web-check demo run snapshot docker clean

help: ## Show this help
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-14s %s\n", $$1, $$2}'

build: ## Build ./holdtemp for this machine
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o holdtemp ./cmd/holdtemp

test: ## Run all Go tests with the race detector
	go test -race -count=1 ./...

test-postgres: ## Run the store tests against PostgreSQL ($$HOLDTEMP_TEST_POSTGRES)
	go test -count=1 ./internal/store/...

lint: ## gofmt, go vet, staticcheck
	@test -z "$$(gofmt -l .)" || (gofmt -l . && false)
	go vet ./...
	go run honnef.co/go/tools/cmd/staticcheck@latest ./...

web-check: ## Check the web app's JavaScript and translations
	@for f in web/static/js/*.js; do node --input-type=module --check < $$f || exit 1; done
	node --check web/static/sw.js
	node scripts/check-web.mjs

demo: build ## Run the demo kitchen on :8080
	./holdtemp demo

run: build ## Run the hub with ./holdtemp.yaml
	./holdtemp serve

snapshot: ## Build release artifacts locally into dist/ (needs goreleaser)
	goreleaser release --snapshot --clean

docker: ## Build the container image
	docker build --build-arg VERSION=$(VERSION) --build-arg COMMIT=$(COMMIT) --build-arg DATE=$(DATE) -t holdtemp:$(VERSION) .

clean: ## Remove build output
	go clean
	$(RM) holdtemp coverage.out
	$(RM) -r dist
