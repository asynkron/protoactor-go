# Project roadmap

Updated 2026-12-23. This is a dated view of existing Proto.Actor Go work,
not a delivery schedule. Task states below were refreshed through this project's
Faktorial `get_task` API at 09:16 UTC; linked PR provider status was unavailable.

## Now — 2026-12-23

**Finish the existing actor-correctness deliveries and their acceptance checks.**

- **32-bit process registry safety:** [gh755](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/gh755),
  [issue #755](https://github.com/asynkron/protoactor-go/issues/755),
  [PR #1357](https://github.com/asynkron/protoactor-go/pull/1357).
  The task remains open and waiting in Build after native quality was canceled
  before acceptance. Its scope preserves unsigned bucket reduction
  and adds deterministic high-bit-hash regression coverage. Its latest Build
  update reports a reconciled candidate and requests native quality; executed
  386 coverage remains unobserved. Finish the existing owner's acceptance work
  before treating the reported panic as a completed delivery.
- **Receive-timeout passivation race:** [gh1139](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/gh1139),
  [issue #1139](https://github.com/asynkron/protoactor-go/issues/1139),
  [PR #1354](https://github.com/asynkron/protoactor-go/pull/1354).
  The owning task and issue records now report closed (2026-12-23 09:09 UTC).
  [Merge 5763a04e](https://github.com/asynkron/protoactor-go/commit/5763a04eaa4bd84ceef848bdcb5523535fdf629d)
  is present in this checkout and includes callback-overlap coverage for stale
  timeout suppression and successful rearming, plus the remote-metrics test
  repair. This completes the timeout entry's delivery tracking; the remaining
  Now work is gh755's acceptance, not reopening gh1139.

Why this focus: the existing
[runtime-safety change ca9d9117](https://github.com/asynkron/protoactor-go/commit/ca9d911786325cf24dc2939dfd39a4d4e63c9b68)
already changed registry indexing and receive-timeout ownership. The existing
owners cover both areas; with gh1139 closed, finish gh755's remaining acceptance
work rather than creating a duplicate follow-up. The closure updates the earlier
08:54 UTC open-status snapshot; it does not establish current release readiness.

## Next — 2026-12-23

**Complete the existing [Go-Lean evaluation (fk51)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk51)
when supported example execution becomes available.** The local task remains
open and waiting in Build, with no recorded Build PR. Its evaluation source is
committed at `2b7de31a14d1017859086319815b4c77d40fddf4`, but the required
Go-Lean example trials remain unexecuted: the recorded hold identifies missing
native example-generation/theorem-check execution and unavailable Elan, Lean
and Lake tools. Ordinary quality cannot satisfy that requirement. Preserve the
evaluation's distinction between an abstract behavior model and the mutable,
concurrent actor runtime; this entry does not authorize production adoption.

## Evidence and limits

- No earlier roadmap or formal retrospective was found in the bounded
  investigation of this repository's 25 imported Markdown files and its single
  project Canvas (which contained only a New note). A refreshed Markdown search
  at checkout `48d694c1` also found no roadmap or retrospective. This is a source
  limitation, not proof that no retrospective exists elsewhere.
- Recent Build updates provide limited retrospective evidence:
  [gh755, 2026-12-23 08:07 UTC](https://github.com/asynkron/protoactor-go/issues/755#issuecomment-7984903345)
  reports a service-port conflict repair;
  [gh1139, 08:06 UTC](https://github.com/asynkron/protoactor-go/issues/1139#issuecomment-7984871155)
  reports replacing a remote activation latency assumption with observed actor
  handling. Their [08:45 gh755](https://github.com/asynkron/protoactor-go/issues/755#issuecomment-7985991045)
  and [08:45 gh1139](https://github.com/asynkron/protoactor-go/issues/1139#issuecomment-7985990293)
  updates requested verification after base refreshes. Those implementation
  reports alone do not prove passing results; gh1139's later owning API closure
  and merge provide the delivery evidence recorded above.
- The [repository health evidence synthesis](docs/control-center/facts/synthesized/level-1-health-evidence-limits.json),
  added by [48d694c1](https://github.com/asynkron/protoactor-go/commit/48d694c100ba53d5d1589c87bcee32dcc728e698),
  likewise limits historical quality and partial cleanup observations; it does
  not establish current release readiness.
- This initial roadmap uses only this project's evidence and existing owners.
  No known priority is superseded and no duplicate task is created. Refresh
  owning task and issue records before changing priorities
  or recording completion; commits and PR links alone do not establish either.
