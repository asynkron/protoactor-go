# Feature and story identities

This directory records the stories belonging to the bounded
[feature inventory](../README.md). `F1` owns `F1-US1`; its filename is
`F1-US1.md`. `F2` owns [F2-US1](F2-US1.md), reusable child Props with middleware
propagation with selected root parent forwarding. `F3` owns [F3-US1](F3-US1.md),
cluster round-robin member selection across counter boundaries.
`F4` owns [F4-US1](F4-US1.md), envelope-aware priority
scheduling. `F5` owns [F5-US1](F5-US1.md), predictable supervision retries.
`F6` owns [F6-US1](F6-US1.md), request envelope preservation for ordinary actor
and custom-sender requests.
`F7` owns [F7-US1](F7-US1.md), remoting send-failure retirement and replacement delivery.
`F8` owns [F8-US1](F8-US1.md), singleton scheduler ownership across leadership notifications.
`F9` owns [F9-US1](F9-US1.md), TestKit condition and membership waits.
`F10` owns [F10-US1](F10-US1.md), default mailbox nil user-payload preservation.
`F11` owns [F11-US1](F11-US1.md), actor incarnation resource cleanup.
`F12` owns [F12-US1](F12-US1.md), actor instance lifetime context.
`F13` owns [F13-US1](F13-US1.md), envelope-aware receive-timeout exemption.
`F14` owns [F14-US1](F14-US1.md), actor-instance-owned ReenterAfter continuations.
`F15` owns [F15-US1](F15-US1.md), restart stash envelope preservation.
`F16` owns [F16-US1](F16-US1.md), TestKit message-probe reads and sender tracking.
`F17` owns [F17-US1](F17-US1.md), default Prometheus HTTP handler isolation.
`F18` owns [F18-US1](F18-US1.md), rendezvous combined identity lookup.
`F19` owns [F19-US1](F19-US1.md), generated-ID extension registration and lookup.
`F20` owns [F20-US1](F20-US1.md), Future completion publication before synchronous pipe delivery.
`F21` owns [F21-US1](F21-US1.md), shared guardian initialization under competing cold lookups.
`F22` owns [F22-US1](F22-US1.md), authenticated cluster remoting admission.
`F23` owns [F23-US1](F23-US1.md), inbound remoting codec-error isolation.
`F24` owns [F24-US1](F24-US1.md), dead-letter logging budgets.
Feature IDs use `F` followed by a positive integer.
Story IDs belong to their feature and use a positive `US` suffix.

Keep published feature and story IDs stable. Never renumber or reuse removed
identities; consult history before allocating an unused ID. The initial
inventory has no recovered prior or removed identities and makes no claim to
enumerate the entire repository. F1/F1-US1 are preserved from the foundation;
F2/F2-US1 were allocated after reviewing the current inventory and available
all-ref history. F3/F3-US1 were allocated on 2026-12-24 after rechecking the
current inventory and available all-ref history, which contained only F1/F2
additions and no removed identities.
F4/F4-US1 were allocated on 2026-12-24 after rechecking the current inventory
and available all-ref history, which contained only F1-F3 and no removed IDs.
F5/F5-US1 were allocated on 2026-12-24 after rechecking the current inventory
and available all-ref history; no F5 or later allocation or removed identity
was found in that bounded review.
F6/F6-US1 were allocated on 2026-12-25 after rechecking the current inventory
and available all-ref history; no F6 or later allocation or removed identity
was found in that bounded review.

F7/F7-US1 were allocated on 2026-12-25 after rechecking the current inventory
and available all-ref history; no F7 or later allocation or removed identity
was found in that bounded review.

F8/F8-US1 were allocated on 2026-12-26 after rechecking the current inventory
and available all-ref history; no F8 or later allocation or removed identity
was found in that bounded review.

F9/F9-US1 were allocated on 2026-12-26 after rechecking the current inventory
and available all-ref history; no F9 or later allocation or removed identity
was found in that bounded review.

F10/F10-US1 were allocated on 2026-12-27 after rechecking the current inventory
and available all-ref documentation history; no F10 or later allocation or
removed identity was found in that bounded review.

