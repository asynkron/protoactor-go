# Project roadmap

Updated 2027-01-02. This is a dated view of existing Proto.Actor Go work,
not a delivery schedule. The baseline task states were refreshed through this project's
Faktorial `get_task` API on 2026-12-24. Historical merge and quality claims below
retain their dated receipt provenance; live linked PR provider status was not
obtained in that refresh. The Dec 25 correction below refreshes only cancellation
priority intent and fk185's owning task state. The Dec 27 correction refreshes
only clock/mailbox groundwork and gh1250's owning task state. The Dec 28 correction
refreshes event assertions, reply metadata, actor-aware analysis, gh1250 and the
listed unresolved local work. The Dec 29 correction refreshes only fk513, fk515,
fk516 and gh1250's owning task states. The Dec 30 correction refreshes only fk668,
fk669, fk649, fk650, fk671 and fk655. The Dec 31 correction refreshes those
local owners plus fk724 and fk726. The Jan 1 correction refreshes fk724, fk726,
fk669, fk649, fk650, fk671 and fk655, and adds the unresolved fk772 owner;
the Jan 2 correction refreshes fk772, fk649 and fk655 and adds the separate
unresolved fk840 incident. Other entries retain their dates.

## Now — 2027-01-02

**Proposed focus: actor lifetime and testing.** The saved Product Info
[canvas](https://protoactor-go.faktorial.ai/projects/protoactor-go/canvases/4c30db76-0156-4284-af79-91098fbd9f50)
overview dated Dec 24 proposes controlling the clock and observing the mailbox,
holding a reply until the replacement actor starts, and fixing stale callbacks.
Its Phase 1 sheet also covers event assertions,
reply metadata and actor-aware analysis. This is a proposed sequence: dates and
owners remain open in the saved proposal. The dated corrections below record
completed individual owners without establishing phase completion.

**Local-work status correction — 2027-01-02.** Owning Faktorial `get_task`
reads on Jan 2 at approximately 06:06 UTC supersede only the Jan 1 classification
of fk772 as unresolved and refresh the following local-work snapshot:

- [Credential rotation (fk772)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk772)
  is closed/done, record updated 2027-01-01 11:59:21 UTC. Its retained comment
  requests operator action without confirming completion; closure does not
  establish credential rotation or verified remediation.
- [Separate credential incident (fk840)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk840)
  remains open in Investigate awaiting operator confirmation of rotation or
  revocation and secure replacement after the Jan 2 exposure. This separate
  incident does not reopen fk772 or establish remediation of the earlier incident.
- [Project-health collection (fk649)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk649)
  remains open in Build, waiting for retry because unrelated checkout edits
  are preserved. This lifecycle record does not establish fresh collection results.
- [Host storage (fk655)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk655)
  remains open awaiting operator-approved C: cleanup. Its retained Dec 29
  low-space finding does not establish current free space or a disk-caused failure.

Product Info remains at revision 59, version
`2b0f3d24-32ca-44be-8109-11f612f9c6ea`, confirmed on Jan 2; its overview,
Phase 1 proposal and Dec 25 cancellation deferral are unchanged. This correction
adds no Now/Next commitment or phase completion and makes no current provider,
release, quality or host-health claim. The Jan 1 snapshot and older corrections
remain below as dated history.

**Local-work status correction — 2027-01-01.** Owning Faktorial `get_task`
reads on Jan 1 at approximately 05:35 UTC supersede the Dec 31 unresolved
classification of these owners:

- [Fact synthesis (fk724)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk724)
  is closed/done, record updated 2026-12-31 04:43:17 UTC, with recorded merge
  `9df38c7f57d5c98f91f22cba90a8b6efeb384d98`.
- [Future synchronous PipeTo repair (fk726)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk726)
  is closed/done, record updated 2026-12-31 05:04:33 UTC, with recorded merge
  `ee7a4a8e54d00404ce13d64c68a06489396ce177`.
- [Quality-runs collection (fk650)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk650)
  is closed/done, record updated 2026-12-31 14:41:27 UTC, with recorded merge
  `97ce440723b8ae2ed27959cacbdab4b52eb4b0d1`.
- [Coverage collection (fk671)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk671)
  is closed/done, record updated 2026-12-31 15:26:01 UTC, with recorded merge
  `26bab45b0acaafd691f8e1e4b573006388bcff5f`.
- [Main analysis failure notice (fk669)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk669)
  is closed, record updated 2026-12-31 13:25:31 UTC. No runtime state is
  available in this task read; notice closure does not establish Main analysis
  recovery or current health.

Unresolved local work remains visible through its existing owners:

- [Project-health collection (fk649)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk649)
  remains open in Build, waiting for retry because unrelated checkout edits
  are preserved. This lifecycle record does not establish fresh collection results.
- [Host storage (fk655)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk655)
  remains open awaiting operator-approved C: cleanup. Its retained Dec 29
  low-space finding does not establish current free space or a disk-caused failure.
- [Credential rotation (fk772)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk772)
  remains open awaiting operator credential rotation and this instance's
  configured-secret update; completion is not recorded.

Recorded closures and merges correct delivery tracking without claiming fresh
execution, current release readiness or live provider PR/issue status. The
Product Info proposal remains at revision 59, version
`2b0f3d24-32ca-44be-8109-11f612f9c6ea`, confirmed on Jan 1; its overview,
Phase 1 sequence and Dec 25 cancellation deferral are unchanged. This status
correction adds no Now/Next commitment or phase completion. The Dec 31 snapshot
and older corrections remain below as dated history.

**Local-work status correction — 2026-12-31.** Owning Faktorial `get_task`
reads on Dec 31 at approximately 04:38 UTC supersede the Dec 30 open
classification of fk668 and refresh the unresolved local-work snapshot:

- [Fact synthesis (fk668)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk668)
  is closed/done, record updated 2026-12-30 03:20:21 UTC, with recorded merge
  `be9ca659a144ed605e1f5fbf8ee2dbc9397f4990`.
- [Newer fact synthesis (fk724)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk724)
  remains open in Review. Native quality is recorded as passed for candidate
  `d4df64c26091ffb38c7f8b931fca6ce6f5819bd7`; this does not establish delivery.
- [Future synchronous PipeTo repair (fk726)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk726)
  remains open in Build with native quality recorded as running. Its committed
  repair report does not establish delivery or passing quality.
- [Main analysis failure notice (fk669)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk669)
  remains open and retains the saved analysis failure for revision
  `9ac5baf46428f00e404ec66c2a390c2b6e586faa`; current runtime health, cause and
  recovery remain unknown from this notice.
- [Project-health collection (fk649)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk649),
  [quality-runs collection (fk650)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk650)
  and [coverage collection (fk671)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk671)
  remain open in Build; these lifecycle records do not establish fresh
  collection results.
- [Host storage (fk655)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk655)
  remains open awaiting operator-approved C: cleanup. Its retained Dec 29
  low-space finding does not establish current free space or a disk-caused failure.

These reads do not load live provider PR status. Recorded closure and merge
provide fk668's delivery-tracking correction without claiming fresh execution
or current release readiness. The newer fact-synthesis occurrence does not
reopen fk668. The saved Product Info proposal and Dec 25 cancellation deferral
remain unchanged; the unresolved owners add no Now/Next commitment or phase
completion. The historical Dec 30 snapshot remains below with its dated evidence.

**Local-work status correction — 2026-12-30.** Owning Faktorial `get_task`
reads on Dec 30 at approximately 03:07 UTC report these existing owners as open:

- [Fact synthesis (fk668)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk668)
  remains in Build with native quality recorded as running. Its committed
  insight and static-proof result do not establish delivery or passing quality;
  live provider PR status is unknown in this read.
- [Main analysis failure notice (fk669)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk669)
  retains a saved CodeGraph/architecture analysis failure for revision
  `9ac5baf46428f00e404ec66c2a390c2b6e586faa`. The notice does not establish
  current runtime health, the failure's cause or recovery.
- [Project-health collection (fk649)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk649),
  [quality-runs collection (fk650)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk650)
  and [coverage collection (fk671)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk671)
  remain unresolved in Build; these lifecycle records do not establish fresh
  collection results.
- [Host storage (fk655)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk655)
  awaits operator-approved C: cleanup. Its retained Dec 29 low-space finding
  does not establish current free space or a disk-caused task failure.

The newer fact-synthesis occurrence and analysis notice update the local-work
picture without reopening fk513 or fk515 or reversing the Dec 29 closures below,
including fk516. The saved Product Info proposal and Dec 25 cancellation
deferral remain unchanged; these unresolved owners add no Now/Next commitment.

**Local-work status correction — 2026-12-29.** Owning Faktorial `get_task`
reads on Dec 29 supersede the Dec 28 snapshot that classified these owners as
unresolved:

- [Fact synthesis (fk513)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk513)
  is closed/done, record updated 2026-12-28 01:54:17 UTC, with recorded merge
  `4e840fd9cb4333f66445db9e7d3aa6e74c81b9c2`.
- [Architecture proposal correction (fk516)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk516)
  is closed/done, record updated 2026-12-28 02:06:04 UTC, with recorded merge
  `c917dc5138db54ea243d2b07cefa965d690ae369`.
- [Main analysis failure notice (fk515)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk515)
  is a closed delivery notice, record updated 2026-12-28 07:34:48 UTC. Its
  closure does not establish Main analysis recovery; no runtime state is retained
  in this task read.

Request-header propagation
[gh1250](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/gh1250)
remains open in the Dec 29 Faktorial task record. These reads do not load live
provider PR/issue status or establish current runtime health or passing quality.
The recorded merges and notice closure do not select a replacement focus or
change the proposed sequence, Dec 25 cancellation deferral or phase acceptance.

**Event assertions, reply metadata and actor-aware analysis completed —
2026-12-28 status correction.** Owning Faktorial `get_task` reads on Dec 28
report these individual capabilities as closed/done:

- [Test-scoped event assertions with subscription cleanup (fk186)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk186),
  recorded merge `e21061ec908c10431f2addf0376186ba52a00dc4`.
- [Opt-in reply headers preserving Future.Result payloads (fk187)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk187),
  recorded merge `047eed569748436ced0dd613c1639c5b042380d7`.
- [Actor-aware analysis of self stop/poison future waits in Receive (fk188)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk188),
  recorded merge `bb6993e50b48a4ef9669bbe13c7aef95f4fcd741`.

These effective lifecycle records supersede wording that treats those three
capabilities as remaining proposal work. Product Info still has the unchanged
overview and Phase 1 proposal at revision 59, version
`2b0f3d24-32ca-44be-8109-11f612f9c6ea`, confirmed on Dec 28. The proposed sequence
and Dec 25 cancellation deferral remain in place. Individual completion does
not declare Phase 1 acceptance, promote Phase 2 or establish release readiness.
These reads do not load live provider PR status or claim fresh execution.
Request-header propagation
[gh1250](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/gh1250)
still reports open in the Dec 28 owning API read and remains independent of the
completed reply metadata API.

**Clock and mailbox groundwork completed — 2026-12-27 status correction.**
Fresh owning Faktorial `get_task` reads on Dec 27 report both
[scheduler clock control and timer registrations (fk182)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk182)
and [TestKit mailbox barriers and assertions (fk183)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk183)
as closed/done, with recorded merges `282e55fd81a77484556ae27cbf3f8c04e0b2e178`
and `8162e13c87ec212b08db56238a86f1fd6e6d958e`, respectively.
This corrects the saved proposal's untouched starting-work wording; the Phase 1
sequence stays a proposal, subject to the Dec 28 correction above and cancellation
deferral below. It does not declare Phase 1 complete, promote Phase 2, establish current release readiness
or claim newly executed acceptance. Live provider PR status was not loaded by
these task reads. Product Info remains at canvas revision 59, version
`2b0f3d24-32ca-44be-8109-11f612f9c6ea`, with the saved overview and Phase 1
proposal unchanged. Related request-header propagation
[gh1250](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/gh1250)
still reports open in the Dec 27 owning API read and remains independent of
the reply metadata API, whose completion is recorded in the Dec 28 correction.

**Actor-lifetime cancellation deferred.** The newer Dec 25
[saved Product Info note](https://protoactor-go.faktorial.ai/projects/protoactor-go/canvases/4c30db76-0156-4284-af79-91098fbd9f50)
describes cancellation as possible future work, with no implementation decided
or planned now. API, restart behavior and effects on custom `actor.Context`
implementations need investigation. This supersedes the Dec 24 proposal's
cancellation priority wording; cancellation is no longer proposed Now work.
Exact evidence: canvas revision 59, version
`2b0f3d24-32ca-44be-8109-11f612f9c6ea`; sticky
`83e7091a-4aa8-4a31-a190-745dcd37db9c`, version
`d12236d4-ce93-4e9a-93b8-634e8dedc1cd`, updated 2026-12-25 10:40:29 UTC.
This planning deferral does not reverse the historical completion below or
establish that the previously implemented API was removed.

- **Actor-instance cancellation — historical completion (2026-12-24):** existing owner
  [fk185](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk185)
  still reports closed/done in the Dec 25 owning API refresh, superseding the
  earlier investigation's open/review snapshot.
  The per-instance context implementation is present in this checkout at
  `6958f018`; that commit alone is not independent delivery or execution evidence.
- **Stale continuation ownership:** existing predecessor
  [fk184](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk184)
  reports closed/done. Its
  [delivery receipt](https://protoactor-go.faktorial.ai/api/logs/fk184/receipt)
  records delivery and canonical quality passing at
  `c01102d5f15521a8297782cbc8716249cc4e53c0`.
- **Related retry-jitter fix:** existing owner
  [fk189](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk189)
  now reports closed/done (record updated 2026-12-24 18:46:35 UTC). The linked
  benchmark-telemetry scope clarification
  [fk213](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk213)
  reports closed (record updated 18:44:48 UTC). Fresh owning `get_task` reads
  confirm both states and a structured answer on fk189 authorizing benchmark
  telemetry repair. These records supersede the earlier open/waiting and
  open/unanswered snapshot, which had only the 14:48 UTC "authorized" comment.
  Recorded closure and authorization do not independently establish delivery,
  provider merge, or passing quality.

The published proposal, with the dated completion corrections and Dec 25
cancellation deferral above, supersedes the completed 2026-12-23 Now snapshot
as the documented focus.
Existing owners are linked rather than replaced or duplicated;
this refresh creates no new commitment. The prior delivery history remains below.

### Completed prior Now focus — 2026-12-23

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
  The earlier investigation imported 25 Markdown documents without finding a
  formal retrospective; its empty Product Info observation is now superseded.
  On 2026-12-24 Product Info revision 56, version
  `c99e3b23-60b8-4e6f-b995-8065fc354682`, contains the five-phase proposal cited
  above: overview element `5a837378-7f46-4dd7-ba19-1d77151a8691` and Phase 1
  element `5d82f4d9-7b41-4ee8-9918-f5b5b9c6babb`. Both saved texts were read for
  this refresh. Their inventory revision 49 is distinct from canvas revision 56.
  Investigation imported 86 Markdown documents without errors and found no formal
  retrospective through filename search and a narrowed document query. This is
  bounded source coverage, not proof that no retrospective exists elsewhere.
- Other local work: sanitized hotspot summaries
  [fk217](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk217)
  now reports closed/done, superseding the investigation's unresolved
  conflict-resolution snapshot. This status refresh does not promote profiling
  into a new Now/Next priority or independently claim provider merge or quality.
- Local-work snapshot superseded — Dec 28 owning `get_task` reads reported
  [fact synthesis (fk513)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk513),
  [Main analysis failure notice (fk515)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk515)
  and [architecture proposal correction (fk516)](https://protoactor-go.faktorial.ai/projects/protoactor-go/tasks/fk516)
  as open. The Dec 29 correction above supersedes that unresolved classification
  with their closed owning lifecycle records, distinguishing recorded merges
  from notice closure. gh1250 remains open in the Dec 29 Faktorial task read;
  no new Now/Next commitment or current runtime/provider/quality claim follows.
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
- This refresh uses only this project's evidence and existing owners.
  Cancellation priority intent is corrected by the Dec 25 note; other priorities
  retain their dated evidence. Historical status wording is superseded and no
  duplicate task or new commitment is created. Refresh
  owning task and issue records before changing priorities
  or recording completion; commits and PR links alone do not establish either.
