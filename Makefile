.PHONY: test lint vet fmt fuzz tidy check cover help

GOLANGCI_LINT_VERSION ?= v2.16.0
GOLANGCI_LINT_CMD = go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
FUZZ_TARGET ?= FuzzNormalizeBaseURL

test:
	go test -count=1 -race -v ./...

cover:
	go test -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out | awk '/^total:/ { if ($$3+0 < 95) { print "coverage below 95%: " $$3; exit 1 } }'

lint:
	$(GOLANGCI_LINT_CMD) run --config .golangci.yml --timeout 5m ./...

vet:
	go vet ./...

fuzz:
	go test -run=^$$ -fuzz=$(FUZZ_TARGET) -fuzztime=30s .

fmt:
	$(GOLANGCI_LINT_CMD) fmt

tidy:
	go mod tidy

check: vet lint test cover

help:
	@echo 'Targets: test lint vet fmt fuzz tidy check cover help'