`features.json` uses `docs.feature-user-stories.v2`. Its top-level fields are
`schema_version`, `generated_from` (`docs/features/features.json`),
`identity_policy`, and `features`. Each feature has `id`, `document`,
`capability`, `user_story_documents`, and `user_stories`. Its document path
joins the shared inventory; each story document filename must match its story ID.

A capability records classification, product role, customer outcome, supported
feature IDs, roles, entry points, runtime owners, principal states, outcome
signals, failure behavior, recovery, current limitations, and background
component relations. A story records its ID, title, role, action, benefit,
status, preconditions, flow, variants, expected outcome, failure behavior,
recovery, source anchors, entry point references, and test references.

Source anchors are repository paths. A test reference names `path`, `name`,
`framework`, `evidence_type`, and `supports`. The current slice references
existing Go test source; it does not assert an executed result. Keep structural
validation, source inspection, test-source coverage and native execution receipts
separate. A passing manifest validator cannot promote any of these evidence
claims.

## Classification and evidence

F24/F24-US1 were allocated on 2027-01-02 after checking the checkout and
available all-ref feature history. Only prior unallocated F24 mentions were
found, with no F24/F25 allocation or removal in that bounded review.
The feature is `background` and the story is `current`.
`TestDeadLetterLogBudget` directly observes captured first-N payloads for
limits one and three, excess suppression and restoration over two virtual-time
periods using `testing/synctest` and locked log snapshots. This is inspected
source, not an execution receipt. Nonpositive configuration, summary counts,
filter/response/event interactions, concurrent traffic and exact wall-clock
reset timing are not proved by this regression.

F23/F23-US1 were allocated on 2027-01-02 after rechecking the inventory and
available all-ref feature history; no F23/F24 allocation or removal was found
in that bounded review. The feature is `background` and the story is `current`.
`TestEndpointReaderContinuesAfterCodecFailure` directly observes valid
before/after process deliveries, order and the later header across five
returned decode/root-conversion failures. The synchronous receiving process
needs no sleeps or timing assumptions.
`TestEndpointReaderRejectsInvalidBatchReferences` technically supports strict
reference rejection with no delivery. These are inspected sources, not
execution receipts. Network stream continuation/termination, a codec failure
followed by an invalid reference, arbitrary serializer panics and live
cross-language behavior have no mapped execution evidence here.

F22/F22-US1 were allocated on 2027-01-01 after rechecking the current inventory
and available all-ref feature history; no F22 allocation or removal was found
in that bounded review. The feature is `background` and the story is `current`.
`TestClusterRemotingAdmissionProtectsStateAndDelivery` directly observes real
gRPC rejection without gossip/block/subscription/delivery effects and successful
authenticated state changes plus topic/direct delivery. Mailbox barriers and
channels synchronize observations; deadlines bound hangs.
`TestClusterRequiresAuthenticationBeforeCreatingServices` directly covers early
failure and startup guards; `TestAuthenticationConfigurationFailsClosed` directly
covers configuration validation. `TestAuthenticationCannotBeDisabledByChangingConfiguration`
technically supports credential snapshotting. These are inspected sources, not
execution receipts. Production security, TLS/mTLS setup, live rotation and
cross-language execution remain outside mapped evidence. Shared-secret authority,
plaintext transport defaults and permanent-block recovery limits are explicit
on the feature page.

F21/F21-US1 were allocated on 2026-12-31 after rechecking the inventory and
available all-ref documentation history; no F21 allocation or removal was found
in that bounded review. The feature is `background` and the story is `current`.
`TestGuardianConcurrentColdLookup` directly observes shared cold/warm PIDs,
completed registration and no orphan guardian processes after channel-controlled
competing misses. `TestGuardianRegistryIsolation` directly observes independent
strategy and ActorSystem process ownership; local PID strings can coincide
across systems. These are inspected sources, not execution or race-detector
receipts. F2 retains parent-selection coverage; later failure/restart routing,
registration-error recovery and concurrent root mutation are outside mapped
behavioral evidence.

