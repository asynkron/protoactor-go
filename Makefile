.PHONY: all test quality coverage worktree

all: build

proto:
	@./buildall.sh

build:
	@go build ./...

# Revive, testkit/actor/event/scheduler race tests, 386 supervision tests, full root-module tests, and short benchmark-module tests, with vet.
# Starts service prerequisites and bounded actor baseline smokes; legacy examples stay opt-in.
quality:
	@go run ./internal/quality

coverage:
	@go run ./internal/quality -coverage

# Faktorial runs setup from the main checkout for the assigned worktree.
FAKTORIAL_WORKTREE_PATH ?= .
worktree:
	@go -C "$(FAKTORIAL_WORKTREE_PATH)" mod download

# {{{ test

PACKAGES = $(shell go list ./... | grep -v "/examples/" | grep -v "/persistence" | grep -v "/scheduler")




test:
	@go test $(PACKAGES) -timeout=30s

test2:
	@go install gotest.tools/gotestsum@latest
	@gotestsum --format testname $(PACKAGES)

test-short:
	@go test $(PACKAGES) -timeout=30s -short

test-race:
	@go test $(PACKAGES) -timeout=30s -race

lint:
	@go run ./internal/quality -lint

vet:
	@go vet $(PACKAGES)

bench:
	@go test $(PACKAGES) -bench=.

# }}} test

# {{{ benchmark

packages_benchmark = $(shell go list ./... | grep -v "/log")

benchmark:
	go test -benchmem -run=^$ $(packages_benchmark) -bench ^Benchmark$(t).*$
# }}}

# {{{ docker-env
root_dir := $(abspath $(CURDIR)/)
docker-env:
	sudo docker run -it --rm \
		-v $(root_dir)/:/go/src/AsncronIT/protoactor-go \
		-w /go/src/AsncronIT/protoactor-go \
		-e GOPATH=/go \
		--entrypoint /bin/bash \
		cupen/protoc:3.9.1-1
# }}}
