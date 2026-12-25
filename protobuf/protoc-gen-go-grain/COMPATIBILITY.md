# Grain APIs and generation: Go / .NET

This fk308 inventory compares Go base
`e80f257d8e04b67f930bf860c91c625d921dd11c` with Proto.Actor .NET
`6a5706283022e865f0e490e85ec7a7c5f4f891e0`. Changes below describe the Go
delivery following that base. This is a source/fixture comparison, not a live
cross-language certification. Go paths are repository-relative unless shortened
to this directory. All .NET paths refer to
[this pinned tree](https://github.com/asynkron/protoactor-dotnet/tree/6a5706283022e865f0e490e85ec7a7c5f4f891e0).

## Behavior inventory

| Behavior | Go source/test evidence | .NET source/test evidence at the pinned revision | Assessment and outcome |
| --- | --- | --- | --- |
| Unary RPC | `generate.go`, `templates/grain.tmpl`, `test/reenter/hello_grain.pb.go` | `src/Proto.Cluster.CodeGen/Template.cs`: client RequestAsync and method-index dispatch | Equivalent request/dispatch/typed-result intent. Go marshals request bytes and server decodes the declared input; .NET uses a typed GrainRequestMessage. Retain `(*Response, error)`. `TestKindFactoriesRemainIndependent` exercises successful generated client/server RPC with the real cluster context and PID cache. |
| Method and kind identities | `generate.go:generateService`, `generate_test.go:TestGenerateFileMethodIdentity` | `src/Proto.Cluster.CodeGen/CodeGenerator.cs:WriteFile`, `model/ProtoMethod.cs`, `model/ProtoService.cs` | Both use the original zero-based descriptor index. Go skips streaming methods without renumbering later unary methods. Go kinds use the service name; .NET prefixes the protobuf package when present. Preserve Go identities. .NET's inspected generator has no streaming-specific adapter branch; this does not establish streaming RPC support. |
| Factory ownership | `New<Service>Kind` template and actor ClusterInit | `Template.cs`: actor constructor _innerFactory, GetClusterKind producer closure | Confirmed defect repaired: each NewKind producer captures its own factory in its actors. Later kinds or legacy registration cannot replace it, including future activations. `TestKindFactoriesRemainIndependent` covers two kinds, another activation of the first, and legacy registration. |
| Legacy factory API | generated `<Service>Factory`, GetKind and exported actor type | No process-global registration in the inspected template; GetClusterKind takes a factory or DI provider | Retain Go legacy registration and zero-value actor fallback. Register before actors start; concurrent mutation is unsupported. NewKind no longer implicitly registers globally. Explicitly call `<Service>Factory` when using GetKind or constructing the actor directly. No new registry or synchronization is needed. |
| Grain context / identity | `cluster/grain_context.go`, `cluster/config.go:handleStarted`, `cluster/grain_context_test.go` | `Template.cs`: base Context/System/Cluster and factory identity; `src/Proto.Cluster/Grain/ContextExtensions.cs:ClusterIdentity` | Equivalent access through language-specific APIs. Keep Go's explicit context parameters and add ownership comments. Existing identity tests remain; the generated runtime fixture also reports kind and identity in a successful response. |
| Reentrant completion | template callback methods; `actor/actor_context.go:ReenterAfter` captures message/incarnation | `Template.cs` callback overloads; `src/Proto.Actor/Context/ActorContext.cs:ContinueReenter`, ReenterAfter and HandleContinuation; `tests/Proto.Actor.Tests/ReenterTests.cs` | Equivalent actor-owned continuation intent. Go opts into callbacks with reenterable; .NET emits task and callback overloads for each method. An awaited .NET method alone does not establish interleaving. Deferred Go callbacks must run inside the original request's ReenterAfter, never arbitrary goroutines. `TestReentrantRepliesReturnToOriginalCaller` proves success/error replies after another caller completes while the first operation is explicitly held. |
| Caller-visible service errors | `cluster/errors.go:FromError`, template dispatch/client | `Template.cs`: OnError(Exception), OnError(string), client GrainException; `src/Proto.Cluster/Grain/GrainException.cs` | Both surface server failures. Go preserves wrapped GrainErrorResponse reason/message/metadata and maps ordinary errors to UNKNOWN; .NET uses err/code. Retain Go semantics. `TestGeneratedCallerErrors` covers wrapped structured errors from ordinary and immediate reentrant handlers; the continuation test covers deferred onError. Go panics retain supervision semantics; no exception-catching policy is added. |
| Unknown method index | Previously no default reply in Go dispatch | `Template.cs`: switch default calls OnError for an unexpected index | Confirmed defect repaired: return UNIMPLEMENTED with the service/index in the message using the existing Go envelope. Positive and negative indexes are covered through generated dispatch and cluster requests. No method numbers or wire fields change. |
| Invalid arguments | template proto.Unmarshal rejection | `Template.cs`: concrete request type check; `Grain/GrainRequest.cs`: wire decoding | Equivalent rejection intent with distinct transport checks. Preserve Go INVALID_ARGUMENT and argument metadata. `TestGeneratedCallerErrors/invalid-payload` verifies rejection reaches the caller. Generated Go clients leave message_type_name empty and server chooses input by index; .NET's root serializer supplies the protobuf type name. Similar request fields do not certify interoperability. |
| Future / sender / call options | `cluster/grain.go`, `cluster/grain_test.go`, template client | `Template.cs`: Task methods with CancellationToken and optional ISenderContext overload | Deliberate Go API: timeout/retries/sender options and optional Future method flag. Futures return raw actor payloads; synchronous clients convert grain errors to Go errors. .NET tasks perform generated response conversion and have no direct counterpart to the Go future flag. Keep caller-owned defaults and isolation tests. The interleaving test uses the generated Future method. |
| Empty and direct responses | `test/hello/hello.proto`, template type switch and ctx.Respond | `model/ProtoMethod.cs:UseParameter/UseReturn`, `Template.cs`: GrainResponseMessage/Nothing | Go retains explicit protobuf Empty parameters/results and direct typed replies. .NET elides Empty input parameters and uses Task without a value for empty server results; its clients also accept response wrappers. Keep the old Go GrainResponse protobuf declaration for compatibility without reintroducing its runtime envelope. See historical #994 and shared fixture below. |
| Lifecycle / idle timeout | generated ClusterInit, ReceiveTimeout, Stopped, ReceiveDefault | `Template.cs`: Started, Stopping, Stopped, OnReceive | Deliberate Go lifecycle: Init, Terminate on stop, optional receive timeout and default-message handler. GetKind defaults to 60 seconds; NewKind accepts a timeout. No direct generated .NET receive-timeout default or Go OnStopping hook exists in these sources. No lifecycle/passivation change is needed. |
| Error enum helpers | `templates/error.tmpl`, `test/error`, `TestErrorRendering` | `Template.cs` / GrainException string code; CodeGenerator.cs emits no such helpers | No direct counterpart to Go ErrX/IsX. Retain public helpers and independent reason/signature coverage. |
| Generator / fixtures | `template.go`, `generate.go`, hello/reenter/multi-services/error fixtures | `Generator.cs`, `CodeGenerator.cs`, `model/*`; `tests/Proto.Cluster.CodeGen.Tests/ProtoGrainGenerationTests.cs` | Go uses protogen/cached text templates; .NET renders a Handlebars model. Preserve #1371 template caching. Remove only redundant threefold test replays: distinct concurrent cases still protect signatures/indexes/error reasons; generated fixture tests now own runtime behavior. |

## The same protobuf service

`test/dotnet/foo.proto` and `bar.proto` preserve service/message declarations,
protobuf packages, C# namespaces and wire schema from the pinned .NET
[foo.proto](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/tests/Proto.Cluster.CodeGen.Tests/foo.proto)
and [bar.proto](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/tests/Proto.Cluster.CodeGen.Tests/bar.proto).
Only Go package options and attribution comments are added. Go places both
protobuf packages in one Go package, independently of their C# namespaces.

Compare our generated `test/dotnet/foo_grain.pb.go` with the pinned .NET
[ExpectedOutput.cs](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/tests/Proto.Cluster.CodeGen.Tests/ExpectedOutput.cs),
whose input is asserted by ProtoGrainGenerationTests.CanGenerateGrains:

| Proto method / index | Go generated API / dispatch | .NET generated API / dispatch |
| --- | --- | --- |
| GetState / 0 | explicit *emptypb.Empty input, (*GetCurrentStateResponse, error); case 0 decodes input | no input parameter; Task<GetCurrentStateResponse?> client; task/callback server overloads; case 0 needs no input type check |
| SendCommand / 1 | explicit *SomeCommand input, *emptypb.Empty output | typed command input; empty-result server method returns Task and calls parameterless respond |
| RequestResponse / 2 | *Query to (*Response, error) | Query to Task<Response?>; same declared request/result messages |
| NoParameterOrReturn / 3 | explicit Empty input/output | no input parameter and empty-result task/callback server API |
| Service identity | TestGrain kind, TestGrainGrainClient, TestGrain interface, TestGrainActor | Foo.TestGrain kind, TestGrainClient, TestGrainBase, TestGrainActor |

This Go fixture is regenerated from proto files, compiled by root quality and
checked for artifact freshness. The .NET expected output is retained upstream;
no .NET generator/build/test execution is claimed here. Go behavioral acceptance
uses `test/reenter`, which also covers optional callbacks/futures absent from
that .NET input.

## Wire compatibility limit

`cluster/grain.proto` and the pinned .NET
[GrainContracts.proto](https://github.com/asynkron/protoactor-dotnet/blob/6a5706283022e865f0e490e85ec7a7c5f4f891e0/src/Proto.Cluster/GrainContracts.proto)
give GrainErrorResponse different meanings:

| Field number | Go | .NET |
| --- | --- | --- |
| 1 | reason | err |
| 2 | message | code |
| 3 | metadata map | absent |

Equal string wire types do not provide equal semantics. Preserve Go fields,
reason constants and public APIs. A change requires a separately agreed protocol
migration. Kind prefixes, request type names and null/Empty conventions also
require agreement before live interoperability can be claimed.

## Generation, acceptance and limits

From the repository root, `go run ./internal/grainregen` uses the repository grain
generator and module-pinned protobuf Go generator. It downloads official protoc
29.3 into an owned temporary directory. It regenerates the four original fixture
families, shared .NET fixture (including protobuf messages), and seven example
service consumers. Two obsolete header/package-only grain files in cluster-basic
and cluster-gossip were deleted: their current protos contain no service/enum.
Ordinary protobuf message artifacts for unchanged existing inputs are preserved.
Generated headers record actual generator/compiler versions.

Canonical `make quality` (`make.cmd quality` on Windows) runs regeneration with
`-check` in isolation before consumer tests. It checks artifact freshness without
editing the candidate. Uncached root-module tests with vet compile the generated
fixtures and run regressions. Existing quality setup verifies/starts local Consul,
etcd and ZooKeeper; existing lint runs revive. Root `./...` includes the explicit
generator and cluster suites. Seven example artifacts are regenerated/checked;
their nested modules are not added to root test execution.

Artifact generation succeeded on the Windows Build worker. Tests, lint, fixture
consumer compilation and service readiness remain native-verifier-owned and
unclaimed until that run returns evidence. No live Go/.NET deployment, .NET test,
performance measurement or arbitrary-goroutine callback safety was tested.
Runtime regressions use explicit readiness/release and caller completion;
deadlines only bound a hung harness, and no sleep establishes ordering.

The bounded naming scan covered actor, remote, cluster and testkit. Relevant
changes rename generated r0 to response, request bytes to messageData, future
locals/request parameters, and the shadowing NewGrainContext parameter to ctx.
No unrelated cleanup or public signature change is needed. No new runtime
telemetry, dependency, component, architecture policy or ADR is introduced by
these local ownership/dispatch fixes. The existing cluster-request ownership
rule records the prevention contract.

Historical context: [#980](https://github.com/asynkron/protoactor-go/issues/980)
asked about processing callbacks while awaiting another grain;
[#994](https://github.com/asynkron/protoactor-go/issues/994) requested direct
responses; [#1371](https://github.com/asynkron/protoactor-go/pull/1371) cached
parsed templates while preserving runtime contracts. Their repository-retained
observations and PERFORMANCE.md were inspected. Those older findings, including
unknown-index silence and global factories, describe the earlier revision.
