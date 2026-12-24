package benchmark

import (
	"runtime/debug"
	"testing"
)

func sourceMetadata() *debug.BuildInfo {
	return &debug.BuildInfo{
		Settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "0123456789abcdef0123456789abcdef01234567"}, {Key: "vcs.modified", Value: "false"}},
		Deps:     []*debug.Module{{Path: "github.com/asynkron/protoactor-go", Version: "v0.0.0-20240406090656-8c90bda12e81", Replace: &debug.Module{Path: "../..", Version: "(devel)"}}},
	}
}

func TestBuildSourceAcceptsGoLocalReplacementMetadata(t *testing.T) {
	// cmd/go encodes a local module's empty version as "(devel)" in the
	// executable's debug.BuildInfo, including on replacement modules.
	for _, version := range []string{"(devel)", ""} {
		info := sourceMetadata()
		info.Deps[0].Replace.Version = version
		revision, replacement, err := buildSource(info)
		if err != nil || revision != "0123456789abcdef0123456789abcdef01234567" || replacement != "../.." {
			t.Fatalf("local replacement %q rejected: %q, %q, %v", version, revision, replacement, err)
		}
	}
}

func TestBuildSourceRejectsUntrustworthyMetadata(t *testing.T) {
	for name, change := range map[string]func(*debug.BuildInfo){
		"unstamped":             func(info *debug.BuildInfo) { info.Settings = nil },
		"dirty":                 func(info *debug.BuildInfo) { info.Settings[1].Value = "true" },
		"unknown cleanliness":   func(info *debug.BuildInfo) { info.Settings = info.Settings[:1] },
		"downloaded library":    func(info *debug.BuildInfo) { info.Deps[0].Replace = nil },
		"versioned replacement": func(info *debug.BuildInfo) { info.Deps[0].Replace.Version = "v1.2.3" },
		"empty replacement":     func(info *debug.BuildInfo) { info.Deps[0].Replace.Path = "" },
		"different dependency":  func(info *debug.BuildInfo) { info.Deps[0].Path = "example.com/other" },
		"race": func(info *debug.BuildInfo) {
			info.Settings = append(info.Settings, debug.BuildSetting{Key: "-race", Value: "true"})
		},
		"coverage": func(info *debug.BuildInfo) {
			info.Settings = append(info.Settings, debug.BuildSetting{Key: "-cover", Value: "true"})
		},
	} {
		t.Run(name, func(t *testing.T) {
			info := sourceMetadata()
			change(info)
			if _, _, err := buildSource(info); err == nil {
				t.Fatal("untrustworthy source metadata accepted")
			}
		})
	}
}
