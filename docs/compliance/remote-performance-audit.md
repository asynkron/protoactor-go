# Remote transport, batching and serialization audit

Task: fk53, under fk50. Requirement: installed compliance template fk49,
**Performance**, source `manual/fk49`. Labels: `compliance`, `t:remoting`.

The requirement calls for investigation of CPU and memory costs and no core
performance degradation. This report assesses the bounded remoting surface and
records repairs and remaining evidence gaps. It does not certify performance for
all workloads or the whole framework.

## Scope and evidence

The assigned scope is `remote/`, excluding `remote/metrics/` and
`remote/tests/remote_metrics_test.go`. Inspection started from Build base
`cde86f33a3c996aa13d6e5021dd5bd667d0b22a4`. Compared with Investigation's
`fd022e45e73b2fb5652b0363ab89e1523f5ac520`, that base already includes the sender
middleware/mailbox normalization repair. The connection and serializer defects
were still present.

Inspected source and tests:

- Transport and queues: `remote/endpoint_writer.go`,
  `remote/endpoint_writer_mailbox.go`, `remote/endpoint_reader.go`,
  `remote/endpoint_manager.go`, `remote/endpoint_watcher.go`,
  `remote/server.go`, `remote/remote_handler.go`, `remote/remote_process.go`.
- Serialization and messages: `remote/serializer.go`,
  `remote/proto_serializer.go`, `remote/json_serializer.go`,
  `remote/messages.go`, `remote/remote.proto`; generated batch/envelope fields
  in `remote/remote.pb.go` and client stream/server registration declarations in
  `remote/remote_grpc.pb.go`. Generated files were sampled at these boundaries,
  not exhaustively audited or regenerated.
- Activation and configuration: `remote/activator_actor.go`,
  `remote/blocklist.go`, `remote/config.go`, `remote/config-opts.go`,
  `remote/kind.go`, `remote/errors.go`, `remote/response_status_code.go`,
  `remote/doc.go`, `remote/build.sh`.
- Coverage: `remote/serializer_test.go`,
  `remote/endpoint_writer_mailbox_test.go`, `remote/reconnect_test.go`,
  `remote/kinds_registration_test.go`, `remote/server_test.go`,
  `remote/response_status_code_test.go`, and the new
  `remote/endpoint_writer_test.go` and `remote/endpoint_reader_test.go`.

Neighboring actor, cluster and testkit naming/serialization call sites supplied
context only. No excluded instrumentation source or other audit owner's runtime
implementation was changed. Build also read `Makefile`, `make.cmd`,
`internal/quality/main.go` and the fk50 audit assignment document to establish
verification scope. Live gopls symbol overviews succeeded for writer and reader.

Findings below are source observations. No tests, lint, typechecks, benchmark,
CPU profile, allocation profile or live reproduction ran in this agent session.
New regression cases are committed for the native verifier, not reported as
passing evidence. There are no task-declared static proof scripts to deliver.

## Confirmed defects and repairs

1. **Failed attempts retained their transport.** The writer assigned its
   `grpc.ClientConn` and stream before the handshake. Stream creation, send,
   receive and invalid-response errors returned without closing that attempt;
   retry could overwrite the only stored connection. Each attempt now closes
   its local connection on failure, which also cancels its streams. Ownership
   transfers to the writer only after a valid response. Successful transports
   remain owned until stop/restart cleanup. Failed attempts do not use established
   connection cleanup or emit its disconnect metric; repeated empty cleanup no
   longer increments that metric either. The receive loop now exits after a
   disconnect notification instead of reading again and publishing another
   termination event from the same stream.
2. **Requested serializers were ignored.** `Remote.SendMessage` retained the
   selection, but batching encoded every payload with a zero-valued local ID
   and wrote zero on the envelope. Each delivery now selects its own codec.
   Existing process and watch callers pass `-1`; this resolves to
   `DefaultSerializerID`, while explicit IDs remain explicit. The resolved ID
   accompanies the bytes on the wire. Invalid IDs and codec failures retain the
   existing log-and-skip behavior without corrupting subsequent deliveries.
3. **Reader shutdown had competing channel owners.** `Receive` closed the
   shutdown channel while a manager `Range` callback could already have loaded
   that channel and subsequently send to it. EOF also sent `false` into the
   one-slot channel used by manager shutdown, allowing contention for its slot.
   The reader now unregisters synchronously on every exit and closes a separate
   local completion signal. It never closes the manager's producer channel;
   a shutdown handle loaded before unregistration remains safe. The notifier
   exits on local completion or sends the existing disconnect request.

