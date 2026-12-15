// Package k8s implements a Kubernetes-based cluster provider.
package k8s

import (
	"log/slog"
	"sync"
	"time"

	"github.com/asynkron/protoactor-go/actor"
)

type k8sClusterMonitorActor struct {
	*Provider
	actor.Behavior

	retryMu            sync.Mutex
	registerBackoff    time.Duration
	watchBackoff       time.Duration
	registerRetryTimer *time.Timer
	watchRetryTimer    *time.Timer
}

func (kcm *k8sClusterMonitorActor) Receive(ctx actor.Context) { kcm.Behavior.Receive(ctx) }

func (kcm *k8sClusterMonitorActor) init(ctx actor.Context) {
	switch r := ctx.Message().(type) {
	case *RegisterMember:
		if kcm.isShutdown() {
			return
		}

		timeout := getTimeout(ctx, kcm)
		if err := kcm.registerMember(timeout); err != nil {
			if kcm.isShutdown() {
				return
			}
			delay := kcm.nextRegisterBackoff()
			ctx.Logger().Error("Failed to register service to k8s, will retry", slog.Any("error", err), slog.Duration("backoff", delay))
			kcm.scheduleRegisterRetry(ctx, r, delay)
			return
		}
		kcm.resetRegisterBackoff()
		ctx.Logger().Info("Registered service to k8s")

	case *DeregisterMember:
		kcm.stopRetryTimers()
		ctx.Logger().Debug("Deregistering service from k8s")
		timeout := getTimeout(ctx, kcm)

		if err := kcm.deregisterMember(timeout); err != nil {
			ctx.Logger().Error("Failed to deregister service from k8s, proceeding with shutdown", slog.Any("error", err))
		} else {
			ctx.Logger().Info("Deregistered service from k8s")
		}
		ctx.Respond(&DeregisterMemberResponse{})

	case *StartWatchingCluster:
		if kcm.isShutdown() {
			return
		}

		if err := kcm.startWatchingCluster(); err != nil {
			if kcm.isShutdown() {
				return
			}
			delay := kcm.nextWatchBackoff()
			ctx.Logger().Error("Failed to start watching k8s cluster, will retry", slog.Any("error", err), slog.Duration("backoff", delay))
			kcm.scheduleWatchRetry(ctx, r, delay)
			return
		}
		kcm.resetWatchBackoff()
		ctx.Logger().Info("k8s cluster started to being watched")

	case *StopWatchingCluster:
		kcm.stopRetryTimers()
		kcm.stopWatchingCluster()
		ctx.Respond(&StopWatchingClusterResponse{})

	case *actor.Stopping, *actor.Stopped:
		kcm.stopRetryTimers()
	}
}

func (kcm *k8sClusterMonitorActor) nextRegisterBackoff() time.Duration {
	kcm.retryMu.Lock()
	defer kcm.retryMu.Unlock()

	if kcm.registerBackoff <= 0 {
		kcm.registerBackoff = kcm.retryInitialBackoff
	}
	delay := kcm.registerBackoff
	kcm.registerBackoff *= 2
	if kcm.registerBackoff > kcm.retryMaxBackoff {
		kcm.registerBackoff = kcm.retryMaxBackoff
	}
	return delay
}

func (kcm *k8sClusterMonitorActor) resetRegisterBackoff() {
	kcm.retryMu.Lock()
	defer kcm.retryMu.Unlock()
	kcm.registerBackoff = 0
}

func (kcm *k8sClusterMonitorActor) scheduleRegisterRetry(ctx actor.Context, msg *RegisterMember, delay time.Duration) {
	self := ctx.Self()
	root := ctx.ActorSystem().Root

	kcm.retryMu.Lock()
	defer kcm.retryMu.Unlock()

	if kcm.registerRetryTimer != nil {
		kcm.registerRetryTimer.Stop()
	}
	kcm.registerRetryTimer = time.AfterFunc(delay, func() {
		if !kcm.isShutdown() {
			root.Send(self, msg)
		}
	})
}

func (kcm *k8sClusterMonitorActor) nextWatchBackoff() time.Duration {
	kcm.retryMu.Lock()
	defer kcm.retryMu.Unlock()

	if kcm.watchBackoff <= 0 {
		kcm.watchBackoff = kcm.retryInitialBackoff
	}
	delay := kcm.watchBackoff
	kcm.watchBackoff *= 2
	if kcm.watchBackoff > kcm.retryMaxBackoff {
		kcm.watchBackoff = kcm.retryMaxBackoff
	}
	return delay
}

func (kcm *k8sClusterMonitorActor) resetWatchBackoff() {
	kcm.retryMu.Lock()
	defer kcm.retryMu.Unlock()
	kcm.watchBackoff = 0
}

func (kcm *k8sClusterMonitorActor) scheduleWatchRetry(ctx actor.Context, msg *StartWatchingCluster, delay time.Duration) {
	self := ctx.Self()
	root := ctx.ActorSystem().Root

	kcm.retryMu.Lock()
	defer kcm.retryMu.Unlock()

	if kcm.watchRetryTimer != nil {
		kcm.watchRetryTimer.Stop()
	}
	kcm.watchRetryTimer = time.AfterFunc(delay, func() {
		if !kcm.isShutdown() {
			root.Send(self, msg)
		}
	})
}

func (kcm *k8sClusterMonitorActor) stopRetryTimers() {
	kcm.retryMu.Lock()
	defer kcm.retryMu.Unlock()

	if kcm.registerRetryTimer != nil {
		kcm.registerRetryTimer.Stop()
		kcm.registerRetryTimer = nil
	}
	if kcm.watchRetryTimer != nil {
		kcm.watchRetryTimer.Stop()
		kcm.watchRetryTimer = nil
	}
}

func getTimeout(ctx actor.Context, kcm *k8sClusterMonitorActor) time.Duration {
	timeout := ctx.ReceiveTimeout()
	if timeout <= 0 {
		timeout = kcm.cluster.Config.RequestTimeoutTime
		if timeout <= 0 {
			timeout = time.Second * 5 // default to 5 seconds
		}
	}

	return timeout
}

func newClusterMonitor(provider *Provider) actor.Actor {
	kcm := k8sClusterMonitorActor{
		Behavior: actor.NewBehavior(),
		Provider: provider,
	}
	kcm.Become(kcm.init)
	return &kcm
}
