# Control Center facts

Keep original observations, evidence receipts and collector checkpoints intact
when synthesizing facts. Level 0 contains source data. Higher levels measure
abstraction depth. Each synthesis must draw a new conclusion from at least two
distinct direct inputs one level below it. List those exact IDs in
`derived_from`. Keep supporting evidence separate. Stop when the inputs
support no further insight.

Write each synthesis as `facts/synthesized/level-<n>-<subject>.json`. Use the
filename stem as `id`, `schema_version` of `fact.v2`, `state` of `synthesized`,
a positive integer `level`, a `component` and a `kind` of `comparison` or
`synthesis`. Give the finding a short `title` and write each field for a reader
who has not seen the investigation.

- `summary` states what the sources establish and the scope of the observation.
- `why` explains a consequence for a specific decision or person.
- `how` gives a concrete next check or explains how the evidence settles the question.
- `body` connects the evidence to the conclusion, including contrary evidence,
  shared sources, uncertainty and limits.

Run `python3 -I -S scripts/proofs/check_synthesis_format.py` from the repository
root. Also check the direct inputs, levels and claims against the original
records in the task's evidence proof. One invalid synthesis blocks publication
for every collector that validates this graph.