Protocol field numbers and generated schemas are unchanged. Batch lookup order,
the zero sender sentinel, separate sender/target request IDs, inner headers,
root serialization conversions, JSON unknown-type fallback, activation status
codes and watch termination reasons are preserved.

## CPU work and memory retention

| Boundary | Source-observed work and retention | Assessment and limits |
| --- | --- | --- |
| Outbound batches | Three per-batch lookup maps, corresponding lookup slices, an envelope per encoded delivery, serialized payload bytes, optional header map, and cloned unique sender PIDs. Sender/target lookup keys concatenate address and ID. `Send` serializes the whole gRPC batch. | Work scales with messages and payload size, plus distinct lookup entries. Lookup order and batch size are preserved. No pooling, preallocation policy or additional per-message telemetry was introduced without workload evidence. |
| Codec selection | Protobuf marshals/unmarshals messages; JSON uses protojson, type-registry lookup and new message instances. Unknown JSON types retain their raw JSON in `JSONMessage`; root conversions may allocate their own representation. | The repair adds a scalar ID selection per delivery. An explicitly requested JSON codec can cost more CPU/bytes than the previously incorrect protobuf path; that is restored behavior, not a measured optimization. Default protobuf still uses the same codec. No comparative CPU/allocation result is available. |
| Reader dispatch | Each envelope resolves sender/target PIDs and type, decodes a payload and optionally converts its root representation. A sender with a request ID is cloned; senderless/headerless messages use the existing direct-send path. Other messages allocate a local envelope. | The repair leaves decoding/dispatch work unchanged. New completion signaling allocates one channel per incoming stream, not per message, and removes the reader/manager channel ownership conflict. Retention and contention under large batches remain unmeasured. |
| Pending messages/backpressure | The writer queue defaults to an initial size of 1,000,000 and batches of 1,000. The mailbox supplies no rejection/producer flow-control contract. `PopMany` creates a batch and gRPC `Send` can block the writer. Retry sleeps block that mailbox; system/control messages wait while its invoker is busy. | Initial size is not a proven bound. Payloads, senders and headers can remain reachable while an endpoint is slow or reconnecting. No queue-size or retry-policy change was made without an agreed overflow/delivery contract. The queue implementation belongs to fk52. |
| Connection establishment | gRPC owns transport/background resources; each successful writer adds a receive goroutine. Each incoming reader adds a notifier. Handshake state previously survived errors across retries. | Failed attempts now close their connection before returning. Successful stop/restart closes stream and connection. Reader completion releases registration and wakes its notifier. This removes identified retention paths; leak magnitude and OS socket behavior were not measured. |
| Activation/watch | Activation performs kind lookup and actor spawning, with request futures and status responses. Watchers retain PID sets by local watcher, remove entries on unwatch/termination and fan out address-termination notifications before clearing the map. Endpoint lookup uses per-address lazy initialization. | Cost follows actor creation, outstanding requests, endpoints and watched PID cardinality. Existing status/watch semantics are unchanged. Large watch fanout, concurrent shutdown and network-partition workloads still need runtime evidence. |

The no-core-degradation requirement is assessed but not globally proven. These
changes preserve the normal protobuf batch algorithm, fix the requested wire
format and release attempt-owned resources on error. Source inspection cannot
establish CPU, allocation, throughput or latency equivalence. There is no
before/after numerical performance claim or arbitrary speed threshold.

## Instrumentation and logging

Owned call sites expose useful connection/disconnection counts, serialized and
deserialized message counts, actor-spawn counts and gRPC write duration in
seconds. Attribute construction and metric recording are guarded by
`metricsEnabled`; write timing still obtains timestamps when disabled.
Destination address, message type and kind are potentially workload-dependent
attribute cardinalities. Deserialization is counted before decoding, whereas
serialization is counted after successful encoding: these call sites currently
describe different success/attempt populations. fk61 owns instrument definitions,
units, exporter behavior, cardinality review and the cross-cutting interpretation;
this audit does not claim to have inspected the excluded implementation.

The inspected transport/codec/activation paths create no owned tracing spans;
metric calls use a background context. The header path preserves application
metadata but does not itself establish distributed trace propagation. Coordinate
span/context propagation and disabled-instrumentation overhead with fk61 through
fk50. No new spans or vanity metrics were added.

