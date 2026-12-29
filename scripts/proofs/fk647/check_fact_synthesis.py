"""Validate saved evidence continuity and lineage without executing project code."""

import json
from pathlib import Path
import re

ROOT = Path(__file__).resolve().parents[3]
BASE = "docs/control-center/"
IDENTITY = "level-2-quality-evidence-continuity"
PARENTS = ["level-1-quality-checkpoint-composition", "level-1-quality-evidence-selection"]
OBSERVATIONS = ["quality-20261228t231142z", "quality-20261229t054136z", "quality-20261229t120606z"]
PUBLICATIONS = ["5394dcf4bb1ecbd81764e3f732114ace3c1a9aff", "f0410aadb5688086f4ee59ff92357618060cf697", "f700cfaa1e4451c3d310e7f22ff0e46f8d679d06"]
CONTEXT = ["level-2-quality-duration-comparability", "level-2-shared-quality-lineage", "level-1-main-quality-stability"]


def require(condition, message):
    """Reject an unsupported saved-data claim."""
    if not condition:
        raise SystemExit("FAIL: " + message)


def contained(path):
    """Resolve existing data within the checkout."""
    target = (ROOT / path).resolve()
    require(ROOT in target.parents and target.is_file(), "contained existing file: " + path)
    return target


def read(path):
    """Read JSON as data, without repository imports."""
    return json.loads(contained(path).read_text(encoding="utf-8"))


def citations(item):
    """Check unique labeled local evidence references."""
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


def timestamp(value):
    """Order retained UTC timestamps without losing fractional precision."""
    match = re.fullmatch(r"(\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d)\.(\d{1,9})Z", value)
    require(match is not None, "UTC timestamp")
    return match.group(1), match.group(2).ljust(9, "0")


