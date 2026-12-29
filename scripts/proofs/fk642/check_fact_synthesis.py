"""Check saved quality evidence selection without executing project code."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-1-quality-evidence-selection"
PARENTS = ["quality-20261229t054136z", "quality-20261229t120606z"]
PUBLICATIONS = ["f0410aadb5688086f4ee59ff92357618060cf697", "f700cfaa1e4451c3d310e7f22ff0e46f8d679d06"]
CONTEXT = ["level-1-quality-checkpoint-composition", "level-1-main-quality-stability", "level-1-quality-duration-attribution", "level-2-quality-duration-comparability"]


def require(condition, message):
    """Reject an unsupported saved-data claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Require existing local evidence confined to the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing file: " + path)
    return target


def read(path):
    """Read data without importing repository code."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Validate labeled unique local evidence paths."""
    paths = []
    for entry in item["evidence"]:
        require(entry["path"].startswith(BASE) and bool(entry["label"].strip()), "labeled local citation")
        contained(entry["path"])
        paths.append(entry["path"])
    require(len(paths) == len(set(paths)), "unique citations")
    return paths


def counts(rows, field):
    """Count original receipt values independently of saved aggregates."""
    return {value: sum(row[field] == value for row in rows) for value in sorted({row[field] for row in rows})}


def main():
    """Recompute membership, chronology and revision-specific selections."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(type(fact["level"]) is int and fact["level"] == 1, "level one")
    require(fact["state"] == "synthesized" and fact["kind"] == "comparison", "state/kind")
    require(fact["derived_from"] == PARENTS and "outcome" not in fact, "exact direct inputs; no evaluation")
    for field in ("title", "summary", "component", "body"):
        require(isinstance(fact[field], str) and bool(fact[field].strip()), "nonempty " + field)
    index = {}
    for path in (ROOT / (BASE + "facts")).rglob("*.json"):
        item = read(path.relative_to(ROOT).as_posix())
        if "id" in item:
            index.setdefault(item["id"], []).append(item)
    for path in (ROOT / (BASE + "facts")).rglob("*.md"):
        text = contained(path.relative_to(ROOT).as_posix()).read_text(encoding="utf-8")
        if text.startswith("---\n"):
            for identity in re.findall(r"^id:\s*[\"']?([^\"'\s]+)[\"']?\s*$", text.split("---", 2)[1], re.MULTILINE):
                index.setdefault(identity, []).append({"id": identity})

    def visit(item, active):
        identity = item["id"]
        require(identity not in active and len(index.get(identity, [])) == 1, "unique acyclic identity: " + identity)
        require(item["schema_version"] == "fact.v2" and type(item["level"]) is int, "ancestry schema/level")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct inputs")
        require(not parents if item["level"] == 0 else len(parents) >= 2, "hierarchical input count")
        citations(item)
        for parent_id in parents:
            require(len(index.get(parent_id, [])) == 1, "resolving parent")
            parent = index[parent_id][0]
            require(parent["level"] == item["level"] - 1, "adjacent promotion")
            visit(parent, active + [identity])

    visit(fact, [])
    snapshots = []
    receipts = []
    union = {}
    expected_paths = [BASE + "facts/synthesized/" + identity + ".json" for identity in CONTEXT]
    for identity, publication in zip(PARENTS, PUBLICATIONS):
        raw_path = BASE + "facts/raw/quality/" + identity + ".json"
        receipt_path = BASE + "evidence/quality/" + identity + ".json"
        expected_paths.extend([raw_path, receipt_path])
        raw = read(raw_path)
        receipt = read(receipt_path)
        require(raw["id"] == identity and raw["state"] == "observed" and raw["kind"] == "observation", "raw observation")
        require(citations(raw) == [receipt_path], "original receipt linkage")
        require(receipt["schema_version"] == "quality.v1" and receipt["source"] == "quality", "receipt type")
        rows = receipt["data"]["runs"]
        require(len({row["record_id"] for row in rows}) == len(rows), "unique cohort executions")
        for row in rows:
            require(re.fullmatch(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d+Z", row["finished_at"]) is not None, "UTC finish time")
            require(row["finished_at"] < receipt["observed_at"], "execution before collection")
            require(row["population"] == "main" and row["profile"] == "main-evidence", "same population/profile")
            require(row["record_id"] not in union or union[row["record_id"]] == row, "consistent repeated execution")
            union[row["record_id"]] = row
        longest = max(rows, key=lambda row: row["duration_ms"])
        require(raw["observation"] == {"failed_cases": None, "longest_run_ms": longest["duration_ms"], "longest_run_record_id": longest["record_id"], "observed_at": receipt["observed_at"], "outcomes": counts(rows, "quality_outcome"), "parsed_runs": 0, "run_count": len(rows)}, "raw/receipt aggregates")
        require(all(row["parser_status"] == "unknown" for row in rows) and receipt["data"]["failure_signatures"] == [], "parsing limits")
        snapshots.append({"fact_id": identity, "publication_commit": publication, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "record_ids": sorted(row["record_id"] for row in rows), "quality_outcomes": counts(rows, "quality_outcome")})
        receipts.append(receipt)
    require(set(citations(fact)) == set(expected_paths), "direct inputs, receipts and novelty context")
    rows = sorted(union.values(), key=lambda row: row["finished_at"])
    boundary = receipts[1]["data"]["retained_main_boundary"]
    require(boundary == {key: union[boundary["record_id"]][key] for key in boundary}, "later boundary repeats original execution")
    require(receipts[0]["data"]["retained_main_boundary"]["record_id"] not in union, "earlier boundary outside incremental cohorts")
    by_revision = []
    for revision in sorted({row["revision"] for row in rows}):
        selected = [row for row in rows if row["revision"] == revision]
        passes = [row for row in selected if row["quality_outcome"] == "passed"]
        by_revision.append({"revision": revision, "record_ids_by_finish": [row["record_id"] for row in selected], "latest_execution": selected[-1], "last_pass": passes[-1] if passes else None})
    reversals = [group for group in by_revision if group["latest_execution"]["quality_outcome"] == "quality_evidence_unavailable" and group["last_pass"] is not None]
    require(len(rows) == 16 and len(by_revision) == 15 and len(reversals) == 1, "bounded cohort and source-selection counterexample")
    require(reversals[0]["record_ids_by_finish"] == [13578, 13586] and rows[-1]["record_id"] == 13587, "counterexample chronology")
    require(rows[-1]["revision"] != reversals[0]["revision"], "global pass measures another source")
    require(fact["comparison"] == {"snapshots": snapshots, "record_ids_by_finish": [row["record_id"] for row in rows], "run_count": len(rows), "distinct_revisions": len(by_revision), "execution_states": counts(rows, "state"), "quality_outcomes": counts(rows, "quality_outcome"), "parser_statuses": counts(rows, "parser_status"), "repeated_boundary": boundary, "boundary_additional_executions": 0, "by_revision": by_revision, "global_latest_execution": rows[-1], "unavailable_after_pass_revisions": [group["revision"] for group in reversals]}, "receipt-derived selection comparison")
    print("PASS: fk642 unique adjacent acyclic lineage, citations, receipt aggregates, 16 executions/15 revisions, deduplicated boundary and source-specific chronology")


if __name__ == "__main__":
    main()
