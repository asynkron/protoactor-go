package main

import "testing"

// TestDotNetRemotingAcceptanceRequiresLiveCase prevents wire-only or skipped
// evidence from satisfying the live interoperability phase.
func TestDotNetRemotingAcceptanceRequiresLiveCase(t *testing.T) {
	const suite = "github.com/asynkron/protoactor-go/remote"
	pass := observation{testID: testID{Suite: suite, Test: "TestDotNetRemoting"}, Status: "passed"}
	for _, test := range []struct {
		name    string
		results []observation
		accept  bool
	}{
		{"missing", nil, false},
		{"passed", []observation{pass}, true},
		{"skipped", []observation{{testID: pass.testID, Status: "skipped"}}, false},
		{"failed", []observation{{testID: pass.testID, Status: "failed"}}, false},
		{"wrong case", []observation{{testID: testID{Suite: suite, Test: "TestWireOnly"}, Status: "passed"}}, false},
		{"wrong owner", []observation{{testID: testID{Suite: "other", Test: "TestDotNetRemoting"}, Status: "passed"}}, false},
		{"duplicate", []observation{pass, pass}, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := validateDotNetRemoting(test.results); (err == nil) != test.accept {
				t.Fatalf("accept=%v, error=%v", test.accept, err)
			}
		})
	}
}
