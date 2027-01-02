# Feature inventory

This is a deliberately bounded inventory covering Kubernetes provider namespace
resolution from merged change `bd223170` and reusable child Props with middleware
propagation from merged change `57e88ae6` and root spawn parent forwarding from
`b87be054` (#1525), and overflow-safe cluster round-robin
selection from merged changes `d4adf57e` and `46943dac`, and envelope-aware
priority scheduling from merged change `94d14608`, and predictable supervision
retries from merged change `5be4d348`, and request envelope preservation for
custom senders from `31adce4b` and ordinary actor requests from `3eba3cfa`
(#1568), and remoting send-failure retirement
and replacement delivery from merged change `30e362a5` (#1490), and singleton
scheduler ownership from merged change `f4bb6eee` (#1510), and TestKit condition
and membership waits from merged changes `040f3d40` (#1499) and `6d2d69ee`
(#1660), and default mailbox
nil user-payload preservation from merged change `5d532026` (#1534), and actor
incarnation resource cleanup from merged change `f99e1576` (#1528), and actor
instance lifetime context from merged change `6958f018`, and envelope-aware
receive-timeout exemption from merged change `77b0cf0d` (#1550), and
actor-instance-owned ReenterAfter continuations from merged change `d744806f`
(#1450), and restart stash envelope preservation from merged change `945d0906`
(#1599), and TestKit message-probe reads and sender tracking from merged change
`f1d140ca` (#1498), and default Prometheus HTTP handler isolation from merged
change `b95f2326` (#1609), and rendezvous combined identity lookup from merged
change `a9fe0104` (#1617), and generated-ID extension registration from merged
change `86d499f3` (#1626), and Future completion publication before synchronous
pipe delivery from merged change `ee7a4a8e` (#1640), and shared guardian
initialization from merged change `307a80cb` (#1633), and authenticated cluster
remoting from merged change `4f331343` (#1502), and inbound remoting codec-error
isolation from merged change `043b607b` (#1489), and dead-letter logging budgets
from merged change `6a3e1710` (#1698). It is not a
list of every Proto.Actor capability.

The owning feature document is [Kubernetes namespace resolution](kubernetes-namespace.md).
Its stable feature identity is `F1`, with story `F1-US1` in the
[story inventory](user-stories/README.md).

| Feature | Document | Current story |
| --- | --- | --- |
| F1 | [Kubernetes namespace resolution](kubernetes-namespace.md) | [F1-US1](user-stories/F1-US1.md) |
| F2 | [Reusable child Props with middleware propagation](middleware-propagation.md) | [F2-US1](user-stories/F2-US1.md) |
| F3 | [Overflow-safe cluster round-robin member selection](cluster-round-robin.md) | [F3-US1](user-stories/F3-US1.md) |
| F4 | [Envelope-aware priority scheduling](envelope-priority.md) | [F4-US1](user-stories/F4-US1.md) |
| F5 | [Predictable supervision retries](supervision-retries.md) | [F5-US1](user-stories/F5-US1.md) |
| F6 | [Request envelope preservation](custom-sender-requests.md) | [F6-US1](user-stories/F6-US1.md) |
| F7 | [Remoting send-failure retirement and replacement delivery](remoting-recovery.md) | [F7-US1](user-stories/F7-US1.md) |
| F8 | [Singleton scheduler ownership across leadership notifications](singleton-scheduler.md) | [F8-US1](user-stories/F8-US1.md) |
| F9 | [TestKit condition and membership waits](testkit-waits.md) | [F9-US1](user-stories/F9-US1.md) |
| F10 | [Default mailbox nil user-payload preservation](mailbox-nil-payloads.md) | [F10-US1](user-stories/F10-US1.md) |
| F11 | [Actor incarnation resource cleanup](actor-incarnation-cleanup.md) | [F11-US1](user-stories/F11-US1.md) |
| F12 | [Actor instance lifetime context](actor-lifetime-context.md) | [F12-US1](user-stories/F12-US1.md) |
| F13 | [Envelope-aware receive-timeout exemption](receive-timeout-exemption.md) | [F13-US1](user-stories/F13-US1.md) |
| F14 | [Actor-instance-owned ReenterAfter continuations](reenter-after.md) | [F14-US1](user-stories/F14-US1.md) |
| F15 | [Restart stash envelope preservation](stash-restart.md) | [F15-US1](user-stories/F15-US1.md) |
| F16 | [TestKit message-probe reads and sender tracking](testkit-message-probe.md) | [F16-US1](user-stories/F16-US1.md) |
| F17 | [Default Prometheus HTTP handler isolation](prometheus-http-isolation.md) | [F17-US1](user-stories/F17-US1.md) |
| F18 | [Rendezvous combined identity lookup](rendezvous-identity.md) | [F18-US1](user-stories/F18-US1.md) |
| F19 | [Generated-ID extension registry](extension-registry.md) | [F19-US1](user-stories/F19-US1.md) |
| F20 | [Future completion publication](future-completion.md) | [F20-US1](user-stories/F20-US1.md) |
| F21 | [Shared guardian initialization](guardian-initialization.md) | [F21-US1](user-stories/F21-US1.md) |
| F22 | [Authenticated cluster remoting](authenticated-cluster-remoting.md) | [F22-US1](user-stories/F22-US1.md) |
| F23 | [Inbound remoting codec-error isolation](remoting-codec-isolation.md) | [F23-US1](user-stories/F23-US1.md) |
| F24 | [Dead-letter logging budget](dead-letter-log-budget.md) | [F24-US1](user-stories/F24-US1.md) |

## Manifest structure

The native `faktorial_workspace_validate_features({})` operation validates these
three files together. Its schema versions are:

| File | Schema |
| --- | --- |
| `features.json` | `docs.features.v2` |
| `user-stories/features.json` | `docs.feature-user-stories.v2` |
| `backend-entry-points.json` | `docs.feature-entry-points.v1` |

The shared inventory has `schema_version`, `generated_from` (this README),
and `features`. Each feature records `name`, `description`, `document`,
`reviewed_against_source` (YYYY-MM-DD), `route_scope`, `routes`,
`code_paths` (objects with `path` and `description`), `slice_refs`, and
`entry_point_refs`.

The backend manifest has `schema_version`, `slices`, and `entry_points`.
A slice declares its `id`, repository-relative `root`, and `module`: an
existing source file within that root. An entry point declares `id`,
`protocol`, `method`, `path`, `profiles`, `owner`, and `source`.
Library entry points use protocol `go`, a slice owner (`kind: slice` and
the slice `id`), and a source `path` plus `symbol`. The reviewed remoting slice
also registers a bidirectional `grpc` Receive port. Neither has HTTP routes.
F17 registers the separate metrics listener's conventional `GET /` scrape
surface. Its direct handler also accepts other paths, independently of the
application's default mux; see the feature page for the exact boundary.

All paths must stay within the repository and refer to existing files or
directories as required by the native schema. Entry point and slice references
must resolve in the backend manifest; story features join this inventory through
their exact `document` path. Empty reference arrays are supported.

## Maintenance and identities

The foundation allocated `F1` and `F1-US1` to Kubernetes namespace resolution.
The middleware propagation review allocated `F2` and `F2-US1` after checking
the current inventory and available all-ref history; the prior records remain.
The round-robin review allocated `F3` and `F3-US1` on 2026-12-24 after checking
the current inventory and available all-ref history, which contained only the
F1 and F2 additions and no removed identities.
The priority scheduling review allocated `F4` and `F4-US1` on 2026-12-24 after
rechecking the current inventory and available all-ref history, which contained
only F1-F3 additions and no F4 or later allocation or removed identities.
The supervision retry review allocated `F5` and `F5-US1` on 2026-12-24 after
rechecking the current inventory and available all-ref history; no F5 or later
allocation or removed identity was found in that bounded review.
The custom-sender request review allocated `F6` and `F6-US1` on 2026-12-25
after rechecking the current inventory and available all-ref history; no F6
or later allocation or removed identity was found in that bounded review.
The 2026-12-28 request review extends F6/F6-US1 to ordinary actor
`Context.Request` from merged change `3eba3cfa`, retaining their IDs and paths.
The remoting recovery review allocated `F7` and `F7-US1` on 2026-12-25 after
rechecking the current inventory and available all-ref history; no F7 or later
allocation or removed identity was found in that bounded review.
The singleton scheduler review allocated `F8` and `F8-US1` on 2026-12-26 after
rechecking the current inventory and available all-ref history; no F8 or later
allocation or removed identity was found in that bounded review.
The TestKit wait review allocated `F9` and `F9-US1` on 2026-12-26 after
rechecking the current inventory and available all-ref history; no F9 or later
allocation or removed identity was found in that bounded review.
The 2027-01-01 review of merged change `6d2d69ee` refreshes F9/F9-US1 for
caller termination before derived-context propagation, retaining IDs and ports.
The nil user-payload review allocated `F10` and `F10-US1` on 2026-12-27 after
rechecking the current inventory and available all-ref documentation history;
no F10 or later allocation or removed identity was found in that bounded review.
The incarnation cleanup review allocated `F11` and `F11-US1` on 2026-12-27 after
rechecking the current inventory and available all-ref documentation history;
no F11 or later allocation or removed identity was found in that bounded review.
The lifetime context review allocated `F12` and `F12-US1` on 2026-12-27 after
rechecking the current inventory and available all-ref documentation history;
no F12 or later allocation or removed identity was found in that bounded review.
The receive-timeout exemption review allocated `F13` and `F13-US1` on
2026-12-28 after rechecking the current inventory and available all-ref
documentation history; no F13 or later allocation or removed identity was found
in that bounded review.
The ReenterAfter review allocated `F14` and `F14-US1` on 2026-12-28 after
rechecking the current inventory and available all-ref documentation history;
no F14 or later allocation or removed identity was found in that bounded review.
The stash restart review allocated `F15` and `F15-US1` on 2026-12-29 after
rechecking the current inventory and available all-ref documentation history;
no F15/F16 allocation or removed identity was found in that bounded review.
The message-probe review allocated `F16` and `F16-US1` on 2026-12-29 after
rechecking the current inventory and available all-ref documentation history;
no F16 identity allocation or removal was found in that bounded review. It reuses
the existing testkit owner and preserves F9 condition/membership waits.
The Prometheus isolation review allocated `F17` and `F17-US1` on 2026-12-30
after rechecking the unchanged investigation checkout and available all-ref
documentation history; no F17 allocation or removal was found in that bounded
review. It reuses the actor-runtime owner and preserves all existing records.
The rendezvous lookup review allocated `F18` and `F18-US1` on 2026-12-30 after
rechecking the current inventory and available all-ref documentation history;
no F18/F19 allocation or removal was found in that bounded review. It reuses
the existing cluster-root owner, whose published ID is cluster-round-robin,
and preserves all existing records.
The extension registry review allocated `F19` and `F19-US1` on 2026-12-30 after
rechecking the current inventory and available all-ref documentation history.
Only earlier unallocated F19 review mentions were found, with no F19 allocation
or removal in that bounded review. It adds the dedicated extensions owner and
preserves all existing records.
The Future completion review allocated `F20` and `F20-US1` on 2026-12-31 after
rechecking the current inventory and available all-ref documentation history;
no F20 allocation or removal was found in that bounded review. It reuses the
actor-runtime owner and preserves F14's separate ReenterAfter contract.
The guardian initialization review allocated `F21` and `F21-US1` on 2026-12-31
after rechecking the current inventory and available all-ref documentation
history; no F21 allocation or removal was found in that bounded review. It
reuses actor-runtime and preserves F2's independent parent-selection contract.
The authenticated cluster remoting review allocated `F22` and `F22-US1` on
2027-01-01 after rechecking the current inventory and available all-ref feature
history; no F22 allocation or removal was found in that bounded review. It
reuses remoting and the published cluster-root owner cluster-round-robin.
The inbound codec-error isolation review allocated `F23` and `F23-US1` on
2027-01-02 after rechecking the checkout and available all-ref feature history;
no F23/F24 allocation or removal was found in that bounded review. It reuses
the existing remoting slice and Receive port without changing published records.
The dead-letter logging review allocated `F24` and `F24-US1` on 2027-01-02
after rechecking the checkout and available all-ref feature history. Only prior
unallocated F24 mentions were found, with no F24/F25 allocation or removal in
that bounded review. It reuses actor-runtime and the published RootContext.Send
port, adding the three reviewed configuration ports without changing prior records.
Keep published IDs stable when renaming prose, moving documentation, or changing
implementation. Never renumber to close gaps, reuse a removed ID, or resurrect a
removed record. Consult Git history before allocating the next unused positive
feature/story number. Preserve backend entry point and slice IDs while their
public API and owner remain the same.

New Go entry-point IDs use `owner:protocol:method:path`, with the source symbol
as method and path. Existing published entry-point IDs retain their identities.

No maintained feature generator was found. Edit only affected records and their
documents, and validate all three manifests with the native operation. That
operation checks metadata, paths, joins, and ownership; it does not prove that
symbols exist, behavior is correct, tests executed, or IDs were never reused.
Review the owning source and classify test references separately. Native quality
execution and acceptance validation belong to Faktorial's verifier.
