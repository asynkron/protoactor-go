# Kubernetes provider namespace resolution

Feature: `F1`  
Story: [F1-US1](user-stories/F1-US1.md)  
Source reviewed: 2026-12-23 at `5763a04eaa4bd84ceef848bdcb5523535fdf629d`  
Origin: merged Kubernetes provider hardening change `bd223170`

A cluster operator can select the namespace used for Kubernetes pod registration
and discovery. Both member and read-only client startup require a resolved
namespace.

The provider selects the first nonempty value in this order:

1. The value passed to `WithNamespace`, trimmed when the option is applied.
2. `POD_NAMESPACE`, trimmed during startup.
3. The contents of `/var/run/secrets/kubernetes.io/serviceaccount/namespace`,
   trimmed after reading.

A blank or whitespace-only option permits fallback to the environment, and a
blank or whitespace-only environment value permits fallback to the file.
An unreadable, missing, or empty-after-trimming file returns an error. The
provider does not silently select the Kubernetes `default` namespace.
For example, `WithNamespace("  actors  ")` selects `actors` even if the
environment contains a different namespace. Without a nonempty option,
`POD_NAMESPACE="  staging  "` selects `staging` before the file is read.

## API and ownership

`New` loads in-cluster REST configuration, `NewWithConfig` creates a Kubernetes
client from supplied REST configuration, and `NewWithClient` accepts a supplied
`kubernetes.Interface`. All accept `...Option` and ultimately apply those
options in `NewWithClient`. Namespace resolution happens at startup.
Successful construction does not establish a resolved namespace.
Constructors can fail independently
while establishing configuration or the client.

`Provider.StartMember` and `Provider.StartClient` both call `init`, which
calls `resolveNamespaceLocked` before starting the cluster monitor. Namespace
resolution failure therefore returns from either public startup method before
pod registration or watching starts. Client mode skips member registration but
still needs a namespace for watching.

The resolved value is stored on the provider; later resolution uses that stored
nonempty value. Changing `POD_NAMESPACE` after successful initialization is not
a namespace reconfiguration API. Fix an unresolved configuration by supplying
`WithNamespace`, setting `POD_NAMESPACE`, or mounting a readable, nonempty
serviceaccount namespace file, then retry startup. A resolved namespace alone
does not guarantee startup success: other cluster validation and Kubernetes
access requirements still apply.

The default file path is assembled from native filesystem separators; the
slash-form path above describes the in-cluster Kubernetes mount. The slice
introduces no inbound HTTP endpoint.

## Independent evidence

| Claim | Evidence |
| --- | --- |
| Option trimming | [options.go](../../cluster/clusterproviders/k8s/options.go), `WithNamespace` |
| Default file, constructors, precedence and errors | [k8s_provider.go](../../cluster/clusterproviders/k8s/k8s_provider.go), `NewWithClient`, `resolveNamespaceLocked` |
| Both startup modes require resolution | Same source, `StartMember`, `StartClient`, `init` |
| Missing namespace file rejects both modes | [k8s_provider_unit_test.go](../../cluster/clusterproviders/k8s/k8s_provider_unit_test.go), `TestInit_FailsClosedWithoutNamespace` |
| File contents are trimmed | Same test file, `TestInit_ReadsAndTrimsNamespaceFile` |

The tests use fake Kubernetes clients and temporary namespace-file paths. They
are existing test-source evidence, not an execution receipt. They do not
independently exercise every precedence combination, whitespace-only file
failure, or filesystem permission error; those behaviors are source-reviewed.
No new or duplicate tests are needed for this documentation change.

Manifest integrity is a separate structural claim. It cannot establish these
behavioral assertions or a live Kubernetes result. Native quality supplies test
execution evidence for the candidate independently.
