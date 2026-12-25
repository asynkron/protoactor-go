# Grain code generation

See [the Go/.NET behavior inventory](COMPATIBILITY.md) for compatibility limits,
factory ownership and the actor-owned reentrancy contract.

Regenerate maintained fixtures and example grain artifacts from the repository
root with `go run ./internal/grainregen`. Canonical quality runs the command with
`-check` in isolation, then compiles and tests the root-module fixtures. The command
downloads pinned protoc; no global installation is needed.

## Using protoc for your own service

- Go plugins for the protocol compiler:

1. Install the protocol compiler plugins for Go using the following commands:
    ```
    go install github.com/asynkron/protoactor-go/protobuf/protoc-gen-go-grain@latest
    ```

2. Update your PATH so that the protoc compiler can find the plugins:
    ```
    export PATH="$PATH:$(go env GOPATH)/bin"
    ```
    
3. Compile `.proto` file
   ```
   protoc --go_out=. --go_opt=paths=source_relative \
            --go-grain_out=. --go-grain_opt=paths=source_relative hello.proto
   ```

- If you are using `protoc`, you need to ensure the required dependencies are available to the compiler at compile time. These can be found by manually cloning and copying the relevant files from here and providing them to protoc when running. The files you will need are:
    ```
    protobuf/protoc-gen-go-grain/options/options.proto
    ```