F20/F20-US1 were allocated on 2026-12-31 after rechecking the inventory and
available all-ref documentation history; no F20 allocation or removal was found
in that bounded review. The feature is `background` and the story is `current`.
`TestFuture_PipeTo_SynchronousRecipientReadsSource` directly observes pending
and late payload/dead-letter delivery through real synchronized actors whose
recipients read the source with Result and Wait. Its deadline only bounds a hang.
`TestFuture_PipeTo_TimeoutSendsError` directly observes timeout delivery through
a recipient channel, independently of Wait. These are inspected sources, not
execution receipts. Callback completion, competing replies, metadata, metrics,
remote transport and global recipient ordering remain outside mapped evidence.
Result and Wait establish result availability, not recipient/callback completion.

F19/F19-US1 were allocated on 2026-12-30 after rechecking the inventory and
available all-ref documentation history; only earlier unallocated F19 review
mentions were found, with no allocation or removal in that bounded review.
The feature is `background` and the story is `current`.
`TestExtensionsGeneratedIDsBeyondFormerCapacity` directly covers 105 generated
IDs, instance identity, nil miss, replacement and collection isolation.
`TestExtensionsConcurrentRegistrationAndLookup` directly covers synchronized
concurrent registry access with IDs allocated before workers start.
`TestExtensionsIDCallbackCanReadRegistry` technically supports ID callback
reentrant lookup outside the write lock. These are inspected sources, not
execution or race-detector receipts. Actor-system integration, concurrent ID
allocation and allocator wraparound remain unmapped; no-copy and mutable-content
limits are source-reviewed constraints.

F18/F18-US1 were allocated on 2026-12-30 after checking the inventory and
available all-ref documentation history; no F18/F19 allocation or removal was
found in that bounded review. The feature is `background` and the story is
`current`. `TestRendezvousGetByIdentity` is direct evidence for literal
address/sentinel outcomes in both modes with empty and one-host membership,
including delimiter-free inputs and delimiter-present empty components.
`TestDotNetRendezvousPlacement` is technical evidence for fixed placement and
multi-host combined-versus-structured suffix forwarding; that equivalence is
not independent proof of the complete hash algorithm. These are inspected Go
sources, not execution receipts. Live activation, transport, concurrency and
cross-language execution remain outside mapped evidence.

F17/F17-US1 were allocated on 2026-12-30 after rechecking the unchanged
investigation checkout and available all-ref documentation history; no F17
allocation or removal was found in that bounded review. The feature is
`background` and the story is `current`. `TestDefaultPrometheusHTTPIsolation`
directly observes unchanged application default-mux responses and scrape output
without application content at `/` and `/application-only`, plus the explicit
server address and global meter-provider installation. It uses in-memory requests
against production handler construction, not a live listener. This is inspected
source, not an execution receipt. Default/first-port selection, eager option
timing and MetricsEnabled gating are source-reviewed; live binding/readiness,
actor metric emission, startup failures and shutdown have no mapped behavioral
execution evidence.

F16/F16-US1 were allocated on 2026-12-29 after checking the inventory and
available all-ref documentation history; no prior allocation or removal was
found in that bounded review. The feature is `background` and the story is
`current`. Four direct TestProbe declarations cover startup capture, one-entry
checks, fishing, sender tracking and silence diagnostics. One technical mailbox
barrier declaration distinguishes processed traffic from unread probe entries.
These are inspected sources, not execution receipts. Capacity, pre-start panic,
default duration, timeout sender preservation, silence-failure consumption and
the type-only fishing wrapper remain source-reviewed only; forwarding helpers,
EventProbe and concurrency are outside mapped coverage.

F15/F15-US1 were allocated on 2026-12-29 after rechecking the current inventory
and available all-ref documentation history; no F15/F16 allocation or removed
identity was found in that bounded review. The feature is `background` and the
story is `current`. `TestStash_RestartPreservesMessageContext` directly observes
nil/raw/request LIFO replay after replacement Started, retained sender/header
and Respond routing through manually driven real mailboxes, both directly and
with pass-through receiver middleware. This is inspected source, not an execution
receipt. Reference mutation isolation, arbitrary middleware changes, replay-time
failures, remote delivery and persistence remain outside mapped coverage.

