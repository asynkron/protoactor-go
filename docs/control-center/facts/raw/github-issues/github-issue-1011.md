---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1011"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1011 · One slow subscriber could delay the next message batch"
summary: "A user reported that when one subscriber was slow, PubSubMemberDeliveryActor could take longer to send the next batch. Closed on 2026-01-16."
dedupe_key: "asynkron/protoactor-go/github-issues/1011"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1011"
evidence_links:
  - {label: "Issue #1011 · subscriber may block PubSubMemberDeliveryActor", url: "https://github.com/asynkron/protoactor-go/issues/1011"}
  - {label: "GitHub Issue #1011 · 2023 · record 1011", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2023-20261224t135842z.json"}
---

# Issue #1011 · One slow subscriber could delay the next message batch

## Observation

A user reported that when one subscriber was slow, PubSubMemberDeliveryActor could take longer to send the next batch. Closed on 2026-01-16.

- Status: closed
- State reason: completed
- Created at: 2023-12-31T07:59:20Z
- Updated at: 2026-01-16T18:42:45Z
- Closed at: 2026-01-16T18:42:45Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1011)
- [Structured observation](github-issue-1011.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2023-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1011
- Snapshot observed at: 2026-12-24T13:58:42Z
