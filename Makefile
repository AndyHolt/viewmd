.DEFAULT_GOAL := help

PREK ?= prek
GO ?= go

.PHONY: help setup fmt check test build
help:
	@printf '%s\n' \
		'make setup  Validate the hook config and install the Git hook' \
		'make fmt    Format JSON and fix whitespace in tracked files' \
		'make check  Check tracked files and scan commit history for secrets' \
		'make test   Run the Go tests' \
		'make build  Build bin/viewmd'

setup:
	$(PREK) validate-config .pre-commit-config.yaml
	$(PREK) install

fmt:
	$(PREK) run --stage manual --all-files --show-diff-on-failure pretty-format-json trailing-whitespace end-of-file-fixer

# Do not print autofix diffs in CI logs; they can contain secrets.
check:
	$(PREK) validate-config .pre-commit-config.yaml
	$(PREK) run --stage manual --all-files

test:
	$(GO) test ./...

build:
	mkdir -p bin
	$(GO) build -o bin/ .
