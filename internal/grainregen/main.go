// Command grainregen regenerates the maintained grain fixtures and examples.
// Run from the repository root; -check writes only to an owned temporary directory.
package main

import (
	"archive/zip"
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const protocVersion = "29.3"

var sources = []struct{ dir, file string }{
	{"protobuf/protoc-gen-go-grain", "test/hello/hello.proto"},
	{"protobuf/protoc-gen-go-grain", "test/reenter/hello.proto"},
	{"protobuf/protoc-gen-go-grain", "test/multi-services/services.proto"},
	{"protobuf/protoc-gen-go-grain", "test/error/error.proto"},
	{"protobuf/protoc-gen-go-grain/test/dotnet", "foo.proto"},
	{"examples/cluster-broadcast/shared", "protos.proto"},
	{"examples/cluster-error-response", "protos.proto"},
	{"examples/cluster-grain/shared", "protos.proto"},
	{"examples/cluster-metrics/shared", "protos.proto"},
	{"examples/cluster-pubsub", "protos.proto"},
	{"examples/cluster-reentrancy", "hello.proto"},
	{"examples/cluster-restartgracefully/shared", "protos.proto"},
}

func main() {
	check := flag.Bool("check", false, "fail if committed grain artifacts differ from regeneration")
	flag.Parse()
	if err := regenerate(*check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func regenerate(check bool) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	temporary, err := os.MkdirTemp("", "protoactor-grainregen-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temporary)
	compiler, err := downloadProtoc(temporary)
	if err != nil {
		return err
	}
	plugin := filepath.Join(temporary, "protoc-gen-go-grain")
	if runtime.GOOS == "windows" {
		plugin += ".exe"
	}
	// This builds the generation tool, not a consumer or an acceptance test.
	if err := run(root, "go", "build", "-mod=readonly", "-o", plugin, "./protobuf/protoc-gen-go-grain"); err != nil {
		return err
	}
	goPlugin := filepath.Join(temporary, "protoc-gen-go")
	if runtime.GOOS == "windows" {
		goPlugin += ".exe"
	}
	if err := run(root, "go", "build", "-mod=readonly", "-o", goPlugin, "google.golang.org/protobuf/cmd/protoc-gen-go"); err != nil {
		return err
	}
	for i, source := range sources {
		output := filepath.Join(temporary, fmt.Sprintf("output-%d", i))
		if err := os.Mkdir(output, 0o700); err != nil {
			return err
		}
		args := []string{
			"-I.", "-I" + root, "-I" + filepath.Join(temporary, "include"),
			"--plugin=protoc-gen-go-grain=" + plugin, "--go-grain_out=" + output,
			"--go-grain_opt=paths=source_relative",
		}
		names := []string{strings.TrimSuffix(source.file, ".proto") + "_grain.pb.go"}
		// The shared .NET fixture is also a maintained protobuf-message input.
		if source.file == "foo.proto" {
			args = append(args, "--plugin=protoc-gen-go="+goPlugin,
				"--go_out="+output, "--go_opt=paths=source_relative", "bar.proto")
			names = append(names, "foo.pb.go", "bar.pb.go")
		}
		if err := run(filepath.Join(root, source.dir), compiler, append(args, source.file)...); err != nil {
			return err
		}
		for _, name := range names {
			generated, err := os.ReadFile(filepath.Join(output, name))
			if err != nil {
				return err
			}
			destination := filepath.Join(root, source.dir, name)
			if check {
				committed, err := os.ReadFile(destination)
				if err != nil {
					return err
				}
				// Git may materialize CRLF on Windows. The source contract is unchanged.
				if !bytes.Equal(bytes.ReplaceAll(committed, []byte("\r\n"), []byte("\n")), generated) {
					return fmt.Errorf("stale grain artifact %s: run go run ./internal/grainregen", destination)
				}
			} else if err := os.WriteFile(destination, generated, 0o644); err != nil {
				return err
			}
			fmt.Printf("Grain regeneration: %s\n", filepath.Join(source.dir, name))
		}
	}
	return nil
}

func run(dir, executable string, args ...string) error {
	command := exec.Command(executable, args...)
	command.Dir = dir
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("grain generation %s: %w", executable, err)
	}
	return nil
}

func downloadProtoc(dir string) (string, error) {
	platform := ""
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64", "windows/arm64":
		platform = "win64"
	case "linux/amd64":
		platform = "linux-x86_64"
	case "linux/arm64":
		platform = "linux-aarch_64"
	case "darwin/amd64", "darwin/arm64":
		platform = "osx-universal_binary"
	default:
		return "", fmt.Errorf("protoc %s unsupported on %s/%s", protocVersion, runtime.GOOS, runtime.GOARCH)
	}
	url := fmt.Sprintf("https://github.com/protocolbuffers/protobuf/releases/download/v%s/protoc-%s-%s.zip", protocVersion, protocVersion, platform)
	client := &http.Client{Timeout: 2 * time.Minute}
	response, err := client.Get(url)
	if err != nil {
		return "", fmt.Errorf("download protoc: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download protoc: HTTP %d", response.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 32<<20))
	if err != nil {
		return "", err
	}
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", err
	}
	compilerName := "bin/protoc"
	if runtime.GOOS == "windows" {
		compilerName += ".exe"
	}
	for _, file := range archive.File {
		// Extract only the compiler and well-known proto inputs, with containment.
		if file.FileInfo().IsDir() || file.Name != compilerName && !strings.HasPrefix(file.Name, "include/google/protobuf/") {
			continue
		}
		name := filepath.Join(dir, filepath.FromSlash(file.Name))
		relative, err := filepath.Rel(dir, name)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
			return "", fmt.Errorf("invalid protoc archive path %q", file.Name)
		}
		if err := extract(file, name); err != nil {
			return "", err
		}
	}
	compiler := filepath.Join(dir, filepath.FromSlash(compilerName))
	if _, err := os.Stat(compiler); err != nil {
		return "", err
	}
	return compiler, nil
}

func extract(file *zip.File, name string) error {
	input, err := file.Open()
	if err != nil {
		return err
	}
	defer input.Close()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		return err
	}
	output, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, io.LimitReader(input, 32<<20))
	closeErr := output.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}
