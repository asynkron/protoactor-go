# Project roadmap

Updated 2026-12-23. This is a dated view of existing Proto.Actor Go work,
not a delivery schedule. Task states below were refreshed through this project's
Faktorial `get_task` API at 13:09 UTC for Now and 14:53 UTC for Next;
live linked PR provider status was unavailable. Recorded merge and quality
evidence for Next was refreshed through its delivery receipt.

## Now — 2026-12-23

**Existing actor-correctness delivery focus completed in owning records.**

- **32-bit process registry safety:** [gh755](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/gh755),
  [issue #755](https://github.com/asynkron/protoactor-go/issues/755),
  [PR #1357](https://github.com/asynkron/protoactor-go/pull/1357).
  The owning task and issue records report closed (2026-12-23 09:47 UTC), with
  recorded [merge f77e41ac](https://github.com/asynkron/protoactor-go/commit/f77e41accdbab8da90442c726186fdca850a825b).
  This supersedes the 09:16 UTC open/waiting snapshot after canceled quality.
  The delivery preserves unsigned bucket reduction and adds deterministic
  high-bit-hash regression coverage. Closure and the recorded merge complete
  this entry's delivery tracking; executed 386 coverage remains unproven here.
- **Receive-timeout passivation race:** [gh1139](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/gh1139),
  [issue #1139](https://github.com/asynkron/protoactor-go/issues/1139),
  [PR #1354](https://github.com/asynkron/protoactor-go/pull/1354).
  The owning task and issue records now report closed (2026-12-23 09:09 UTC).
  [Merge 5763a04e](https://github.com/asynkron/protoactor-go/commit/5763a04eaa4bd84ceef848bdcb5523535fdf629d)
  is present in this checkout and includes callback-overlap coverage for stale
  timeout suppression and successful rearming, plus the remote-metrics test
  repair. This completes the timeout entry's delivery tracking.

Why this focus: the existing
[runtime-safety change ca9d9117](https://github.com/asynkron/protoactor-go/commit/ca9d911786325cf24dc2939dfd39a4d4e63c9b68)
already changed registry indexing and receive-timeout ownership. The existing
owners cover both areas and now report closed with recorded merges. This
completes the existing Now focus without selecting a replacement commitment or
creating a duplicate follow-up. These closures supersede the earlier open-status
snapshots; they do not establish current release readiness or independently
prove execution results.

## Next — 2026-12-23

**Existing [Go-Lean evaluation (fk51)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk51)
completed in owning records.** At the 14:53 UTC refresh, the task reports
closed/done since 2026-12-23 14:01 UTC. Its
[delivery receipt](https://protoactor-go.faktorial.ai/api/logs/fk51/receipt)
records [PR #1388](https://github.com/asynkron/protoactor-go/pull/1388) merged as
[90f8d4c7](https://github.com/asynkron/protoactor-go/commit/90f8d4c7572f98ab55e61bd704406e4f5d9c6055)
and passing ordinary `run-quality` at
`aba998b0f2f40fc7c2efbe81e73856fe6afffa75`. This supersedes the 13:09 UTC
open/waiting Build and running-quality snapshot, as well as the earlier no-PR
and unsupported-execution-hold wording. Closure, merge and ordinary quality
complete delivery tracking; this receipt does not separately establish the
example or theorem-check outcomes. Ordinary quality alone cannot establish
those results. No replacement priority is selected. Preserve the
evaluation's distinction between an abstract behavior model and the mutable,
concurrent actor runtime; this entry does not authorize production adoption.

## Evidence and limits

- Baseline: the published [fk88 roadmap](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk88),
  [merged as 03ecd031](https://github.com/asynkron/protoactor-go/commit/03ecd031da92fe7bc6ff6d82adcd0d146e3e918c),
  supersedes the older [issue-hosted roadmap #1273](https://github.com/asynkron/protoactor-go/issues/1273)
  dated 2026-01-22. The initial investigation's no-roadmap observation applied
  only to its earlier bounded checkout search, not to all published priorities.
  The later investigation imported 25 Markdown documents without finding a
  formal retrospective; the two saved canvases contained only an empty Product
  Info canvas and a New note. This remains a source limitation, not proof that
  no retrospective exists elsewhere.
- Recent Build updates provide limited retrospective evidence:
  [gh755, 2026-12-23 08:07 UTC](https://github.com/asynkron/protoactor-go/issues/755#issuecomment-7984903345)
  reports a service-port conflict repair;
  [gh1139, 08:06 UTC](https://github.com/asynkron/protoactor-go/issues/1139#issuecomment-7984871155)
  reports replacing a remote activation latency assumption with observed actor
  handling. Their [08:45 gh755](https://github.com/asynkron/protoactor-go/issues/755#issuecomment-7985991045)
  and [08:45 gh1139](https://github.com/asynkron/protoactor-go/issues/1139#issuecomment-7985990293)
  updates requested verification after base refreshes. Those implementation
  reports alone do not prove passing results; the later owning API closures
  and recorded merges provide the delivery-tracking evidence above.
- The [repository health evidence synthesis](docs/control-center/facts/synthesized/level-1-health-evidence-limits.json),
  added by [48d694c1](https://github.com/asynkron/protoactor-go/commit/48d694c100ba53d5d1589c87bcee32dcc728e698),
  likewise limits historical quality and partial cleanup observations; it does
  not establish current release readiness.
- This status refresh uses only this project's evidence and existing owners.
  Historical status wording is superseded; priority intent is retained and no
  duplicate task or new commitment is created. Refresh
  owning task and issue records before changing priorities
  or recording completion; commits and PR links alone do not establish either.
