---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-377"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #377 · Consul could list a member again during shutdown"
summary: "A user reported that a last-minute update to a member’s expiry time could register it again while it was shutting down. Consul would then mark the member as critical. Closed on 2020-10-07. Related PR #378 merged."
dedupe_key: "asynkron/protoactor-go/github-issues/377"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/377"
evidence_links:
  - {label: "Issue #377 · Consul cluster race-condition: Service re-registration after cluster shutdown", url: "https://github.com/asynkron/protoactor-go/issues/377"}
  - {label: "GitHub Issue #377 · 2020 · record 377", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2020-20261224t135842z.json"}
---

# Issue #377 · Consul could list a member again during shutdown

## Observation

A user reported that a last-minute update to a member’s expiry time could register it again while it was shutting down. Consul would then mark the member as critical. Closed on 2020-10-07. Related PR #378 merged.

- Status: closed
- State reason: completed
- Created at: 2020-02-24T12:11:48Z
- Updated at: 2020-10-07T09:09:56Z
- Closed at: 2020-10-07T09:09:56Z
- Observed at: 2026-12-24T13:58:42Z
- PR [#378](https://github.com/asynkron/protoactor-go/pull/378): referenced merge commit, pr title

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/377)
- [Structured observation](github-issue-377.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2020-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/377
- Snapshot observed at: 2026-12-24T13:58:42Z
