---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-386"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #386 · A snapshot request could leave a reply without a recipient"
summary: "A user reported that a snapshot request during PersistReceive could clear the sender’s address. The next reply then went to dead letters. Closed on 2026-01-16."
dedupe_key: "asynkron/protoactor-go/github-issues/386"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/386"
evidence_links:
  - {label: "Issue #386 · Sender is lost after PersistReceive", url: "https://github.com/asynkron/protoactor-go/issues/386"}
  - {label: "GitHub Issue #386 · 2020 · record 386", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2020-20261224t135842z.json"}
---

# Issue #386 · A snapshot request could leave a reply without a recipient

## Observation

A user reported that a snapshot request during PersistReceive could clear the sender’s address. The next reply then went to dead letters. Closed on 2026-01-16.

- Status: closed
- State reason: completed
- Created at: 2020-06-15T17:37:11Z
- Updated at: 2026-01-16T18:43:32Z
- Closed at: 2026-01-16T18:43:32Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/386)
- [Structured observation](github-issue-386.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/386
- Snapshot observed at: 2026-12-24T13:58:42Z
