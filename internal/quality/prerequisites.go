package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

func checkConsulLeader(endpoint string) error {
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Get(endpoint)
	if err != nil {
		return fmt.Errorf("Consul leader prerequisite: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("Consul leader prerequisite: HTTP %d", response.StatusCode)
	}
	var leader string
	if err := json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&leader); err != nil {
		return fmt.Errorf("Consul leader prerequisite: invalid response: %w", err)
	}
	if leader == "" {
		return fmt.Errorf("Consul leader prerequisite: no elected leader")
	}
	fmt.Printf("Consul leader ready: %s\n", leader)
	return nil
}
