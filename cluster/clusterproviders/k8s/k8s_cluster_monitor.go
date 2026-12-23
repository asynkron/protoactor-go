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
	registerRetryTimer *time.Timer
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
		kcm.stopRetryTimer()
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
			ctx.Logger().Error("Failed to start watching k8s cluster", slog.Any("error", err))
			return
		}
		ctx.Logger().Info("k8s cluster started to being watched")

	case *StopWatchingCluster:
		kcm.stopRetryTimer()
		kcm.stopWatchingCluster()
		ctx.Respond(&StopWatchingClusterResponse{})

	case *actor.Stopping, *actor.Stopped:
		kcm.stopRetryTimer()
		kcm.stopWatchingCluster()
	}
}

func (kcm *k8sClusterMonitorActor) nextRegisterBackoff() time.Duration {
	kcm.retryMu.Lock()
	defer kcm.retryMu.Unlock()

	if kcm.registerBackoff <= 0 {
		kcm.registerBackoff = kcm.retryInitialBackoff
	}
	delay := kcm.registerBackoff
	if kcm.registerBackoff > kcm.retryMaxBackoff/2 {
		kcm.registerBackoff = kcm.retryMaxBackoff
	} else {
		kcm.registerBackoff *= 2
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

func (kcm *k8sClusterMonitorActor) stopRetryTimer() {
	kcm.retryMu.Lock()
	defer kcm.retryMu.Unlock()

	if kcm.registerRetryTimer != nil {
		kcm.registerRetryTimer.Stop()
		kcm.registerRetryTimer = nil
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
