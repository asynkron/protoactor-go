.PHONY: all test quality worktree

all: build

proto:
	@./buildall.sh

build:
	@go build ./...

# Short tests with vet in the root module and three benchmark example modules.
# This does not run interactive examples, revive, race or full service suites.
quality:
	@go run ./internal/quality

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
	@go install github.com/mgechev/revive@latest
	@revive -formatter friendly $(PACKAGES)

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
