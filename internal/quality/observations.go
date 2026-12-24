package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/asynkron/protoactor-go/examples/benchmark"
)

type observationEvidence struct {
	Observation        benchmark.Observation `json:"observation"`
	ReplayReused       bool                  `json:"replay_reused"`
	IncompleteRejected bool                  `json:"incomplete_rejected"`
	ConflictRejected   bool                  `json:"changed_input_rejected"`
	NativeAcceptance   string                `json:"native_fact_acceptance"`
}

// Quality exercises repository staging with real reconciled workload output.
// It cannot stand in for unavailable native receipt/checkpoint/graph validation.
func validateObservationStaging(m benchmark.Manifest, revision string) (_ *observationEvidence, err error) {
	directory, err := os.MkdirTemp("", "protoactor-observation-*")
	if err != nil {
		return nil, errors.New("publication staging directory unavailable")
	}
	defer func() { err = errors.Join(err, os.RemoveAll(directory)) }()
	path, reused, err := benchmark.StageObservation(directory, m, revision)
	if err != nil || reused {
		return nil, errors.New("real-sample publication input did not stage")
	}
	before, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("staged publication input unavailable")
	}
	var observation benchmark.Observation
	if json.Unmarshal(before, &observation) != nil || observation.State != "prepared" {
		return nil, errors.New("invalid staged publication input")
	}
	retryPath, reused, err := benchmark.StageObservation(directory, m, revision)
	if err != nil || !reused || retryPath != path {
		return nil, errors.New("real-sample retry duplicated or changed publication input")
	}
	invalid := m
	invalid.Status = "failed"
	if _, _, err := benchmark.StageObservation(directory, invalid, revision); err == nil {
		return nil, errors.New("incomplete real workload produced publication input")
	}
	conflict := m
	conflict.Environment.LogicalCPUs++
	if _, _, err := benchmark.StageObservation(directory, conflict, revision); err == nil {
		return nil, errors.New("changed input replaced immutable observation")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		return nil, errors.New("rejected input changed staged bytes")
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 1 {
		return nil, errors.New("staging left duplicate or partial publication input")
	}
	evidence := &observationEvidence{Observation: observation, ReplayReused: reused, IncompleteRejected: true, ConflictRejected: true, NativeAcceptance: "unavailable; activation pending"}
	encoded, err := json.Marshal(evidence)
	if err != nil {
		return nil, err
	}
	fmt.Printf("Benchmark publication staging evidence: %s\n", encoded)
	return evidence, nil
}
