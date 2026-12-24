package benchmark

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"hash"
	"io"
	"runtime"
	"runtime/pprof"
)

const (
	collectorScope  = "collector start through warm-up, iteration setup, work, joined teardown and inter-iteration runner overhead; includes collector overhead"
	memoryScope     = "process-lifetime cumulative allocations, including startup, warm-up and collector overhead; live heap after all iterations and joined cleanup, forced GC; not measured-phase deltas or peak heap"
	memoryHeapPoint = "after all iterations and joined cleanup; forced GC; before artifact hashing and manifest encoding"
)

// ProfileOptions selects one private artifact. Use a fresh process for each
// capture and a matching uninstrumented baseline with the same workload inputs.
type ProfileOptions struct {
	CPUPath    string
	MemoryPath string
	BlockPath  string
}

// ProfileArtifact links finalized bytes to an attested workload run without
// exposing filenames, mappings, labels or local paths. Captured means finalized,
// not analyzed: sample validity and adequacy require independent analysis.
type ProfileArtifact struct {
	SchemaVersion  string          `json:"schema_version"`
	RunID          string          `json:"run_id"`
	Revision       string          `json:"git_sha"`
	Kind           string          `json:"kind"`
	Status         string          `json:"status"`
	ArtifactSHA256 string          `json:"artifact_sha256,omitempty"`
	ArtifactBytes  int64           `json:"artifact_bytes,omitempty"`
	Scope          string          `json:"scope"`
	Sampling       ProfileSampling `json:"sampling"`
}

// ProfileSampling records collector settings without changing the process's
// memory sampling rate. HeapPoint describes the explicit GC and sampling point.
type ProfileSampling struct {
	CPUHz           int    `json:"cpu_hz,omitempty"`
	MemoryRateBytes int    `json:"memory_rate_bytes,omitempty"`
	BlockRateNS     int    `json:"block_rate_ns,omitempty"`
	HeapPoint       string `json:"heap_point,omitempty"`
}

type profileCapture struct {
	output   io.WriteCloser
	writer   *captureWriter
	kind     string
	sampling ProfileSampling
}

// StopCPUProfile has no error return. Retain write failures and hash only bytes
// accepted by the output, reading these fields after Stop joins its writer.
type captureWriter struct {
	destination io.Writer
	digest      hash.Hash
	bytes       int64
	err         error
}

func (w *captureWriter) Write(data []byte) (int, error) {
	n, err := w.destination.Write(data)
	if n != len(data) && err == nil {
		err = io.ErrShortWrite
	}
	_, _ = w.digest.Write(data[:n])
	w.bytes += int64(n)
	w.err = errors.Join(w.err, err)
	return n, err
}

func prepareCapture(root string, options ProfileOptions) (*profileCapture, error) {
	var path, kind string
	for _, candidate := range []struct{ path, kind string }{{options.CPUPath, "cpu"}, {options.MemoryPath, "memory"}, {options.BlockPath, "block"}} {
		if candidate.path == "" {
			continue
		}
		if path != "" {
			return nil, errors.New("use a separate process for each profile mode")
		}
		path, kind = candidate.path, candidate.kind
	}
	if path == "" {
		return nil, nil
	}
	if kind == "memory" && runtime.MemProfileRate <= 0 {
		return nil, errors.New("memory profiling is disabled")
	}
	file, err := newPrivateOutput(root, path)
	if err != nil {
		return nil, err
	}
	return &profileCapture{output: file, kind: kind, writer: &captureWriter{destination: file, digest: sha256.New()}}, nil
}

func (c *profileCapture) start() error {
	switch c.kind {
	case "cpu":
		if err := pprof.StartCPUProfile(c.writer); err != nil {
			return errors.New("CPU collector unavailable")
		}
		c.sampling.CPUHz = 100 // runtime/pprof.StartCPUProfile's fixed rate.
	case "memory":
		// The heap scaler assumes a constant rate, including allocations that
		// predate workload entry. Never change MemProfileRate mid-process.
		c.sampling.MemoryRateBytes = runtime.MemProfileRate
		c.sampling.HeapPoint = memoryHeapPoint
	case "block":
		runtime.SetBlockProfileRate(1)
		c.sampling.BlockRateNS = 1
	}
	return nil
}

func (c *profileCapture) run(ctx context.Context, config Config, environment Environment, iteration Iteration) (Manifest, error) {
	m, err := Run(ctx, config, environment, iteration)
	m.Mode = "profiling"
	m.Profile = c.finish(m.RunID, environment.GitSHA)
	if m.Profile.Status != "captured" {
		err = errors.Join(err, errors.New("profile finalization failed"))
	}
	failManifest(&m, err)
	return m, err
}

func (c *profileCapture) finish(runID, revision string) *ProfileArtifact {
	var err error
	switch c.kind {
	case "cpu":
		pprof.StopCPUProfile() // Joins the writer before closing the output.
	case "memory":
		runtime.GC()
		err = pprof.WriteHeapProfile(c.writer)
	case "block":
		runtime.SetBlockProfileRate(0)
		err = pprof.Lookup("block").WriteTo(c.writer, 0)
	}
	err = errors.Join(err, c.writer.err, c.output.Close())
	artifact := &ProfileArtifact{SchemaVersion: "protoactor.profile-artifact.v1", RunID: runID, Revision: revision,
		Kind: c.kind, Status: "capture_failed", Sampling: c.sampling,
		Scope: collectorScope}
	if c.kind == "memory" {
		artifact.Scope = memoryScope
	}
	if err == nil && c.writer.bytes > 0 {
		artifact.Status = "captured"
		artifact.ArtifactSHA256 = hex.EncodeToString(c.writer.digest.Sum(nil))
		artifact.ArtifactBytes = c.writer.bytes
	}
	return artifact
}

func failManifest(m *Manifest, err error) {
	if err != nil {
		m.Status, m.Error = "failed", err.Error()
		if m.Profile != nil && m.Profile.Status == "captured" {
			m.Profile.Status = "workload_failed"
		}
	}
}
