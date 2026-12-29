---
schema_version: "fact.v1"
id: "fact:synthesized:github-history-message-metadata-boundaries"
source_type: "synthesized_fact"
provider_id: "control-center/synthesized"
kind: "github_history_summary"
title: "Message metadata raises distinct boundary questions"
summary: "The saved GitHub reports place header propagation, sender reply routing and envelope handling at distinct message boundaries; their different statuses do not establish a common cause or a general resolution."
dedupe_key: "asynkron/protoactor-go/github-history/20261224t135842z/github-history-message-metadata-boundaries"
state: "synthesized"
level: 1
derived_from: [github-issue-1250, github-issue-1325, github-issue-1327, github-pr-1356]
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-history/20261224t135842z/github-history-message-metadata-boundaries"
evidence_links:
  - {label: "Issue #1250: header question", url: "/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-issues%2Fgithub-issue-1250.md"}
  - {label: "Issue #1325: sender routing report", url: "/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-issues%2Fgithub-issue-1325.md"}
  - {label: "Issue #1327: envelope handling report", url: "/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-issues%2Fgithub-issue-1327.md"}
  - {label: "PR #1356: related dev merge", url: "/api/docs/content?path=docs%2Fcontrol-center%2Ffacts%2Fraw%2Fgithub-pull-requests%2Fgithub-pr-1356.md"}
---

# Message metadata raises distinct boundary questions

## Observation

At the **2026-12-24T13:58:42Z** snapshot, three level-0 issue observations concerned how message metadata crossed a boundary:

| Source | Boundary raised by the question or report | Recorded status |
|---|---|---|
| [#1250](../raw/github-issues/github-issue-1250.md) | The question asked whether RootContext.Request and RequestFuture should copy configured headers into outgoing message envelopes. | Open. |
| [#1325](../raw/github-issues/github-issue-1325.md) | The report described failed replies from Go actors to C# peers when the remote reader left sender addresses empty. | Closed as not planned on 2026-10-15; no related PR recorded. |
| [#1327](../raw/github-issues/github-issue-1327.md) | The report described an EndpointWriter type assertion panic when RootContext sender middleware wrapped internal remoteDeliver messages in envelopes. | Closed as completed on 2026-12-23; related [PR #1356](../raw/github-pull-requests/github-pr-1356.md) merged into dev that day. |

The recurring theme is the treatment of information around a message: propagating headers, restoring a reply address, and accepting an envelope around an internal delivery are distinct concerns. This broadens the existing [RootContext comparison](level-1-rootcontext-envelope-issue-contrast.json) with the cross-language sender-routing report. A recorded change for envelope handling cannot by itself answer the header question or establish the outcome of the sender-routing report. The three concerns should remain separate when interpreting this history.

## Evidence limits

This is a level-1 synthesis of the named level-0 observations from one collection process, not independent runtime corroboration. The snapshot omits issue bodies, comment text and patches. It supports a historical theme, not a shared root cause, a proven current defect, or an answer to #1250.

For #1327, the recorded PR relationship is based on a timeline cross reference and PR title; its closure has no commit SHA. PR #1356 records a merge into dev, not proof of a closing commit, a released fix or present runtime correctness. Neither closure as completed nor closure as not planned establishes that all metadata-boundary concerns were resolved.

## Evidence

- [Header question #1250](../raw/github-issues/github-issue-1250.md)
- [Sender routing report #1325](../raw/github-issues/github-issue-1325.md)
- [Envelope handling report #1327](../raw/github-issues/github-issue-1327.md)
- [Related dev merge #1356](../raw/github-pull-requests/github-pr-1356.md)
- [Snapshot scope and collection limits](../../github-history.md)

Each raw fact links to its structured observation and original snapshot evidence.

## Source Lineage

- Snapshot: asynkron/protoactor-go/github-history/20261224t135842z/github-history-message-metadata-boundaries
- Observed at: 2026-12-24T13:58:42Z; no current GitHub status or runtime behavior was checked.