F14/F14-US1 were allocated on 2026-12-28 after rechecking the current inventory
and available all-ref documentation history; no F14 or later allocation or
removed identity was found in that bounded review. The feature is `background`
and the story is `current`. The seven mapped `TestReenterAfter*` declarations
directly observe later mailbox execution with original message/sender/headers,
occupied-mailbox ordering, stale callback rejection across restart, stop, PID
reuse and child-blocked teardown, and fresh replacement registrations. They use
handshakes, mailbox barriers and a manual clock; deadlines bound hangs. This is
inspected source, not an execution receipt. Custom futures, callback errors/panics,
concurrent caller mutation and remote transport remain outside mapped coverage;
captured-reference and future-cancellation limits are explicit on the feature page.

F13/F13-US1 were allocated on 2026-12-28 after rechecking the current inventory
and available all-ref documentation history; no F13 or later allocation or
removed identity was found in that bounded review. The feature is `background`
and the story is `current`.
`TestReceiveTimeout_ExpiredCallbackOverlapsMessage` directly observes marked
raw/envelope/future delivery and metadata, pending-timeout preservation,
stale-tick rejection after reset/cancel/rearm and once-only delivery. Channels
and FIFO barriers synchronize the real actor mailbox and paused timer callback.
This is inspected Go source, not an execution receipt. Sub-millisecond disabling
is source-reviewed only; nested envelopes, remote transport, arbitrary middleware
mutation and periodic timing guarantees remain outside mapped coverage.

F12/F12-US1 were allocated on 2026-12-27 after rechecking the current inventory
and available all-ref documentation history; no F12 or later allocation or
removed identity was found in that bounded review. The feature is `background`
and the story is `current`. The four mapped `TestLifetimeContext*` declarations
directly observe stop/Poison ordering, same-PID replacement, cancellation before
child shutdown and the unsupported-context fallback. `ExampleLifetimeContext`
demonstrates worker exit. These are inspected Go sources, not execution receipts.
Worker joining, resume supervision, derived contexts and arbitrary custom
decorators remain outside the mapped behavioral coverage.

F11/F11-US1 were allocated on 2026-12-27 after rechecking the current inventory
and available all-ref documentation history; no F11 or later allocation or
removed identity was found in that bounded review. The feature is `background`
and the story is `current`. The three mapped `TestActorCleanup*` declarations
use actual mailboxes with controlled dispatch to observe cleanup ordering,
replacement and failure termination. These are inspected sources, not execution
receipts. Concurrency, blocking cleanup and external-resource effects remain gaps.

The nil user-payload feature is `background` and F10-US1 is `current`.
`TestMailboxNilPayloadProgress` directly observes invoker and observer values,
batch/envelope preservation, zero queue counts and later-post progress across six
default mailbox producers with controlled dispatch. This is inspected source,
not an execution receipt. Actor delivery, concurrency, remote transport,
full-capacity dropping and nil system messages remain outside mapped coverage.

The TestKit wait feature is `background` and F9-US1 is `current`. The six
mapped `TestAwaitCondition*` declarations and `TestExpectMemberToExist` directly
observe helper outcomes, context causes, diagnostics and requested-ID lookup.
The 2027-01-01 review of `6d2d69ee` preserves F9/F9-US1 and maps
`TestAwaitConditionTerminalDuringMatch`: both caller causes override a match
while derived cancellation is gated, retaining default/custom diagnostics.
Readiness/cancellation cases use explicit synchronization; timeouts have no
elapsed-speed assertions. This is inspected source, not an execution receipt.
The controlled membership map does not prove live cluster convergence. Blocking
callbacks, Background wrappers and the membership cancellation gap remain
explicit on the feature page.

The schema values below were supplied in the accepted fk91 operator answer,
verified there against Faktorial `27290f77eb`,
`docs/features/README.md` lines 3–7,
`docs/features/user-stories/README.md` lines 12–29, and
`docs/automation/tasks/persistent-feature-refinement.md` lines 197–202.

| Field | Permitted values and meaning |
| --- | --- |
| `capability.classification` | `ui`: standalone user-interface behavior; `background`: services or programmatic behavior with no standalone UI; `hybrid`: both |
| `user_stories[].status` | `current`: cited implementation already supports the behavior; `intended`: a documented target; omit removed behavior |
| `test_references[].evidence_type` | `direct`: exercises an observable story step or outcome; `technical`: an internal invariant supporting the story |

