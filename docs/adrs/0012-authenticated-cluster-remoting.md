# ADR 0012: Authenticate cluster remoting before dispatch

Status: accepted

## Context

The remoting handshake validates only a caller-declared member ID. A caller can
send senderless gossip or forge known-member/local addresses, merging topology
that permanently blocks members. Dynamic PubSub topic, subscription and delivery
targets expose the same admission gap. Sender addresses also carry legitimate
forwarded reply routing, so changing them into connection identity would break
authorized behavior without establishing authentication.

## Decision

Require a shared secret for cluster construction, including clients. Send it in
gRPC metadata and check exactly one value with the standard library's
constant-time comparison before Receive reads any handshake or payload. Keep
authentication separate from logical sender PIDs and membership declarations.
Use the existing gRPC options for TLS and transport credentials. Keep standalone
remoting's existing trusted-network mode separate from cluster construction.

Cluster construction reserves the one remoting extension for its actor system.
Reject duplicate extensions, including attempts to attach cluster actors to a
previously configured insecure standalone endpoint. Snapshot the credential at
extension construction, use it for inbound and outbound traffic, and never
downgrade on invalid configuration. No new dependency or custom cryptographic
protocol is required.

## Consequences

All members and clients share full cluster messaging authority; credentials do
not bind an individual member ID. TLS or an encrypted private network must
protect the bearer token. Existing transport options remain applicable. Mixed
legacy/authenticated groups require a coordinated migration, and rotation
requires recreating endpoints and draining existing streams. External runtimes
must implement equivalent inbound enforcement and outbound metadata support.

Authenticated topology remains trusted, so the existing permanent block policy
and administrative/self-block behavior remain intact. A new consensus system
or blocklist lifecycle redesign is unnecessary for this unauthenticated ingress
repair. See [migration and trust guidance](../security/cluster-remoting.md).

Regression coverage lives at the real gRPC ingress and production dispatch
boundary, with authorized positive payloads and observable state and delivery.
The native verifier runs ordinary quality; no live attack or cross-runtime
security acceptance is claimed by this ADR.
