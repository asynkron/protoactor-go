// Package consul provides a Consul-based cluster provider.
package consul

import (
	"fmt"
	"log/slog"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/cluster"
	"github.com/asynkron/protoactor-go/scheduler"
	"github.com/hashicorp/consul/api"
	"github.com/hashicorp/consul/api/watch"
)

type providerActor struct {
	*Provider
	actor.Behavior
	refreshCanceller scheduler.CancelFunc
	retryCanceller   scheduler.CancelFunc
	watchPlan        *watch.Plan
	watchDone        chan struct{}
	registered       bool
}

type (
	// RegisterService asks the provider actor to register its service in Consul.
	RegisterService struct{}
	// UpdateTTL triggers a TTL refresh in Consul for the registered service.
	UpdateTTL struct{}
	// MemberListUpdated carries the latest set of cluster members retrieved from Consul.
	MemberListUpdated struct {
		members []*cluster.Member
		index   uint64
	}
)

func (pa *providerActor) Receive(ctx actor.Context) {
	switch ctx.Message().(type) {
	case *actor.Stopping, *actor.Restarting:
		pa.stop(ctx)
		return
	}
	if pa.shutdown.Load() {
		return
	}
	pa.Behavior.Receive(ctx)
}

func newProviderActor(provider *Provider) actor.Actor {
	pa := &providerActor{
		Behavior: actor.NewBehavior(),
		Provider: provider,
	}
	pa.Become(pa.init)
	return pa
}

func (pa *providerActor) init(ctx actor.Context) {
	switch ctx.Message().(type) {
	case *actor.Started:
		ctx.Send(ctx.Self(), &RegisterService{})
	case *RegisterService:
		if pa.retryCanceller != nil {
			pa.retryCanceller()
			pa.retryCanceller = nil
		}
		// A failed response can still mean Consul accepted our registration.
		pa.registered = true
		if err := pa.registerService(); err != nil {
			if !pa.shutdown.Load() {
				ctx.Logger().Error("Failed to register service to consul, will retry", slog.Any("error", err))
				pa.retryCanceller = scheduler.NewTimerScheduler(ctx.ActorSystem().Root).SendOnce(pa.refreshTTL, ctx.Self(), &RegisterService{})
			}
		} else {
			ctx.Logger().Info("Registered service to consul")
			if err := pa.startWatch(ctx); err == nil {
				refreshScheduler := scheduler.NewTimerScheduler(ctx.ActorSystem().Root)
				pa.refreshCanceller = refreshScheduler.SendRepeatedly(0, pa.refreshTTL, ctx.Self(), &UpdateTTL{})
				pa.Become(pa.running)
			} else {
				ctx.Stop(ctx.Self())
			}
		}
	}
}

func (pa *providerActor) running(ctx actor.Context) {
	switch msg := ctx.Message().(type) {
	case *UpdateTTL:
		if err := blockingUpdateTTL(pa.Provider); err != nil {
			ctx.Logger().Warn("Failed to update TTL", slog.Any("error", err))
		}
	case *MemberListUpdated:
		pa.cluster.MemberList.UpdateClusterTopology(msg.members)
	}
}

func (pa *providerActor) stop(ctx actor.Context) {
	if pa.retryCanceller != nil {
		pa.retryCanceller()
	}
	if pa.refreshCanceller != nil {
		pa.refreshCanceller()
	}
	if pa.watchPlan != nil {
		pa.watchPlan.Stop()
		<-pa.watchDone
	}
	if pa.registered {
		if err := pa.deregisterService(); err != nil {
			ctx.Logger().Error("Failed to deregister service from consul", slog.Any("error", err))
		} else {
			ctx.Logger().Info("De-registered service from consul")
		}
		pa.registered = false
	}
}

func (pa *providerActor) startWatch(ctx actor.Context) error {
	params := make(map[string]interface{})
	params["type"] = "service"
	params["service"] = pa.clusterName
	params["passingonly"] = false
	plan, err := watch.Parse(params)
	if err != nil {
		ctx.Logger().Error("Failed to parse consul watch definition", slog.Any("error", err))
		return err
	}
	root, self, logger := ctx.ActorSystem().Root, ctx.Self(), ctx.Logger()
	plan.Handler = func(index uint64, result interface{}) {
		members := pa.consulMembers(result, logger)
		if len(members) > 0 {
			root.Send(self, &MemberListUpdated{members: members, index: index})
		}
	}
	pa.watchPlan = plan
	pa.watchDone = make(chan struct{})
	go func() {
		defer close(pa.watchDone)
		if err := plan.RunWithConfig(pa.consulConfig.Address, pa.consulConfig); err != nil {
			logger.Error("Consul watch stopped", slog.Any("error", err))
		}
	}()

	return nil
}

func (pa *providerActor) consulMembers(result interface{}, logger *slog.Logger) []*cluster.Member {
	serviceEntries, ok := result.([]*api.ServiceEntry)
	if !ok {
		logger.Warn("Didn't get expected data from consul watch")
		return nil
	}
	var members []*cluster.Member
	for _, v := range serviceEntries {
		if len(v.Checks) > 0 && v.Checks.AggregatedStatus() == api.HealthPassing {
			memberID := v.Service.Meta["id"]
			if memberID == "" {
				memberID = fmt.Sprintf("%v@%v:%v", pa.clusterName, v.Service.Address, v.Service.Port)
				logger.Info("meta['id'] was empty, fixed", slog.String("id", memberID))
			}
			members = append(members, &cluster.Member{
				Id:    memberID,
				Host:  v.Service.Address,
				Port:  int32(v.Service.Port),
				Kinds: v.Service.Tags,
			})
		}
	}

	return members
}
