package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/asynkron/protoactor-go/examples/benchmark"
	"github.com/google/pprof/profile"
)

type invalidProfileEvidence struct {
	Case         string `json:"case"`
	Status       string `json:"status"`
	CostsOmitted bool   `json:"costs_omitted"`
}

// Exercise the real analysis boundary with damaged copies of each actual CPU
// and memory capture. Only case names/statuses survive; fixture bytes and the
// original profile remain in runProfiles' joined private cleanup directory.
func validateInvalidProfiles(private, artifact string, manifest benchmark.Manifest) ([]invalidProfileEvidence, error) {
	data, err := os.ReadFile(artifact)
	if err != nil {
		return nil, errors.New("invalid-capture source unavailable")
	}
	parsed, err := profile.ParseData(data)
	if err != nil || len(parsed.Sample) == 0 {
		return nil, errors.New("invalid-capture source malformed")
	}
	empty := parsed.Copy()
	empty.Sample = nil
	var emptyBytes bytes.Buffer
	if err := empty.Write(&emptyBytes); err != nil {
		return nil, errors.New("empty-capture fixture unavailable")
	}
	short := parsed.Copy()
	short.Sample = short.Sample[:1]
	for index := range short.Sample[0].Value {
		short.Sample[0].Value[index] = 1
	}
	if manifest.Profile.Kind == "cpu" {
		short.Sample[0].Value[1] = short.Period
	}
	var shortBytes bytes.Buffer
	if err := short.Write(&shortBytes); err != nil {
		return nil, errors.New("undersampled-capture fixture unavailable")
	}
	var evidence []invalidProfileEvidence
	for _, candidate := range []struct {
		name, status string
		data         []byte
	}{
		{"missing", "missing", nil},
		{"corrupt", "corrupt", []byte("not a protobuf profile")},
		{"truncated", "empty", []byte{}},
		{"empty_samples", "empty", emptyBytes.Bytes()},
		{"undersampled", "undersampled", shortBytes.Bytes()},
	} {
		path := filepath.Join(private, manifest.Config.Workload+"-"+manifest.Profile.Kind+"-"+candidate.name+".pprof")
		input := manifest
		summary := *manifest.Profile
		input.Profile = &summary
		if candidate.data != nil {
			if err := os.WriteFile(path, candidate.data, 0o600); err != nil {
				return nil, errors.New("invalid-capture fixture write failed")
			}
			// Preserve the original attestation for a truncated output. Other
			// variants need matching byte metadata to reach parser/adequacy checks.
			if len(candidate.data) > 0 {
				digest := sha256.Sum256(candidate.data)
				summary.ArtifactSHA256, summary.ArtifactBytes = hex.EncodeToString(digest[:]), int64(len(candidate.data))
			}
		}
		result := benchmark.SummarizeProfile(path, input)
		if result.Status != candidate.status || len(result.Metrics) != 0 {
			return nil, fmt.Errorf("%s %s invalid-capture case %s did not reject without costs", manifest.Config.Workload, summary.Kind, candidate.name)
		}
		evidence = append(evidence, invalidProfileEvidence{Case: candidate.name, Status: result.Status, CostsOmitted: true})
	}
	encoded, err := json.Marshal(evidence)
	if err != nil {
		return nil, errors.New("invalid-capture evidence encoding failed")
	}
	fmt.Printf("Profile invalid-capture evidence (%s/%s): %s\n", manifest.Config.Workload, manifest.Profile.Kind, encoded)
	return evidence, nil
}
