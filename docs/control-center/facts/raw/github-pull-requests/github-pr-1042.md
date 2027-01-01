---
schema_version: "fact.v1"
id: "fact:github-pull-requests:github-pr-1042"
source_type: "github-pull-requests"
provider_id: "github"
kind: "observation"
title: "PR #1042 merged · A cache check for missing actor IDs"
summary: "The PR aimed to skip caching a nil PID when cluster identity lookup returns no actor. It merged into dev on March 22, 2024."
dedupe_key: "asynkron/protoactor-go/github-pull-requests/1042"
state: "raw"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-pull-requests/1042"
evidence_links:
  - {label: "PR #1042 · Skip caching a nil PID after cluster identity lookup", url: "https://github.com/asynkron/protoactor-go/pull/1042"}
  - {label: "GitHub PR #1042 · 2024 · record 1042", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fevidence%2Fgithub-pull-requests%2Fgithub-pull-requests-2024-20261224t135842z.json"}
---

# PR #1042 merged · A cache check for missing actor IDs

## Observation

The PR aimed to skip caching a nil PID when cluster identity lookup returns no actor. It merged into dev on March 22, 2024.

- Status: merged
- Created at: 2024-03-22T02:02:52Z
- Updated at: 2024-03-29T03:47:48Z
- Closed at: 2024-03-22T08:36:28Z
- Merged at: 2024-03-22T08:36:28Z
- Base branch: dev
- Changed files: 1
- Observed at: 2026-12-24T13:58:42Z

## Evidence

- [GitHub record](https://github.com/asynkron/protoactor-go/pull/1042)
- [Structured observation](github-pr-1042.json)
- [Snapshot evidence](../../../evidence/github-pull-requests/github-pull-requests-2024-20261224t135842z.json)

## Source Lineage

- GitHub record: asynkron/protoactor-go/github-pull-requests/1042
- Snapshot observed at: 2026-12-24T13:58:42Z
