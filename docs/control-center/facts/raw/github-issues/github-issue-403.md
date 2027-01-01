---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-403"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #403 · A mailbox limited to ten messages saw 100% CPU usage"
summary: "A user reported that CPU usage reached 100% with a BoundedDropping mailbox configured to hold ten messages. Closed on 2020-11-11."
dedupe_key: "asynkron/protoactor-go/github-issues/403"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/403"
evidence_links:
  - {label: "Issue #403 · mailbox.BoundedDropping 100% CPU usage", url: "https://github.com/asynkron/protoactor-go/issues/403"}
  - {label: "GitHub Issue #403 · 2020 · record 403", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2020-20261224t135842z.json"}
---

# Issue #403 · A mailbox limited to ten messages saw 100% CPU usage

## Observation

A user reported that CPU usage reached 100% with a BoundedDropping mailbox configured to hold ten messages. Closed on 2020-11-11.

- Status: closed
- State reason: completed
- Created at: 2020-10-11T17:22:21Z
- Updated at: 2020-11-11T22:24:24Z
- Closed at: 2020-11-11T22:24:24Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/403)
- [Structured observation](github-issue-403.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/403
- Snapshot observed at: 2026-12-24T13:58:42Z
