---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-458"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #458 · Cannot send remote message after failing to deliver remote message to remote actor system"
summary: "The report said a sender could no longer reach a restarted actor system after a failed delivery during the outage, though messages still arrived from that system. Closed on 2021-02-26."
dedupe_key: "asynkron/protoactor-go/github-issues/458"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/458"
evidence_links:
  - {label: "Issue #458 · Cannot send remote message after failing to deliver remote message to remote actor system", url: "https://github.com/asynkron/protoactor-go/issues/458"}
  - {label: "GitHub Issue #458 · 2021 · record 458", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2021-20261224t135842z.json"}
---

# Issue #458 · Cannot send remote message after failing to deliver remote message to remote actor system

## Observation

The report said a sender could no longer reach a restarted actor system after a failed delivery during the outage, though messages still arrived from that system. Closed on 2021-02-26.

- Status: closed
- State reason: completed
- Created at: 2021-02-24T13:02:40Z
- Updated at: 2021-02-26T11:05:52Z
- Closed at: 2021-02-26T11:05:52Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/458)
- [Structured observation](github-issue-458.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2021-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/458
- Snapshot observed at: 2026-12-24T13:58:42Z
