package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConsulLeaderPrerequisite(t *testing.T) {
	for _, test := range []struct {
		name   string
		status int
		body   string
		ready  bool
	}{
		{"elected", http.StatusOK, `"127.0.0.1:8300"`, true},
		{"no leader", http.StatusOK, `""`, false},
		{"unavailable", http.StatusServiceUnavailable, `"127.0.0.1:8300"`, false},
		{"invalid response", http.StatusOK, `not JSON`, false},
		{"wrong response type", http.StatusOK, `{}`, false},
		{"oversized response", http.StatusOK, `"` + strings.Repeat("x", 4096) + `"`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				writer.WriteHeader(test.status)
				fmt.Fprint(writer, test.body)
			}))
			defer server.Close()
			err := checkConsulLeader(server.URL)
			if (err == nil) != test.ready {
				t.Fatalf("ready=%v, error=%v", test.ready, err)
			}
		})
	}
}
