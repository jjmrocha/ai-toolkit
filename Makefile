.PHONY: help test lint deps tidy
.DEFAULT_GOAL := help

help:
	@echo "Usage: make <target>"
	@echo ""
	@echo "Targets:"
	@echo "  test         Run all tests"
	@echo "  lint         Run golangci-lint"
	@echo "  deps         Update dependencies"
	@echo "  tidy         Tidy go.mod"

test:
	go test -race ./...

lint:
	golangci-lint run

deps:
	go get -u ./...

tidy:
	go mod tidy