Lifecycle info logs and connection/read/write/codec error logs are useful for
transport diagnosis; successful message delivery has no per-message info log.
Detailed handshakes and endpoint routing use debug logs. Retrying emits both a
phase-specific error and a retry error; invalid messages can emit an error per
message, including payload values. Failure storms, large payload formatting and
sensitive payload policy merit the fk61 logging review rather than extra logs
here. No log-volume measurement was collected.

## Behavior coverage and test-value decisions

- `TestEndpointWriterConnectionOwnership` exercises actual in-memory gRPC
  connections with deterministic creation/send/receive/invalid-handshake
  failures. It checks gRPC shutdown for each failed attempt, then transports a
  real writer batch after successful retry and exercises stop/restart cleanup.
  Interceptors inject only errors; gRPC owns connection and stream closure.
- The existing sender-middleware mailbox test now covers explicit protobuf,
  explicit JSON and default JSON selection, invalid IDs and codec errors in
  ordered batches. It checks bytes independently using protobuf/protojson,
  matching envelope IDs and preserved headers/PID metadata. This extends the
  existing owning boundary rather than adding duplicate codec round trips.
- `TestEndpointReaderConnectionCleanup` synchronizes EOF, transport error and
  active manager shutdown. It checks peer notification, release of retained
  registrations and safe use of a shutdown handle loaded before reader exit.
- The old reconnect test's 200 ms expected failure did not prove connection
  cleanup, and a fresh ephemeral address did not prove reconnection. Removed
  that timeout assertion and the two forwarding helpers. The replacement waits
  for endpoint termination and verifies real request/reply with a replacement
  server at the same address. Ten-second deadlines bound a hung harness; no
  product speed assertion or sleep-based readiness remains in touched tests.
- Existing serializer tests retain JSON/protobuf round trips, unknown-field
  handling, raw PID JSON, unknown JSON fallback and invalid input/ID/type cases.
  Registration/unknown-kind and status tests remain in place. Root conversions,
  watch fanout and blocked-member negotiation have no new dedicated remote
  regression proof in this change; no coverage claim is inferred from source.

No dedicated transport/serialization performance benchmark was found in the
inspected remote test files. Those behavior tests cannot substitute for a CPU
or allocation profile. Representative future profiling should cover mixed
payload sizes/codecs, unique versus repeated PIDs/headers, slow consumers,
failed handshakes and watch fanout without asserting machine-specific timing.

A live scoped QuickDup scan of `remote/` with the named exclusions scanned 22
production/generated Go files and returned three of eleven candidate families.
The first two were generated protobuf methods; the third was the existing
blocked/unblocked handshake-response pair. They are left intentionally unchanged:
generated output belongs to protoc and negotiation-policy changes are outside
these repairs. The scan excludes tests and is not a claim of duplication-free
source. Reconnect's trivial forwarding helpers were deleted as described above.

## Remaining risks and verification handoff

- Establishment uses a background context with no local handshake deadline;
  a peer that never responds can still hold an attempt and block mailbox
  progress. Retry backoff and admission/backpressure need an explicit delivery
  and cancellation policy before changing them.
- Reader suspension and manager stopped state use plain booleans across runtime
  paths; blocklist snapshot publication also deserves a focused concurrency
  review. These are source-based concurrency concerns, not a demonstrated race
  result from this audit. No race detector or partition/soak experiment ran.
- Native Windows quality integration is present at the newer Build base:
  `make.cmd quality` and Makefile `quality` delegate to `internal/quality`.
  That owner runs root-module short tests with vet. It does not invoke revive
  lint, a race run, full service-dependent tests or nested example modules.
  Investigation's earlier missing-target note is superseded. fk63 owns this
  harness coverage gap; do not report ordinary quality as full lint/all-tests
  coverage. Consul-dependent and other external-service evidence remains
  unexecuted/unknown here.
- Formatting and `git diff --check` are the agent-side hygiene checks. Ordinary
  native `run-quality` targeting review is requested after commit. Its result
  must be read from the verifier; none is claimed by this report.

No `Faktorial Runtime Notes` section was supplied in the task. No architecture
view update or ADR is needed: connection/channel ownership and codec selection
are local fixes within existing remote components, with unchanged component
boundaries, deployment topology and wire schemas. The prevention rule is
`docs/rules/remote-transport-ownership.md`. Cross-cutting instrumentation and
harness findings are coordinated with fk50 for fk61/fk63, not implemented in
their excluded surfaces.
