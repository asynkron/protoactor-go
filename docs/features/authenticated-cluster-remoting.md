# Authenticated cluster remoting

Feature `F22`, reviewed against source on 2027-01-01. Current story:
[F22-US1](user-stories/F22-US1.md). This background customer outcome documents
merged change `4f331343` (#1502). See the [security and migration guide](../security/cluster-remoting.md)
for deployment configuration.

Cluster operators can reject unauthenticated state changes and delivery while
allowing traffic from trusted holders of a shared credential. The observable
signals are `Unauthenticated` on rejected streams, unchanged gossip, permanent
blocks and subscriptions, no PubSub delivery, and successful state changes and
topic/direct delivery for admitted working payloads.

## Configuration and admission

`remote.WithAuthentication(secret)` validates 32–4096 printable non-space ASCII
characters when applied. Generate the secret independently; length checks do
not establish entropy. `Config.ValidateAuthentication` also rejects nil or
missing configuration. `cluster.New` validates before creating cluster services
and constructs the ActorSystem's single remoting extension. A preexisting
endpoint causes a panic; do not construct a second Remote for that system.
`Cluster.StartMember` and `Cluster.StartClient` require that same authenticated
endpoint. Standalone remoting can omit authentication on trusted networks.

`remote.NewRemote` snapshots the credential. `Remote.Start` registers the
bidirectional gRPC `/remote.Remoting/Receive` service. The outbound writer adds
one `protoactor-remoting-token` metadata value from that snapshot independently
of logical senders and message headers. `endpointReader.Receive` checks exactly
one matching token before registering the reader connection, reading the
handshake, decoding batches or dispatching user/system messages. Missing,
incorrect and duplicate credentials return `Unauthenticated`; forged known
member IDs, sender PIDs or local addresses do not bypass admission.

The Go configuration/construction/startup APIs and Receive port are listed in
[backend-entry-points.json](backend-entry-points.json). They reuse `remoting`
and the published cluster-root owner `cluster-round-robin`; that owner name
does not limit the cluster APIs to round-robin selection. There are no HTTP routes.

## Trust, transport and recovery limits

The shared secret grants cluster-wide actor messaging authority. Members and
clients share one trust domain; admission provides neither per-member identity
nor tenant isolation. Caller-supplied member IDs, senders and headers retain
routing semantics. Authorized peers can still publish, subscribe and contribute
topology. Do not give the credential to untrusted clients.

Authentication does not install certificates or encrypt the default plaintext
transport. Use TLS with trusted certificates and hostname verification, or an
encrypted private network; use mTLS when independent transport peer identity is
needed. Keep credentials out of source and logs. See the security guide for
existing server/dial options and external peer requirements.

Upgrade members and clients together or isolate legacy groups. Mismatched
credentials prevent communication without downgrading. Configuration mutation
does not rotate existing endpoints or revoke admitted streams: use fresh
ActorSystems and drain/stop old endpoints. Admission prevents unauthenticated
topology-to-permanent-block poisoning (CWE-306), but does not add consensus or
undo existing permanent blocks. Investigate and recover previously poisoned
deployments separately.

## Source and coverage

The owners are `remote/authentication.go` (validation/admission),
`remote/server.go` (snapshot, endpoint uniqueness and registration),
`remote/endpoint_reader.go` (pre-handshake admission),
`remote/endpoint_writer.go` (outbound credential) and `cluster/cluster.go`
(construction and startup guards).

The story maps four inspected Go declarations. The real-gRPC
`TestClusterRemotingAdmissionProtectsStateAndDelivery` checks rejected state and
delivery effects against admitted working batches using mailbox barriers and
explicit delivery completion. Its deadlines bound hangs, not product speed.
`TestClusterRequiresAuthenticationBeforeCreatingServices` directly covers early
construction and insecure-startup failures. `TestAuthenticationConfigurationFailsClosed`
directly covers credential configuration; `TestAuthenticationCannotBeDisabledByChangingConfiguration`
technically supports the snapshot invariant.

These are source observations, not execution receipts. Production operation,
TLS/mTLS configuration, live rotation and cross-language execution have no
mapped execution evidence. Native manifest validation checks metadata, paths,
joins and ownership; Faktorial's ordinary native quality owns lint and tests.
Existing recovery feature F7 retains send-failure retirement and replacement
delivery; admission does not promise replay or automatic recovery.
