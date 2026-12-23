package cluster

import (
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

func TestDefaultGrainCallConfigIsolation(t *testing.T) {
	firstSystem := actor.NewActorSystem()
	defer firstSystem.Shutdown()
	secondSystem := actor.NewActorSystem()
	defer secondSystem.Shutdown()
	first := &Cluster{ActorSystem: firstSystem, Config: Configure("first", nil, nil, nil, WithRequestTimeout(time.Second))}
	second := &Cluster{ActorSystem: secondSystem, Config: Configure("second", nil, nil, nil, WithRequestTimeout(2*time.Second))}
	firstConfig := DefaultGrainCallConfig(first)
	firstConfig.Timeout = 0
	firstConfig.RetryCount = 0
	secondConfig := DefaultGrainCallConfig(second)
	require.Same(t, secondSystem.Root, secondConfig.Context)
	require.Equal(t, 2*time.Second, secondConfig.Timeout)
	require.Equal(t, 3, secondConfig.RetryCount)
	fresh := DefaultGrainCallConfig(first)
	require.Same(t, firstSystem.Root, fresh.Context)
	require.Equal(t, time.Second, fresh.Timeout)
	require.Equal(t, 3, fresh.RetryCount)
}
