package actor

type PropsOption func(props *Props)

func WithOnInit(init ...func(ctx Context)) PropsOption {
	return func(props *Props) {
		props.onInit = append(props.onInit, init...)
	}
}

func WithProducer(p Producer) PropsOption {
	return func(props *Props) {
		props.producer = func(*ActorSystem) Actor { return p() }
	}
}

func WithDispatcher(dispatcher Dispatcher) PropsOption {
	return func(props *Props) {
		props.dispatcher = dispatcher
	}
}

func WithMailbox(mailbox MailboxProducer) PropsOption {
	return func(props *Props) {
		props.mailboxProducer = mailbox
	}
}

func WithContextDecorator(contextDecorator ...ContextDecorator) PropsOption {
	return func(props *Props) {
		props.contextDecorator = append(props.contextDecorator, contextDecorator...)

		props.contextDecoratorChain = makeContextDecoratorChain(props.contextDecorator, func(ctx Context) Context {
			return ctx
		})
	}
}

func WithGuardian(guardian SupervisorStrategy) PropsOption {
	return func(props *Props) {
		props.guardianStrategy = guardian
	}
}

func WithSupervisor(supervisor SupervisorStrategy) PropsOption {
	return func(props *Props) {
		props.supervisionStrategy = supervisor
	}
}

func WithReceiverMiddleware(middleware ...ReceiverMiddleware) PropsOption {
	return func(props *Props) {
		props.receiverMiddleware = append(props.receiverMiddleware, middleware...)

		// Construct the receiver middleware chain with the final receiver at the end
		props.receiverMiddlewareChain = makeReceiverMiddlewareChain(props.receiverMiddleware, func(ctx ReceiverContext, envelope *MessageEnvelope) {
			ctx.Receive(envelope)
		})
	}
}

func WithSenderMiddleware(middleware ...SenderMiddleware) PropsOption {
	return func(props *Props) {
		props.senderMiddleware = append(props.senderMiddleware, middleware...)

		// Construct the sender middleware chain with the final sender at the end
		props.senderMiddlewareChain = makeSenderMiddlewareChain(props.senderMiddleware, func(sender SenderContext, target *PID, envelope *MessageEnvelope) {
			target.sendUserMessage(sender.ActorSystem(), envelope)
		})
	}
}

func WithSpawnFunc(spawn SpawnFunc) PropsOption {
	return func(props *Props) {
		props.spawner = spawn
	}
}

func WithFunc(f ReceiveFunc) PropsOption {
	return func(props *Props) {
		props.producer = func(system *ActorSystem) Actor { return f }
	}
}

func WithSpawnMiddleware(middleware ...SpawnMiddleware) PropsOption {
	return func(props *Props) {
		props.spawnMiddleware = append(props.spawnMiddleware, middleware...)

		// Construct the spawner middleware chain with the final spawner at the end
		props.spawnMiddlewareChain = makeSpawnMiddlewareChain(props.spawnMiddleware, func(actorSystem *ActorSystem, id string, props *Props, parentContext SpawnerContext) (pid *PID, e error) {
			if props.spawner == nil {
				return defaultSpawner(actorSystem, id, props, parentContext)
			}

			return props.spawner(actorSystem, id, props, parentContext)
		})
	}
}

// PropsFromProducer creates a props with the given actor producer assigned.
func PropsFromProducer(producer Producer, opts ...PropsOption) *Props {
	p := &Props{
		producer:         func(*ActorSystem) Actor { return producer() },
		contextDecorator: make([]ContextDecorator, 0),
	}
	p.Configure(opts...)

	return p
}

// PropsFromProducer creates a props with the given actor producer assigned.
func PropsFromProducerWithActorSystem(producer ProducerWithActorSystem, opts ...PropsOption) *Props {
	p := &Props{
		producer:         producer,
		contextDecorator: make([]ContextDecorator, 0),
	}
	p.Configure(opts...)

	return p
}

// PropsFromFunc creates a props with the given receive func assigned as the actor producer.
func PropsFromFunc(f ReceiveFunc, opts ...PropsOption) *Props {
	p := PropsFromProducer(func() Actor { return f }, opts...)

	return p
}

// Clone returns a copy of Props with isolated middleware, decorator, and onInit slices,
// applying any additional opts without mutating the original Props.
func (props *Props) Clone(opts ...PropsOption) *Props {
	cp := *props
	// Clamp slice capacities so appends on cp or props cannot alias backing arrays.
	cp.receiverMiddleware = cp.receiverMiddleware[:len(cp.receiverMiddleware):len(cp.receiverMiddleware)]
	cp.senderMiddleware = cp.senderMiddleware[:len(cp.senderMiddleware):len(cp.senderMiddleware)]
	cp.spawnMiddleware = cp.spawnMiddleware[:len(cp.spawnMiddleware):len(cp.spawnMiddleware)]
	cp.contextDecorator = cp.contextDecorator[:len(cp.contextDecorator):len(cp.contextDecorator)]
	cp.onInit = cp.onInit[:len(cp.onInit):len(cp.onInit)]

	if len(opts) > 0 {
		cp.Configure(opts...)
	}

	return &cp
}
