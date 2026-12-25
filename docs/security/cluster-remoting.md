# Authenticated cluster remoting

Cluster members and clients require `remote.WithAuthentication(secret)`.
`cluster.New` validates the credential before registering cluster services and
creates the actor system's one remoting extension. Do not construct a separate
`remote.Remote` for the same actor system. Missing credentials panic with a
configuration error; there is no insecure cluster fallback. Standalone remoting
without a cluster retains its existing trusted-network mode.

```go
remoteConfig := remote.Configure("127.0.0.1", 8080,
    remote.WithAuthentication(os.Getenv("PROTOACTOR_CLUSTER_SECRET")),
)
config := cluster.Configure("orders", provider, lookup, remoteConfig)
member := cluster.New(system, config)
member.StartMember() // StartClient uses the same authentication policy.
```

Provision the same independently generated secret to every member and client,
including clients that only subscribe. Use at least 32 random printable ASCII
characters without spaces (maximum 4096). Length validation does not establish
entropy: do not use a cluster name, password or the public fixture credentials.
Read it from your deployment's secret store, keep it out of Git and logs, and
avoid logging configuration objects. The cluster examples read
`PROTOACTOR_CLUSTER_SECRET` and fail clearly if it is absent or invalid.

## Transport and trust

The credential is a bearer token in the single gRPC request metadata value
`protoactor-remoting-token` on `/remote.Remoting/Receive`. Protect it with TLS
or an encrypted private network. The default standalone gRPC transport remains
plaintext; adding authentication does not install certificates or encrypt the
connection. Plaintext is suitable only on a trusted isolated network such as
the loopback test fixtures. An observer or an impersonated server on an
unprotected network can steal the token and acquire cluster authority.

Existing `remote.WithServerOptions(grpc.Creds(...))`,
`remote.WithDialOptions(grpc.WithTransportCredentials(...))`, credentials bundles,
interceptors, and call options remain supported. Configure TLS with a trusted
server certificate and hostname verification on every peer; use mTLS when the
deployment also needs independently authenticated transport peers. Do not
disable certificate verification. Keep any unrelated per-RPC credential
metadata under a different key; duplicate remoting tokens are rejected.

Admission occurs before reading the handshake, decoding batches, registering a
reader connection or dispatching any user/system message. Missing, incorrect or
duplicate credentials receive `Unauthenticated`, including streams with a
forged known-member handshake or no sender. The outbound writer sends the
endpoint's credential independently of message headers and logical senders.
Credentials are snapshotted when the remoting extension is constructed.

Possession of the shared secret grants cluster-wide actor messaging authority.
Members and clients belong to the same trust domain. This is not per-member
identity, tenant isolation or authorization among secret holders. Member IDs,
handshake addresses, sender PIDs and headers remain caller declarations for
routing and existing membership checks; none substitutes for admission.
Forwarded sender addresses, request IDs and headers keep their existing wire
semantics. A compromised authorized peer can still publish, subscribe and
contribute topology. Do not give the cluster credential to untrusted clients.

## Migration and rotation

Upgrade every peer and cluster client together, or isolate upgraded and legacy
groups during migration. An old peer that does not send the metadata is rejected
even when it advertises a known member ID. Provision credentials before starting
the upgraded members. Use fresh actor systems to recreate endpoints when rotating the secret; existing
streams retain the policy under which they were admitted, so drain/stop all old
endpoints during rotation. A mismatch prevents communication rather than
downgrading authentication.

There is no protobuf schema change. External Proto.Remote implementations must
attach exactly one token value to every outbound Receive stream and enforce an
equivalent inbound boundary before joining the same protected trust domain.
The optional .NET fixture is a loopback interoperability fixture, not a secured
production endpoint. Protect external peers in both directions; configuring only
Go's inbound check does not secure an unauthenticated external listener.

## Topology and coverage

Authenticated admission prevents unauthenticated gossip from reaching the
topology-to-permanent-block path (CWE-306). Intentional administrative blocks,
authenticated gossip, local topology updates and self-block protection keep
their existing behavior. This repair does not introduce consensus or revoke
existing permanent blocks; investigate and recover any previously poisoned
deployment separately.

`cluster/authentication_test.go` exercises real gRPC admission and batch
decoding/dispatch, gossip merge and permanent block effects, subscription state,
topic fanout and direct subscriber delivery. Rejected streams cover absent,
incorrect and duplicate tokens, nil senders and forged member/local addresses.
Authenticated cases demonstrate that these are working payloads, with mailbox
barriers and explicit delivery completion. Existing PubSub client delivery,
gossip convergence, blocklist/handshake and forwarding/metadata tests remain the
owners of their respective contracts. Faktorial's canonical native quality gate
owns lint and test execution; source inspection alone is not a passing receipt.
