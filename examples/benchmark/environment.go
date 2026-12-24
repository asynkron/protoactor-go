package benchmark

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"
)

// Environment identifies the measured local library and runtime without
// recording hostnames, usernames, checkout paths, or environment secrets.
type Environment struct {
	GitSHA      string `json:"git_sha"`
	GoVersion   string `json:"go_version"`
	OS          string `json:"os"`
	Arch        string `json:"architecture"`
	CPU         string `json:"cpu"`
	LogicalCPUs int    `json:"logical_cpus"`
	GOMAXPROCS  int    `json:"gomaxprocs"`
}

func git(ctx context.Context, directory string, args ...string) (string, error) {
	bounded, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(bounded, "git", append([]string{"-C", directory}, args...)...)
	output, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("checkout identity unavailable: %w", err)
	}
	return strings.TrimSpace(string(output)), nil
}

func checkCheckout(ctx context.Context, root, revision string) error {
	head, err := git(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	status, err := git(ctx, root, "status", "--porcelain", "--untracked-files=normal")
	if err != nil {
		return err
	}
	if head != revision || status != "" {
		return errors.New("baseline requires an unchanged clean checkout matching the executable's VCS revision")
	}
	return nil
}

// LocalEnvironment requires a VCS-stamped executable built from this clean
// checkout and an actual local module replacement resolving to its root.
// Run from the example module with go run -buildvcs=true . -preset smoke.
func LocalEnvironment(ctx context.Context) (Environment, string, error) {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return Environment{}, "", errors.New("Go build metadata unavailable")
	}
	revision, replacement, err := buildSource(info)
	if err != nil {
		return Environment{}, "", err
	}
	root, err := git(ctx, ".", "rev-parse", "--show-toplevel")
	if err != nil {
		return Environment{}, "", err
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		return Environment{}, "", err
	}
	replaceInfo, err := os.Stat(replacement)
	if err != nil || !os.SameFile(rootInfo, replaceInfo) {
		return Environment{}, "", errors.New("library replacement does not resolve to the current checkout root")
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return Environment{}, "", err
	}
	if err := checkCheckout(ctx, root, revision); err != nil {
		return Environment{}, "", err
	}
	return Environment{GitSHA: revision, GoVersion: runtime.Version(), OS: runtime.GOOS, Arch: runtime.GOARCH, CPU: cpuDescription(ctx), LogicalCPUs: runtime.NumCPU()}, root, nil
}

func buildSource(info *debug.BuildInfo) (revision, replacement string, err error) {
	var modified string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "-race", "-cover", "-asan", "-msan":
			if setting.Value == "true" {
				return "", "", errors.New("instrumented executable cannot report baseline mode")
			}
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value
		}
	}
	for _, dependency := range info.Deps {
		// Go's build metadata serializes versionless local modules as
		// "(devel)". The resolved filesystem identity is checked separately.
		if dependency.Path == "github.com/asynkron/protoactor-go" && dependency.Replace != nil &&
			(dependency.Replace.Version == "" || dependency.Replace.Version == "(devel)") {
			replacement = dependency.Replace.Path
		}
	}
	if revision == "" {
		return "", "", errors.New("executable VCS revision missing; run with -buildvcs=true from a normal Git clone (.git directory); linked worktrees may not be stamped by Go")
	}
	if modified != "false" {
		return "", "", errors.New("executable lacks clean VCS metadata; build from a clean checkout with -buildvcs=true")
	}
	if replacement == "" {
		return "", "", errors.New("executable lacks the versionless local library replacement")
	}
	return revision, replacement, nil
}

func cpuDescription(ctx context.Context) string {
	if runtime.GOOS == "windows" {
		if description := os.Getenv("PROCESSOR_IDENTIFIER"); description != "" {
			return description
		}
	}
	if runtime.GOOS == "linux" {
		if data, err := os.ReadFile("/proc/cpuinfo"); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				key, value, found := strings.Cut(line, ":")
				if found && (strings.TrimSpace(key) == "model name" || strings.TrimSpace(key) == "Hardware") {
					return strings.TrimSpace(value)
				}
			}
		}
	}
	if runtime.GOOS == "darwin" {
		bounded, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		if data, err := exec.CommandContext(bounded, "sysctl", "-n", "machdep.cpu.brand_string").Output(); err == nil {
			return strings.TrimSpace(string(data))
		}
	}
	return "model unavailable (logical CPU count recorded separately)"
}
