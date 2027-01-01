---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1250"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1250 · Should RootContext include configured headers on outgoing requests?"
summary: "A user asked whether RootContext.Request and RequestFuture should copy the configured headers into each outgoing message envelope. The issue was still open on 2026-12-24."
dedupe_key: "asynkron/protoactor-go/github-issues/1250"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1250"
evidence_links:
  - {label: "Issue #1250 · Is it necessary to append headers when using RootContext's Request/RequestFuture?", url: "https://github.com/asynkron/protoactor-go/issues/1250"}
  - {label: "GitHub Issue #1250 · 2025 · record 1250", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2025-20261224t135842z.json"}
---

# Issue #1250 · Should RootContext include configured headers on outgoing requests?

## Observation

A user asked whether RootContext.Request and RequestFuture should copy the configured headers into each outgoing message envelope. The issue was still open on 2026-12-24.

- Status: open
- Created at: 2025-09-19T07:01:02Z
- Updated at: 2025-09-19T07:16:02Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1250)
- [Structured observation](github-issue-1250.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2025-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1250
- Snapshot observed at: 2026-12-24T13:58:42Z
