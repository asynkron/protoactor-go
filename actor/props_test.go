package actor

import "testing"

func TestProps_Clone(t *testing.T) {
	p := PropsFromFunc(func(_ Context) {}, WithOnInit(func(_ Context) {}))
	p2 := p.Clone(
		WithOnInit(func(_ Context) {}),
		WithReceiverMiddleware(func(next ReceiverFunc) ReceiverFunc { return next }),
		WithSenderMiddleware(func(next SenderFunc) SenderFunc { return next }),
		WithSpawnMiddleware(func(next SpawnFunc) SpawnFunc { return next }),
		WithContextDecorator(func(next ContextDecoratorFunc) ContextDecoratorFunc { return next }),
	)
	if p == p2 {
		t.Error("Clone should return a new instance")
	}
	if len(p.onInit) != 1 || len(p2.onInit) != 2 {
		t.Errorf("Clone mutated original onInit slice: orig=%d clone=%d", len(p.onInit), len(p2.onInit))
	}
	if len(p.receiverMiddleware) != 0 || len(p2.receiverMiddleware) != 1 {
		t.Errorf("Clone mutated original receiverMiddleware: orig=%d clone=%d", len(p.receiverMiddleware), len(p2.receiverMiddleware))
	}
	if len(p.senderMiddleware) != 0 || len(p2.senderMiddleware) != 1 {
		t.Errorf("Clone mutated original senderMiddleware: orig=%d clone=%d", len(p.senderMiddleware), len(p2.senderMiddleware))
	}
	if len(p.spawnMiddleware) != 0 || len(p2.spawnMiddleware) != 1 {
		t.Errorf("Clone mutated original spawnMiddleware: orig=%d clone=%d", len(p.spawnMiddleware), len(p2.spawnMiddleware))
	}
	if len(p.contextDecorator) != 0 || len(p2.contextDecorator) != 1 {
		t.Errorf("Clone mutated original contextDecorator: orig=%d clone=%d", len(p.contextDecorator), len(p2.contextDecorator))
	}
}
