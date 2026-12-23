package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/go-zookeeper/zk"
)

type service struct {
	name  string
	ready func() error
}

// Existing development services are borrowed, never stopped by quality.
// Missing services belong to a unique Compose project and are always removed.
func prepareServices() (func() error, error) {
	services := []service{
		{"consul", func() error { return consulReady("http://127.0.0.1:8500/v1/status/leader") }},
		{"etcd", func() error { return etcdReady("http://127.0.0.1:2379/health") }},
		{"zookeeper", zookeeperReady},
	}
	var missing []string
	for _, service := range services {
		if err := service.ready(); err != nil {
			missing = append(missing, service.name)
		}
	}
	if len(missing) == 0 {
		fmt.Println("Quality: using ready Consul, etcd and ZooKeeper services")
		return func() error { return nil }, nil
	}
	project := "protoactor-quality-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	compose := func(args ...string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, "docker", append([]string{"compose", "-f", "internal/quality/compose.yml", "-p", project}, args...)...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	cleanup := func() error {
		if err := compose("down", "--volumes", "--remove-orphans"); err != nil {
			return fmt.Errorf("remove quality service project %s: %w", project, err)
		}
		return nil
	}
	fail := func(err error) (func() error, error) {
		return nil, errors.Join(err, cleanup())
	}
	if err := compose(append([]string{"up", "-d"}, missing...)...); err != nil {
		return fail(fmt.Errorf("start quality services %s (Docker Compose or ready local services required): %w", strings.Join(missing, ", "), err))
	}
	deadline := time.Now().Add(time.Minute)
	for {
		var problem error
		for _, service := range services {
			if err := service.ready(); err != nil {
				problem = errors.Join(problem, fmt.Errorf("%s: %w", service.name, err))
			}
		}
		if problem == nil {
			return cleanup, nil
		}
		if time.Now().After(deadline) {
			return fail(fmt.Errorf("quality services did not become ready: %w", problem))
		}
		time.Sleep(200 * time.Millisecond)
	}
}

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

func zookeeperReady() error {
	conn, events, err := zk.Connect([]string{"127.0.0.1:8000"}, 3*time.Second)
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