Use an empty `test_references` array for an unmapped gap. A Go test reference
must use framework `go`, a repository-relative path, the exact declaration name,
an evidence type, and nonempty `supports` text. Cite only inspected tests.
Evidence type describes the relationship to the story, not whether a test ran.

The singleton scheduler feature is `background` and F8-US1 is `current`.
`TestSingletonSchedulerRoleNotifications` directly observes real actor lifecycle
events and PIDs for both etcd and ZooKeeper schedulers under synchronized
dispatch. It covers empty/repeated notifications, passive late registration,
pending-only startup, demotion and reacquisition. This is inspected source,
not an execution receipt. Live elections, provider listener/shutdown wiring,
concurrency and asynchronous termination overlap remain outside mapped coverage.

The namespace provider is `background` and its implemented story is `current`.
`TestInit_FailsClosedWithoutNamespace` is direct evidence because it calls both
public startup methods and observes namespace errors.
`TestInit_ReadsAndTrimsNamespaceFile` is technical evidence because it calls
internal initialization and inspects the stored namespace.

The middleware propagation feature is also `background` and its story is
`current`. `TestPropagator_SharedPropsDoesNotAmplify` directly observes child
replies, callback amplification and plain-root reuse. `TestPropagator_EmptyFastPath`
directly observes replies with an empty propagator. These references describe
inspected test source, not executed results. `TestRootSpawnPreservesPropsGuardian`,
`TestRootSpawnMiddlewareUsesCopiedRoot` and `TestRootSpawnMiddlewareCanReplaceParent`
in `actor/root_context_test.go` directly observe the selected parent through
synchronous `WithOnInit` callbacks. These cover Props guardian precedence, copied
roots and deliberate parent substitution; later failure/restart behavior and
propagator-specific end-to-end guardian behavior remain gaps on the feature page.

The round-robin feature is `background` and F3-US1 is `current`.
`TestSimpleRoundRobinSelection` directly checks returned addresses for empty,
single-member, ordinary rotation, signed/unsigned 32-bit boundary and uint64-wrap
cases. Its literal expectations include address repetition at wrap. This is
test-source evidence, not an execution receipt; concurrent membership mutation
and end-to-end activation remain outside the mapped coverage.

The priority scheduling feature is `background` and F4-US1 is `current`.
`TestPriorityQueueOrdering` directly checks literal dequeue order, default and
clamped priorities, FIFO within priorities, and original envelope identity,
payload, sender and headers for both Goring and MPSC backends. This is inspected
test source, not an execution receipt. Mailbox registration is source-reviewed;
actor delivery, concurrent scheduling and fairness remain outside mapped coverage.

The supervision retry feature is `background` and F5-US1 is `current`. The four
mapped `TestExponentialBackoffStrategy_*` declarations directly observe child
restart requests with a controlled clock, covering progression, inactivity,
pending failures and duration bounds. These are inspected test sources, not
execution receipts. Real timers, end-to-end actor recovery, concurrent failures
and random-distribution statistics remain outside mapped coverage.

The request envelope feature is `background` and F6-US1 is `current`.
The 2026-12-28 review of merged change `3eba3cfa` extends the existing identities
to ordinary actor `Context.Request` and registers its public port.
`TestRequest_Delivery` directly observes real root and actor custom-sender plus
actor-self delivery, reply routing to the selected nonnil sender, explicit nil
override and header isolation through sender middleware. Ordinary actor replies
reach the requesting actor; `RootContext.Request` is outside this sender-selection
contract. This is inspected test source, not an execution receipt. Remote
transport and concurrent caller mutation remain outside mapped coverage;
shallow envelope limits are recorded on the feature page.

The remoting recovery feature is `background` and F7-US1 is `current`.
`TestEndpointSendFailureRetiresOwnerAndReconnects` directly observes transport
closure, watch termination, failed-request timeout, later replacement replies,
stale-event survival and no replay of the injected failed batch. It controls
send/receive ordering while using real gRPC and actor owners. This is inspected
test source, not an execution receipt. Arbitrary network-fault ordering,
cross-language interoperability and cluster failover remain outside mapped coverage.
