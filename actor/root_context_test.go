package actor_test

import (
	"testing"
	"time"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/stretchr/testify/require"
)

// TestRootSpawnPreservesPropsGuardian checks that middleware does not change
// guardian selection, including an override of a different root guardian.
func TestRootSpawnPreservesPropsGuardian(t *testing.T) {
	for _, test := range []struct {
		name       string
		rootGuard  bool
		middleware bool
	}{
		{name: "props guardian"},
		{name: "props guardian with middleware", middleware: true},
		{name: "props override", rootGuard: true},
		{name: "props override with middleware", rootGuard: true, middleware: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			system := actor.NewActorSystem()
			t.Cleanup(system.Shutdown)
			root := actor.NewRootContext(system, nil)
			if test.rootGuard {
				root.WithGuardian(actor.NewOneForOneStrategy(1, time.Second, actor.DefaultDecider))
			}
			if test.middleware {
				root.WithSpawnMiddleware(forwardSpawnParent)
			}
			guardian := actor.NewOneForOneStrategy(2, time.Second, actor.DefaultDecider)
			expectedParent := actor.NewRootContext(system, nil).WithGuardian(guardian).Self()
			checkSpawnParent(t, root, expectedParent, actor.WithGuardian(guardian))
		})
	}
}

// TestRootSpawnMiddlewareUsesCopiedRoot protects copies whose middleware was
// installed before the copy selected its own guardian.
func TestRootSpawnMiddlewareUsesCopiedRoot(t *testing.T) {
	system := actor.NewActorSystem()
	t.Cleanup(system.Shutdown)
	root := actor.NewRootContext(system, nil).
		WithGuardian(actor.NewOneForOneStrategy(1, time.Second, actor.DefaultDecider)).
		WithSpawnMiddleware(forwardSpawnParent)
	copied := root.Copy().WithGuardian(actor.NewOneForOneStrategy(2, time.Second, actor.DefaultDecider))
	checkSpawnParent(t, copied, copied.Self())
	checkSpawnParent(t, root, root.Self())
}

// TestRootSpawnMiddlewareCanReplaceParent protects deliberate middleware
// substitution of the selected parent context.
func TestRootSpawnMiddlewareCanReplaceParent(t *testing.T) {
	system := actor.NewActorSystem()
	t.Cleanup(system.Shutdown)
	replacement := actor.NewRootContext(system, nil).
		WithGuardian(actor.NewOneForOneStrategy(1, time.Second, actor.DefaultDecider))
	root := actor.NewRootContext(system, nil).WithSpawnMiddleware(func(next actor.SpawnFunc) actor.SpawnFunc {
		return func(system *actor.ActorSystem, id string, props *actor.Props, _ actor.SpawnerContext) (*actor.PID, error) {
			return next(system, id, props, replacement)
		}
	})
	checkSpawnParent(t, root, replacement.Self(),
		actor.WithGuardian(actor.NewOneForOneStrategy(2, time.Second, actor.DefaultDecider)))
}

func forwardSpawnParent(next actor.SpawnFunc) actor.SpawnFunc {
	return func(system *actor.ActorSystem, id string, props *actor.Props, parent actor.SpawnerContext) (*actor.PID, error) {
		return next(system, id, props, parent)
	}
}

func checkSpawnParent(t *testing.T, root *actor.RootContext, expectedParent *actor.PID, options ...actor.PropsOption) {
	t.Helper()
	var parent *actor.PID
	// OnInit runs synchronously during spawn, before mailbox dispatch starts.
	options = append(options, actor.WithOnInit(func(ctx actor.Context) { parent = ctx.Parent() }))
	pid := root.Spawn(actor.PropsFromFunc(func(actor.Context) {}, options...))
	t.Cleanup(func() { require.NoError(t, root.StopFuture(pid).Wait()) })
	require.Equal(t, expectedParent, parent, "spawn must honor the forwarded parent context")
}
