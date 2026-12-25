# Authenticate transport before actor dispatch

Every network ingress that can reach cluster actors must authenticate before
reading caller-declared identities or dispatching payloads. Treat member IDs,
handshake addresses, logical sender PIDs and message headers as routing data,
not credentials. Preserve forwarding semantics independently of admission.

Cluster member and client configuration must fail closed, and an actor system
must not acquire a second insecure listener alongside its secured endpoint.
Protect all dynamic actor targets through the common ingress owner rather than
maintaining an incomplete list of protected actor names or message types.

Exercise rejected credentials with payloads that succeed for authorized peers.
Observe actual production state and delivery, using explicit completion rather
than sleeps or elapsed-time assertions. See [ADR 0012](../adrs/0012-authenticated-cluster-remoting.md).
