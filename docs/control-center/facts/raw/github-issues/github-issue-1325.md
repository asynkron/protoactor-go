---
schema_version: "fact.v1"
id: "fact:github-issues:github-issue-1325"
source_type: "github-issues"
provider_id: "github"
kind: "observation"
title: "Issue #1325 · remote: empty sender addresses from C# peers are never restored, breaking cross-language reply routing"
summary: "The report described how Go actors failed to route replies to C# peers when the remote reader left sender addresses empty. Closed as not planned on 2026-10-15."
dedupe_key: "asynkron/protoactor-go/github-issues/1325"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-issues/1325"
evidence_links:
  - {label: "Issue #1325 · remote: empty sender addresses from C# peers are never restored, breaking cross-language reply routing", url: "https://github.com/asynkron/protoactor-go/issues/1325"}
  - {label: "GitHub Issue #1325 · 2026 · record 1325", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-issues%2Fgithub-issues-2026-20261224t135842z.json"}
---

# Issue #1325 · remote: empty sender addresses from C# peers are never restored, breaking cross-language reply routing

## Observation

The report described how Go actors failed to route replies to C# peers when the remote reader left sender addresses empty. Closed as not planned on 2026-10-15.

- Status: closed
- State reason: not_planned
- Created at: 2026-04-14T23:51:13Z
- Updated at: 2026-10-15T17:34:06Z
- Closed at: 2026-10-15T17:34:06Z
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/issues/1325)
- [Structured observation](github-issue-1325.json)
- [Snapshot evidence](../../../evidence/github-issues/github-issues-2026-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-issues/1325
- Snapshot observed at: 2026-12-24T13:58:42Z
