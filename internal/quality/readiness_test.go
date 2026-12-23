package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestServiceReadiness(t *testing.T) {
	for _, test := range []struct {
		name   string
		check  func(string) error
		status int
		body   string
		ready  bool
	}{
		{"consul leader", consulReady, http.StatusOK, `"127.0.0.1:8300"`, true},
		{"consul election pending", consulReady, http.StatusOK, `""`, false},
		{"consul unavailable", consulReady, http.StatusServiceUnavailable, `"127.0.0.1:8300"`, false},
		{"consul invalid response", consulReady, http.StatusOK, `{}`, false},
		{"consul malformed response", consulReady, http.StatusOK, `not JSON`, false},
		{"consul oversized response", consulReady, http.StatusOK, `"` + strings.Repeat("x", 4096) + `"`, false},
		{"etcd healthy", etcdReady, http.StatusOK, `{"health":"true"}`, true},
		{"etcd unhealthy", etcdReady, http.StatusOK, `{"health":"false"}`, false},
		{"etcd missing health", etcdReady, http.StatusOK, `{}`, false},
		{"etcd unavailable", etcdReady, http.StatusServiceUnavailable, `{"health":"true"}`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
				fmt.Fprint(w, test.body)
			}))
			t.Cleanup(server.Close)
			if err := test.check(server.URL); (err == nil) != test.ready {
				t.Fatalf("ready = %v, want %v (error: %v)", err == nil, test.ready, err)
			}
		})
	}
}
