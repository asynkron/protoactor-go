package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/go-zookeeper/zk"
)

func serviceJSON(url string, target any) error {
	client := &http.Client{Timeout: time.Second}
	response, err := client.Get(url)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %s", response.Status)
	}
	return json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(target)
}

func consulReady(url string) error {
	var leader string
	if err := serviceJSON(url, &leader); err != nil {
		return err
	}
	if leader == "" {
		return errors.New("no elected leader")
	}
	return nil
}

func etcdReady(url string) error {
	var health struct {
		Health string `json:"health"`
	}
	if err := serviceJSON(url, &health); err != nil {
		return err
	}
	if health.Health != "true" {
		return errors.New("unhealthy etcd")
	}
	return nil
}

func zookeeperReady(address string) error {
	conn, events, err := zk.Connect([]string{address}, 3*time.Second)
	if err != nil {
		return err
	}
	defer conn.Close()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case event, ok := <-events:
			if !ok {
				return errors.New("ZooKeeper event stream closed before establishing a session")
			}
			if event.State == zk.StateHasSession {
				return nil
			}
		case <-deadline.C:
			return errors.New("ZooKeeper did not establish a session")
		}
	}
}
