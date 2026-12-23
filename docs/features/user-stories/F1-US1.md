# F1-US1: Resolve the provider namespace

Feature: [F1: Kubernetes provider namespace resolution](../kubernetes-namespace.md)

As a cluster operator, I want member and client startup to use an explicitly
configured or discoverable namespace so that pod registration and discovery
target the intended Kubernetes namespace.

Preconditions: a constructed provider with a Kubernetes client and a valid
cluster configuration. Constructor success alone does not resolve the namespace.

1. Optionally pass `WithNamespace` through `New`, `NewWithConfig`, or
   `NewWithClient`.
2. Call `Provider.StartMember` or `Provider.StartClient`.
3. Startup chooses the first nonempty trimmed option, `POD_NAMESPACE`, or
   serviceaccount namespace-file value.
4. Startup stores the resolved namespace before starting its cluster monitor.

Both modes return an error if resolution reaches an unreadable or empty file.
Set a nonempty explicit option or environment value, or repair the mounted
namespace file, then retry startup. Client mode is read-only with respect to pod
registration; it still requires namespace resolution.

The [feature document](../kubernetes-namespace.md) names the source symbols,
constructors, failure boundaries, and evidence limitations. Existing
`TestInit_FailsClosedWithoutNamespace` covers missing-file rejection through
both public startup methods, and `TestInit_ReadsAndTrimsNamespaceFile` covers
file trimming through initialization. Their source was inspected; execution is
pending native quality. Option/environment precedence is source evidence.
