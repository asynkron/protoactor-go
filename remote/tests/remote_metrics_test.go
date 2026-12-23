package remote_test

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/asynkron/protoactor-go/actor"
	remote "github.com/asynkron/protoactor-go/remote"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func newSystem(provider *sdkmetric.MeterProvider) *actor.ActorSystem {
	cfg := actor.NewConfig()
	cfg.MetricsProvider = provider
	cfg.MetricsEnabled = true
	cfg.LoggerFactory = func(_ *actor.ActorSystem) *slog.Logger {
		return slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return actor.NewActorSystemWithConfig(cfg)
}

func TestRemoteMetrics(t *testing.T) {
	testContext := t.Context()
	if deadline, ok := t.Deadline(); ok {
		var cancel context.CancelFunc
		testContext, cancel = context.WithDeadline(testContext, deadline)
		defer cancel()
	}
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	previousProvider := otel.GetMeterProvider()
	otel.SetMeterProvider(provider)
	t.Cleanup(func() {
		otel.SetMeterProvider(previousProvider)
		if err := provider.Shutdown(context.Background()); err != nil {
			t.Errorf("shutdown metrics provider: %v", err)
		}
	})

	system1 := newSystem(provider)
	t.Cleanup(system1.Shutdown)
	remote1 := remote.NewRemote(system1, remote.Configure("127.0.0.1", 0))
	remote1.Start()
	stopRemote1 := sync.OnceFunc(func() { remote1.Shutdown(true) })
	t.Cleanup(stopRemote1)

	system2 := newSystem(provider)
	t.Cleanup(system2.Shutdown)
	remote2 := remote.NewRemote(system2, remote.Configure("127.0.0.1", 0))
	handled := make(chan struct{}, 1)
	remote2.Register("echo", actor.PropsFromFunc(func(ctx actor.Context) {
		switch ctx.Message().(type) {
		case *remote.ActorPidRequest:
			handled <- struct{}{}
		}
	}))
	remote2.Start()
	stopRemote2 := sync.OnceFunc(func() { remote2.Shutdown(true) })
	t.Cleanup(stopRemote2)

	// Exercise the real activation protocol without imposing a cold-connection
	// latency requirement on a metrics test. Only the test runner's deadline
	// guards hangs; a reply actor observes completion instead of a timed Future.
	responses := make(chan *remote.ActorPidResponse, 1)
	reply := system1.Root.Spawn(actor.PropsFromFunc(func(ctx actor.Context) {
		if response, ok := ctx.Message().(*remote.ActorPidResponse); ok {
			responses <- response
		}
	}))
	t.Cleanup(func() { system1.Root.Stop(reply) })
	system1.Root.RequestWithCustomSender(remote1.ActivatorForAddress(system2.Address()), &remote.ActorPidRequest{Kind: "echo"}, reply)
	var resp *remote.ActorPidResponse
	select {
	case resp = <-responses:
	case <-testContext.Done():
		t.Fatalf("remote activation did not complete: %v", testContext.Err())
	}
	if resp.Pid == nil || resp.StatusCode != remote.ResponseStatusCodeOK.ToInt32() {
		t.Fatalf("remote activation failed: %v", resp)
	}

	system1.Root.Send(resp.Pid, &remote.ActorPidRequest{})
	select {
	case <-handled:
	case <-testContext.Done():
		t.Fatalf("remote actor did not handle the request: %v", testContext.Err())
	}

	stopRemote1()
	stopRemote2()

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect: %v", err)
	}

	assertSumMetric(t, rm, "protoremote_endpoint_connected_count", map[string]string{
		"id":                 system1.ID,
		"address":            system1.Address(),
		"destinationaddress": system2.Address(),
	})
	assertSumMetric(t, rm, "protoremote_endpoint_disconnected_count", map[string]string{
		"id":      system1.ID,
		"address": system1.Address(),
	})
	assertSumMetric(t, rm, "protoremote_message_serialize_count", map[string]string{
		"id":          system1.ID,
		"address":     system1.Address(),
		"messagetype": "remote.ActorPidRequest",
	})
	assertSumMetric(t, rm, "protoremote_message_deserialize_count", map[string]string{
		"id":          system2.ID,
		"address":     system2.Address(),
		"messagetype": "remote.ActorPidRequest",
	})
	assertSumMetric(t, rm, "protoremote_spawn_count", map[string]string{
		"id":      system2.ID,
		"address": system2.Address(),
		"kind":    "echo",
	})
	assertHistogramMetric(t, rm, "protoremote_write_duration", map[string]string{
		"id":                 system1.ID,
		"address":            system1.Address(),
		"destinationaddress": system2.Address(),
	})
}

func hasAttributes(set attribute.Set, attrs map[string]string) bool {
	for k, v := range attrs {
		if val, ok := set.Value(attribute.Key(k)); !ok || val.AsString() != v {
			return false
		}
	}
	return true
}

func assertSumMetric(t *testing.T, rm metricdata.ResourceMetrics, name string, attrs map[string]string) {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != name {
				continue
			}
			if data, ok := m.Data.(metricdata.Sum[int64]); ok {
				for _, dp := range data.DataPoints {
					if hasAttributes(dp.Attributes, attrs) && dp.Value > 0 {
						return
					}
				}
			}
		}
	}
	t.Fatalf("metric %s with attrs %v not found", name, attrs)
}

func assertHistogramMetric(t *testing.T, rm metricdata.ResourceMetrics, name string, attrs map[string]string) {
	t.Helper()
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != name {
				continue
			}
			if data, ok := m.Data.(metricdata.Histogram[float64]); ok {
				for _, dp := range data.DataPoints {
					if hasAttributes(dp.Attributes, attrs) && dp.Count > 0 {
						return
					}
				}
			}
		}
	}
	t.Fatalf("metric %s with attrs %v not found", name, attrs)
}