def main():
    """Recompute lineage, receipt accounting, recovery and source chronology."""
    fact = read(BASE + "facts/synthesized/" + IDENTITY + ".json")
    require(fact["id"] == IDENTITY and fact["schema_version"] == "fact.v2", "identity/schema")
    require(type(fact["level"]) is int and fact["level"] == 2, "level two")
    require(fact["state"] == "synthesized" and fact["kind"] == "synthesis", "state/kind")
    require(fact["derived_from"] == PARENTS and "outcome" not in fact, "exact direct parents; no evaluation")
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
        require(item["schema_version"] == "fact.v2" and type(item["level"]) is int and item["level"] >= 0, "ancestry schema/level")
        parents = item.get("derived_from", [])
        require(len(parents) == len(set(parents)), "unique direct inputs")
        require(not parents if item["level"] == 0 else len(parents) >= 2, "hierarchical input count")
        paths = citations(item)
        leaves = set()
        for parent_id in parents:
            require(len(index.get(parent_id, [])) == 1, "resolving parent")
            parent = index[parent_id][0]
            require(parent["level"] == item["level"] - 1, "adjacent promotion")
            require(BASE + ("facts/raw/quality/" if parent["level"] == 0 else "facts/synthesized/") + parent_id + ".json" in paths, "cited direct parent")
            leaves.update(visit(parent, active + [identity]))
        return leaves if parents else {identity}

    require(visit(fact, []) == set(OBSERVATIONS), "exact original observations")
    parent_leaves = [visit(index[identity][0], []) for identity in PARENTS]
    require(parent_leaves == [set(OBSERVATIONS[:2]), set(OBSERVATIONS[1:])], "direct parent ancestry")
    shared = sorted(parent_leaves[0] & parent_leaves[1])
    expected_paths = [BASE + "facts/synthesized/" + identity + ".json" for identity in PARENTS + CONTEXT]
    cohorts = []
    receipts = []
    union = {}
    membership = {}
    for identity, publication in zip(OBSERVATIONS, PUBLICATIONS):
        raw_path = BASE + "facts/raw/quality/" + identity + ".json"
        receipt_path = BASE + "evidence/quality/" + identity + ".json"
        expected_paths.extend([raw_path, receipt_path])
        raw = read(raw_path)
        receipt = read(receipt_path)
        require(raw["id"] == identity and raw["state"] == "observed" and raw["kind"] == "observation" and raw["source_type"] == "quality", "raw observation")
        require(citations(raw) == [receipt_path], "original receipt linkage")
        require(receipt["schema_version"] == "quality.v1" and receipt["source"] == "quality", "receipt type")
        rows = sorted(receipt["data"]["runs"], key=lambda row: timestamp(row["finished_at"]))
        require(len({row["record_id"] for row in rows}) == len(rows), "unique cohort executions")
        for row in rows:
            require(timestamp(row["finished_at"]) < timestamp(receipt["observed_at"]), "execution before collection")
            require(row["record_id"] not in union or union[row["record_id"]] == row, "consistent repeated execution")
            union[row["record_id"]] = row
        membership[identity] = {row["record_id"] for row in rows}
        longest = max(rows, key=lambda row: row["duration_ms"])
        require(raw["observation"] == {"failed_cases": None, "longest_run_ms": longest["duration_ms"], "longest_run_record_id": longest["record_id"], "observed_at": receipt["observed_at"], "outcomes": counts(rows, "quality_outcome"), "parsed_runs": 0, "run_count": len(rows)}, "raw/receipt aggregates")
        require(all(row["parser_status"] == "unknown" for row in rows) and receipt["data"]["failure_signatures"] == [], "parsing limits")
        cohorts.append({"fact_id": identity, "publication_commit": publication, "observed_at": receipt["observed_at"], "query": receipt["query"], "limitations": receipt["limitations"], "record_ids_by_finish": [row["record_id"] for row in rows], "quality_outcomes": counts(rows, "quality_outcome"), "retained_main_boundary": receipt["data"]["retained_main_boundary"]})
        receipts.append(receipt)
    require(set(citations(fact)) == set(expected_paths), "direct parents, original inputs/receipts and novelty context")
    require(all(timestamp(receipts[i]["observed_at"]) < timestamp(receipts[i + 1]["observed_at"]) for i in range(2)), "collection chronology")
    rows = sorted(union.values(), key=lambda row: timestamp(row["finished_at"]))
    boundaries = [receipt["data"]["retained_main_boundary"] for receipt in receipts]
    require(boundaries[0]["record_id"] not in union, "earliest boundary outside incremental union")
    for boundary in boundaries[1:]:
        require(boundary == {key: union[boundary["record_id"]][key] for key in boundary}, "boundary repeats original execution")
    require([boundary["record_id"] for boundary in boundaries] == [13470, 13512, 13557], "boundary identities")
    recovery = receipts[1]["query"]["checkpoint_recovery"]
    require(recovery == {"missing_record_id": 13518, "overlap_record_id": 13512}, "recorded recovery")
    require(recovery["missing_record_id"] in membership[OBSERVATIONS[0]] and recovery["missing_record_id"] not in membership[OBSERVATIONS[1]] | membership[OBSERVATIONS[2]], "historical missing execution preserved")
    require(recovery["overlap_record_id"] == boundaries[1]["record_id"], "overlap linkage")
    missing = union[recovery["missing_record_id"]]
    require(missing["quality_outcome"] == "passed" and missing["population"] == "task" and missing["profile"] == "run-quality", "missing record retains historical pass")
    strata = []
    for population, profile in sorted({(row["population"], row["profile"]) for row in rows}):
        selected = [row for row in rows if (row["population"], row["profile"]) == (population, profile)]
        strata.append({"population": population, "profile": profile, "record_ids_by_finish": [row["record_id"] for row in selected], "quality_outcomes": counts(selected, "quality_outcome")})
    examples = []
    for revision in sorted({row["revision"] for row in rows if row["quality_outcome"] == "quality_evidence_unavailable"}):
        selected = [row for row in rows if row["revision"] == revision]
        require(all(row["population"] == "main" and row["profile"] == "main-evidence" for row in selected), "same source/population/profile examples")
        passes = [row for row in selected if row["quality_outcome"] == "passed"]
        examples.append({"revision": revision, "record_ids_by_finish": [row["record_id"] for row in selected], "latest_execution": selected[-1], "last_pass": passes[-1] if passes else None})
    require([item["record_ids_by_finish"] for item in examples] == [[13490, 13491], [13578, 13586]], "opposite availability chronology examples")
    require([union[record_id]["quality_outcome"] for record_id in (13490, 13491, 13578, 13586)] == ["quality_evidence_unavailable", "passed", "passed", "quality_evidence_unavailable"], "saved outcome ordering")
    require(rows[-1]["record_id"] == 13587 and rows[-1]["quality_outcome"] == "passed" and rows[-1]["revision"] != union[13586]["revision"], "newer pass at another source")
    require(len(rows) == 27 and counts(rows, "quality_outcome") == {"passed": 25, "quality_evidence_unavailable": 2}, "bounded union outcomes")
    parent_runs = [set().union(*(membership[identity] for identity in leaves)) for leaves in parent_leaves]
    require(len(parent_runs[0] & parent_runs[1]) == 9, "shared executions counted once")
    require(fact["comparison"] == {"shared_ancestors": shared, "parent_run_counts": {identity: len(ids) for identity, ids in zip(PARENTS, parent_runs)}, "shared_parent_execution_count": len(parent_runs[0] & parent_runs[1]), "cohorts": cohorts, "union": {"record_ids_by_finish": [row["record_id"] for row in rows], "run_count": len(rows), "quality_outcomes": counts(rows, "quality_outcome"), "execution_states": counts(rows, "state"), "parser_statuses": counts(rows, "parser_status"), "strata": strata}, "boundary_additional_executions": 0, "historical_missing_execution": missing, "source_chronology_examples": examples, "global_latest_execution": rows[-1]}, "all receipt-derived structured claims")
    print("PASS: fk647 unique adjacent acyclic lineage, resolving citations, 27 executions (25 passed, 2 unavailable), shared ancestry counted once, recovery and source chronology")


if __name__ == "__main__":
    main()
