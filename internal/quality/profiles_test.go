package main

import (
	"strings"
	"testing"

	"github.com/asynkron/protoactor-go/examples/benchmark"
)

func TestPublicPprofTopDropsIdentifyingMetadataAndDiagnostics(t *testing.T) {
	private := []byte(`File: C:\private\person\benchmark.exe
Build ID: private-machine
Time: private-time
Type: cpu
Showing nodes accounting for 200ns of 200ns total
     flat flat% sum% cum cum%
    120ns 60% 60% 200ns 100% main.work (inline)
     80ns 40% 100% 80ns 40% /home/private/person/secret
malformed diagnostics from private-machine
`)
	top, err := sanitizeProfileTop(private, benchmark.ProfileMetric{Type: "cpu", Unit: "nanoseconds", Total: 200})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(top, "120ns 60% 60% 200ns 100% main.work") || !strings.Contains(top, "80ns 40% 100% 80ns 40% [other]") || !strings.Contains(top, "exact total: 200") {
		t.Fatalf("numeric costs or sanitized functions missing: %s", top)
	}
	for _, value := range []string{"person", "machine", "private-time", "benchmark.exe", "diagnostics"} {
		if strings.Contains(top, value) {
			t.Fatalf("pprof output leaked %q", value)
		}
	}
	if _, err := sanitizeProfileTop([]byte("no usable rows"), benchmark.ProfileMetric{}); err == nil {
		t.Fatal("empty pprof top accepted")
	}
}
