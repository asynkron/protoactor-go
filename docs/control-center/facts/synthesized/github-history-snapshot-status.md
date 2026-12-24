---
schema_version: "fact.v1"
id: "fact:synthesized:github-history-snapshot-status"
source_type: "synthesized_fact"
provider_id: "control-center/synthesized"
kind: "github_history_summary"
title: "GitHub history snapshot coverage and status"
summary: "The snapshot contains 150 issues and 934 pull requests opened from January 1, 2020 through December 24, 2026 at 13:58:42 UTC."
dedupe_key: "asynkron/protoactor-go/github-history/20261224t135842z/github-history-snapshot-status"
state: "synthesized"
buildable: false
lineage_provider: "github"
lineage_identity: "asynkron/protoactor-go/github-history/20261224t135842z/github-history-snapshot-status"
evidence_links:
  - {label: "Yearly counts and source records", url: "/api/docs/content?path=docs%2Fcontrol-center%2Fgithub-history.md"}
---

# GitHub history snapshot coverage and status

## Observation

The snapshot contains 150 issues and 934 pull requests opened from January 1, 2020 through December 24, 2026 at 13:58:42 UTC.

At collection time, 148 issues were closed and 2 were open. Of the pull requests, 495 were merged, 426 were closed without merging, and 13 were open.

## Evidence

- [Yearly counts and source records](/api/docs/content?path=docs%2Fcontrol-center%2Fgithub-history.md)

## Source Lineage

- Snapshot: asynkron/protoactor-go/github-history/20261224t135842z/github-history-snapshot-status
