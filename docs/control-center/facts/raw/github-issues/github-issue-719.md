---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-719"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #719 · A child actor could not identify its parent as the sender"
summary: "A user reported that the child of a grain received messages from its parent, but the child’s context returned nil for the sender. Closed on 2023-11-26."
dedupe_key: "asynkron/protoactor-go/github-issues/719"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/719"
evidence_links:
  - {label: "Issue #719 · Sender is nil in the grain actor's child actor", url: "https://github.com/asynkron/protoactor-go/issues/719"}
  - {label: "GitHub Issue #719 · 2022 · record 719", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2022-20261224t135842z.json"}
---

# Issue #719 · A child actor could not identify its parent as the sender

## Observation

A user reported that the child of a grain received messages from its parent, but the child’s context returned nil for the sender. Closed on 2023-11-26.

- Status: closed
- State reason: completed
- Created at: 2022-09-15T10:08:40Z
- Updated at: 2023-11-26T16:46:35Z
- Closed at: 2023-11-26T16:46:35Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/719)
- [Structured observation](github-issue-719.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2022-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/719
- Snapshot observed at: 2026-12-24T13:58:42Z
